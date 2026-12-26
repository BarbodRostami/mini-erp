package authtoken

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func publicKeyOf(t *testing.T, privateKey ed25519.PrivateKey) ed25519.PublicKey {
	t.Helper()
	publicKey, ok := privateKey.Public().(ed25519.PublicKey)
	if !ok {
		t.Fatal("private key did not yield an ed25519 public key")
	}
	return publicKey
}

func signRaw(t *testing.T, method jwt.SigningMethod, key any, claims jwt.Claims) string {
	t.Helper()
	signed, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatalf("sign raw token: %v", err)
	}
	return signed
}

func TestGenerateKey(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	if len(key) != ed25519.PrivateKeySize {
		t.Fatalf("private key length = %d, want %d", len(key), ed25519.PrivateKeySize)
	}
	if len(key.Seed()) != ed25519.SeedSize {
		t.Fatalf("seed length = %d, want %d", len(key.Seed()), ed25519.SeedSize)
	}
	if len(publicKeyOf(t, key)) != ed25519.PublicKeySize {
		t.Fatalf("public key length = %d, want %d", len(publicKeyOf(t, key)), ed25519.PublicKeySize)
	}

	other, err := GenerateKey()
	if err != nil {
		t.Fatalf("second GenerateKey() error = %v", err)
	}
	if bytes.Equal(key, other) {
		t.Fatal("two generated keys must differ")
	}
}

func TestParsePrivateKey(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	seed := key.Seed()

	valid := map[string]string{
		"standard padded":        base64.StdEncoding.EncodeToString(seed),
		"raw unpadded":           base64.RawStdEncoding.EncodeToString(seed),
		"padded with whitespace": "  " + base64.StdEncoding.EncodeToString(seed) + "\n",
	}
	for name, encoded := range valid {
		t.Run(name, func(t *testing.T) {
			got, err := ParsePrivateKey(encoded)
			if err != nil {
				t.Fatalf("ParsePrivateKey() error = %v", err)
			}
			if !bytes.Equal(got, key) {
				t.Fatal("parsed private key does not match original")
			}
		})
	}

	invalid := []struct {
		name    string
		encoded string
	}{
		{name: "empty", encoded: ""},
		{name: "whitespace", encoded: "   "},
		{name: "not base64", encoded: "not-base64!!!"},
		{name: "too short", encoded: base64.StdEncoding.EncodeToString(seed[:ed25519.SeedSize-1])},
		{name: "too long", encoded: base64.StdEncoding.EncodeToString(append(append([]byte{}, seed...), 0))},
		{name: "full private key instead of seed", encoded: base64.StdEncoding.EncodeToString(key)},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParsePrivateKey(tc.encoded)
			if err == nil {
				t.Fatal("ParsePrivateKey() error = nil, want error")
			}
			if !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("ParsePrivateKey() error = %v, want ErrInvalidKey", err)
			}
			if got != nil {
				t.Fatalf("ParsePrivateKey() key = %v, want nil", got)
			}
		})
	}
}

func TestSignAndVerify(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}

	before := time.Now()
	token, err := Sign(key, Claims{
		SessionID: "session-1",
		Role:      "accountant",
		Username:  "bob",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user-42",
		},
	}, 15*time.Minute)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	claims, err := Verify(token, publicKeyOf(t, key))
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Subject != "user-42" {
		t.Fatalf("sub = %q, want %q", claims.Subject, "user-42")
	}
	if claims.SessionID != "session-1" {
		t.Fatalf("sid = %q, want %q", claims.SessionID, "session-1")
	}
	if claims.Role != "accountant" {
		t.Fatalf("role = %q, want %q", claims.Role, "accountant")
	}
	if claims.Username != "bob" {
		t.Fatalf("username = %q, want %q", claims.Username, "bob")
	}
	if claims.Issuer != Issuer || Issuer != "minierp-gateway" {
		t.Fatalf("iss = %q, want %q", claims.Issuer, "minierp-gateway")
	}
	if claims.IssuedAt == nil || claims.ExpiresAt == nil {
		t.Fatalf("iat/exp must be set, got iat=%v exp=%v", claims.IssuedAt, claims.ExpiresAt)
	}
	iat := claims.IssuedAt.Time
	exp := claims.ExpiresAt.Time
	if iat.Before(before.Add(-time.Second)) || iat.After(time.Now().Add(time.Second)) {
		t.Fatalf("iat = %v, want close to %v", iat, before)
	}
	if got := exp.Sub(iat); got != 15*time.Minute {
		t.Fatalf("exp - iat = %v, want 15m", got)
	}
}

func TestVerifyRejectsExpiredToken(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	now := time.Now()
	token := signRaw(t, jwt.SigningMethodEdDSA, key, Claims{
		SessionID: "session-1",
		Role:      "admin",
		Username:  "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   "user-1",
			IssuedAt:  jwt.NewNumericDate(now.Add(-2 * time.Hour)),
			ExpiresAt: jwt.NewNumericDate(now.Add(-time.Hour)),
		},
	})

	claims, err := Verify(token, publicKeyOf(t, key))
	if err == nil {
		t.Fatal("Verify() error = nil, want error for expired token")
	}
	if claims != nil {
		t.Fatalf("Verify() claims = %+v, want nil", claims)
	}
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Verify() error = %v, want ErrInvalidToken", err)
	}
	if !errors.Is(err, jwt.ErrTokenExpired) {
		t.Fatalf("Verify() error = %v, want jwt.ErrTokenExpired", err)
	}
}

