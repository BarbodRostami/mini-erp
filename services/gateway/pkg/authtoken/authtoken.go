// Package authtoken issues and verifies EdDSA (Ed25519) JSON Web Tokens for
// the gateway.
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

// Issuer is the iss claim set on every token signed by this package.
const Issuer = "minierp-gateway"

var (
	// ErrInvalidKey is returned when a private or public key is malformed.
	ErrInvalidKey = errors.New("authtoken: invalid key")
	// ErrInvalidToken is returned when a token fails verification.
	ErrInvalidToken = errors.New("authtoken: invalid token")
)

// Claims is the payload of a gateway access token. Subject carries the user
// ID and SessionID carries the session ID.
type Claims struct {
	SessionID string `json:"sid"`
	Role      string `json:"role"`
	Username  string `json:"username"`
	jwt.RegisteredClaims
}

// GenerateKey returns a new Ed25519 private key. Its 32-byte seed
// (privateKey.Seed()) can be base64-encoded for the environment and loaded
// back with ParsePrivateKey.
func GenerateKey() (ed25519.PrivateKey, error) {
	_, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("authtoken: generate key: %w", err)
	}
	return privateKey, nil
}

// ParsePrivateKey decodes a base64-encoded 32-byte Ed25519 seed (standard
// base64, padded or unpadded) into a private key.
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

// Sign creates an EdDSA-signed JWT for claims with the given lifetime. It
// overrides iss with Issuer and sets iat to now and exp to now+ttl. Subject
// and SessionID must be non-empty and ttl must be positive.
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

// Verify parses tokenString, validates its EdDSA signature with publicKey and
// checks issuer and expiration, returning its claims.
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
