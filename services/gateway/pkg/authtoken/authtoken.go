// Package authtoken توکن‌های JSON Web امضاشده با EdDSA (Ed25519) را برای
// gateway صادر و اعتبارسنجی می‌کند.
package authtoken

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Issuer مقدار claim مربوط به iss است که روی هر توکن امضاشده توسط این پکیج
// قرار می‌گیرد.
const Issuer = "minierp-gateway"

var (
	// ErrInvalidKey وقتی کلید خصوصی یا عمومی نامعتبر باشد برگردانده می‌شود.
	ErrInvalidKey = errors.New("authtoken: invalid key")
	// ErrInvalidToken وقتی اعتبارسنجی توکن شکست بخورد برگردانده می‌شود.
	ErrInvalidToken = errors.New("authtoken: invalid token")
)

// Claims محتوای یک توکن دسترسی gateway است. Subject شناسه کاربر و SessionID
// شناسه نشست را نگه می‌دارد.
type Claims struct {
	SessionID string `json:"sid"`
	Role      string `json:"role"`
	Username  string `json:"username"`
	jwt.RegisteredClaims
}

// GenerateKey یک کلید خصوصی تازه Ed25519 برمی‌گرداند. seed ۳۲ بایتی آن
// (privateKey.Seed()) را می‌توان برای متغیر محیطی با base64 کدگذاری کرد و با
// ParsePrivateKey دوباره بارگذاری کرد.
func GenerateKey() (ed25519.PrivateKey, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("authtoken: generate key: %w", err)
	}
	return privateKey, nil
}

// ParsePrivateKey یک seed ۳۲ بایتی Ed25519 با کدگذاری base64 (base64 استاندارد،
// با یا بدون padding) را به کلید خصوصی تبدیل می‌کند.
func ParsePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	encoded = strings.TrimSpace(encoded)
	if encoded == "" {
		return nil, fmt.Errorf("%w: empty private key", ErrInvalidKey)
	}

	seed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		seed, err = base64.RawStdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("%w: decode base64: %v", ErrInvalidKey, err)
		}
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("%w: seed must be %d bytes, got %d", ErrInvalidKey, ed25519.SeedSize, len(seed))
	}

	return ed25519.NewKeyFromSeed(seed), nil
}

// Sign یک JWT امضاشده با EdDSA برای claimها با عمر داده‌شده می‌سازد. مقدار iss
// را با Issuer جایگزین می‌کند و iat را زمان فعلی و exp را زمان فعلی + ttl قرار
// می‌دهد. Subject و SessionID باید غیرخالی باشند و ttl باید مثبت باشد.
func Sign(privateKey ed25519.PrivateKey, claims Claims, ttl time.Duration) (string, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("%w: private key must be %d bytes, got %d", ErrInvalidKey, ed25519.PrivateKeySize, len(privateKey))
	}
	if claims.Subject == "" {
		return "", errors.New("authtoken: subject is required")
	}
	if claims.SessionID == "" {
		return "", errors.New("authtoken: session id is required")
	}
	if ttl <= 0 {
		return "", errors.New("authtoken: ttl must be positive")
	}

	now := time.Now()
	claims.Issuer = Issuer
	claims.IssuedAt = jwt.NewNumericDate(now)
	claims.ExpiresAt = jwt.NewNumericDate(now.Add(ttl))

	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	signed, err := token.SignedString(privateKey)
	if err != nil {
		return "", fmt.Errorf("authtoken: sign token: %w", err)
	}
	return signed, nil
}

// Verify رشته توکن را تجزیه می‌کند، امضای EdDSA آن را با publicKey اعتبارسنجی
// می‌کند و صادرکننده و انقضا را بررسی می‌کند و claimهای آن را برمی‌گرداند.
func Verify(tokenString string, publicKey ed25519.PublicKey) (*Claims, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: public key must be %d bytes, got %d", ErrInvalidKey, ed25519.PublicKeySize, len(publicKey))
	}

	claims := new(Claims)
	token, err := jwt.ParseWithClaims(
		tokenString,
		claims,
		func(t *jwt.Token) (any, error) {
			if t.Method.Alg() != jwt.SigningMethodEdDSA.Alg() {
				return nil, fmt.Errorf("%w: unexpected signing method %q", ErrInvalidToken, t.Method.Alg())
			}
			return publicKey, nil
		},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(Issuer),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}
	if !token.Valid {
		return nil, fmt.Errorf("%w: token is not valid", ErrInvalidToken)
	}
	return claims, nil
}