func TestVerifyRejectsTamperedToken(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	publicKey := publicKeyOf(t, key)
	token, err := Sign(key, Claims{
		SessionID: "session-1",
		Role:      "admin",
		Username:  "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user-1",
		},
	}, time.Hour)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d segments, want 3", len(parts))
	}

	t.Run("signature", func(t *testing.T) {
		signature, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil {
			t.Fatalf("decode signature: %v", err)
		}
		signature[0] ^= 0xff
		tampered := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(signature)

		claims, err := Verify(tampered, publicKey)
		if err == nil {
			t.Fatal("Verify() error = nil, want error for tampered signature")
		}
		if claims != nil {
			t.Fatalf("Verify() claims = %+v, want nil", claims)
		}
	})

	t.Run("payload", func(t *testing.T) {
		payload, err := base64.RawURLEncoding.DecodeString(parts[1])
		if err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		modified := strings.Replace(string(payload), `"role":"admin"`, `"role":"superadmin"`, 1)
		if modified == string(payload) {
			t.Fatalf("payload %q did not contain role claim", payload)
		}
		tampered := parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte(modified)) + "." + parts[2]

		claims, err := Verify(tampered, publicKey)
		if err == nil {
			t.Fatal("Verify() error = nil, want error for tampered payload")
		}
		if claims != nil {
			t.Fatalf("Verify() claims = %+v, want nil", claims)
		}
	})
}

func TestVerifyRejectsUnexpectedAlgorithm(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	publicKey := publicKeyOf(t, key)
	now := time.Now()
	claims := Claims{
		SessionID: "session-1",
		Role:      "admin",
		Username:  "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    Issuer,
			Subject:   "user-1",
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
		},
	}

	cases := []struct {
		name  string
		token string
	}{
		{
			name:  "HS256 signed with public key bytes",
			token: signRaw(t, jwt.SigningMethodHS256, []byte(publicKey), claims),
		},
		{
			name:  "alg none",
			token: signRaw(t, jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, claims),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Verify(tc.token, publicKey)
			if err == nil {
				t.Fatal("Verify() error = nil, want error for unexpected algorithm")
			}
			if got != nil {
				t.Fatalf("Verify() claims = %+v, want nil", got)
			}
			if !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Verify() error = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	otherKey, err := GenerateKey()
	if err != nil {
		t.Fatalf("second GenerateKey() error = %v", err)
	}

	token, err := Sign(key, Claims{
		SessionID: "session-1",
		Role:      "admin",
		Username:  "alice",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user-1",
		},
	}, time.Hour)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	claims, err := Verify(token, publicKeyOf(t, otherKey))
	if err == nil {
		t.Fatal("Verify() error = nil, want error for wrong key")
	}
	if claims != nil {
		t.Fatalf("Verify() claims = %+v, want nil", claims)
	}
	if !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Verify() error = %v, want ErrInvalidToken", err)
	}
}

func TestVerifyRejectsInvalidClaims(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	publicKey := publicKeyOf(t, key)
	now := time.Now()

	claimsWith := func(mutate func(*Claims)) Claims {
		claims := Claims{
			SessionID: "session-1",
			Role:      "admin",
			Username:  "alice",
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    Issuer,
				Subject:   "user-1",
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			},
		}
		if mutate != nil {
			mutate(&claims)
		}
		return claims
	}

	cases := []struct {
		name   string
		claims Claims
	}{
		{
			name: "wrong issuer",
			claims: claimsWith(func(c *Claims) {
				c.Issuer = "someone-else"
			}),
		},
		{
			name: "missing expiration",
			claims: claimsWith(func(c *Claims) {
				c.ExpiresAt = nil
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token := signRaw(t, jwt.SigningMethodEdDSA, key, tc.claims)
			got, err := Verify(token, publicKey)
			if err == nil {
				t.Fatal("Verify() error = nil, want error")
			}
			if got != nil {
				t.Fatalf("Verify() claims = %+v, want nil", got)
			}
		})
	}
}

func TestSignRejectsInvalidInput(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}

	validClaims := Claims{
		SessionID: "session-1",
		RegisteredClaims: jwt.RegisteredClaims{
			Subject: "user-1",
		},
	}

	cases := []struct {
		name        string
		key         ed25519.PrivateKey
		claims      Claims
		ttl         time.Duration
		wantInvalid bool
	}{
		{name: "nil key", key: nil, claims: validClaims, ttl: time.Hour, wantInvalid: true},
		{name: "short key", key: ed25519.PrivateKey(make([]byte, 32)), claims: validClaims, ttl: time.Hour, wantInvalid: true},
		{name: "empty subject", key: key, claims: Claims{SessionID: "session-1"}, ttl: time.Hour},
		{name: "empty session id", key: key, claims: Claims{RegisteredClaims: jwt.RegisteredClaims{Subject: "user-1"}}, ttl: time.Hour},
		{name: "zero ttl", key: key, claims: validClaims, ttl: 0},
		{name: "negative ttl", key: key, claims: validClaims, ttl: -time.Minute},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			token, err := Sign(tc.key, tc.claims, tc.ttl)
			if err == nil {
				t.Fatal("Sign() error = nil, want error")
			}
			if token != "" {
				t.Fatalf("Sign() token = %q, want empty", token)
			}
			if tc.wantInvalid && !errors.Is(err, ErrInvalidKey) {
				t.Fatalf("Sign() error = %v, want ErrInvalidKey", err)
			}
		})
	}
}

func TestVerifyRejectsInvalidPublicKey(t *testing.T) {
	claims, err := Verify("some.token.value", ed25519.PublicKey(make([]byte, 10)))
	if err == nil {
		t.Fatal("Verify() error = nil, want error for invalid public key")
	}
	if claims != nil {
		t.Fatalf("Verify() claims = %+v, want nil", claims)
	}
	if !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("Verify() error = %v, want ErrInvalidKey", err)
	}
}
