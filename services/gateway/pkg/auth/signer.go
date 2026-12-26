package auth

import (
	"crypto/ed25519"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
)

// Signer توکن‌های دسترسی EdDSA را با عمر ثابت صادر می‌کند.
type Signer struct {
	privateKey ed25519.PrivateKey
	accessTTL  time.Duration
}

// NewSigner کلید خصوصی و accessTTL را اعتبارسنجی می‌کند و یک Signer برمی‌گرداند.
func NewSigner(privateKey ed25519.PrivateKey, accessTTL time.Duration) (*Signer, error) {
	if len(privateKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: private key must be %d bytes, got %d", authtoken.ErrInvalidKey, ed25519.PrivateKeySize, len(privateKey))
	}
	if accessTTL <= 0 {
		return nil, errors.New("auth: access token ttl must be positive")
	}
	return &Signer{privateKey: privateKey, accessTTL: accessTTL}, nil
}

// LoadSigner یک seed ۳۲ بایتی Ed25519 با کدگذاری base64 را تجزیه می‌کند. وقتی
// encodedKey خالی باشد یک کلید موقت می‌سازد و هشدار لاگ می‌کند.
func LoadSigner(encodedKey string, accessTTL time.Duration, logger *slog.Logger) (*Signer, error) {
	if accessTTL <= 0 {
		return nil, errors.New("auth: access token ttl must be positive")
	}

	var (
		privateKey ed25519.PrivateKey
		err        error
	)
	if strings.TrimSpace(encodedKey) == "" {
		privateKey, err = authtoken.GenerateKey()
		if err != nil {
			return nil, fmt.Errorf("auth: generate temporary jwt key: %w", err)
		}
		if logger != nil {
			logger.Warn("GATEWAY_JWT_PRIVATE_KEY is empty; generated a temporary Ed25519 key (access tokens will be invalidated on restart)")
		}
	} else {
		privateKey, err = authtoken.ParsePrivateKey(encodedKey)
		if err != nil {
			return nil, fmt.Errorf("auth: parse GATEWAY_JWT_PRIVATE_KEY: %w", err)
		}
	}

	return NewSigner(privateKey, accessTTL)
}

// PublicKey کلید عمومی Ed25519 را که برای اعتبارسنجی توکن‌های دسترسی استفاده
// می‌شود برمی‌گرداند.
func (s *Signer) PublicKey() ed25519.PublicKey {
	return s.privateKey.Public().(ed25519.PublicKey)
}

// AccessTTL عمر پیکربندی‌شده توکن دسترسی را برمی‌گرداند.
func (s *Signer) AccessTTL() time.Duration {
	return s.accessTTL
}

// IssueAccessToken یک JWT امضاشده برای کاربر و sessionID با claimهای
// sub/sid/role/username می‌سازد.
func (s *Signer) IssueAccessToken(user authstore.User, sessionID uuid.UUID) (string, error) {
	if s == nil || len(s.privateKey) != ed25519.PrivateKeySize {
		return "", fmt.Errorf("%w: signer is not initialized", authtoken.ErrInvalidKey)
	}
	if user.ID == uuid.Nil {
		return "", errors.New("auth: user id is required")
	}
	if sessionID == uuid.Nil {
		return "", errors.New("auth: session id is required")
	}

	return authtoken.Sign(s.privateKey, authtoken.Claims{
		SessionID: sessionID.String(),
		Role:      user.Role,
		Username:  user.Username,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: user.ID.String(),
		},
	}, s.accessTTL)
}
