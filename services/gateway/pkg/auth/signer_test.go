package auth

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
)

func TestNewSignerValidates(t *testing.T) {
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	if _, err := NewSigner(nil, time.Minute); err == nil {
		t.Fatal("expected error for nil private key")
	}
	if _, err := NewSigner(key[:16], time.Minute); !errors.Is(err, authtoken.ErrInvalidKey) {
		t.Fatalf("short key error = %v, want ErrInvalidKey", err)
	}
	if _, err := NewSigner(key, 0); err == nil {
		t.Fatal("expected error for zero access ttl")
	}
	if _, err := NewSigner(key, -time.Second); err == nil {
		t.Fatal("expected error for negative access ttl")
	}

	signer, err := NewSigner(key, 2*time.Hour)
	if err != nil {
		t.Fatalf("NewSigner() error = %v", err)
	}
	if signer.AccessTTL() != 2*time.Hour {
		t.Fatalf("AccessTTL() = %v, want 2h", signer.AccessTTL())
	}
	if !bytes.Equal(signer.PublicKey(), key.Public().(ed25519.PublicKey)) {
		t.Fatal("PublicKey() does not match private key")
	}
}

func TestLoadSignerEmptyKeyGeneratesTemporaryKeyWithWarning(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	signer, err := LoadSigner("", time.Hour, logger)
	if err != nil {
		t.Fatalf("LoadSigner() error = %v", err)
	}
	if len(signer.PublicKey()) != 32 {
		t.Fatalf("public key length = %d, want 32", len(signer.PublicKey()))
	}
	logs := buf.String()
	if !strings.Contains(logs, "\"level\":\"WARN\"") {
		t.Fatalf("expected warning log, got %s", logs)
	}
	if !strings.Contains(logs, "GATEWAY_JWT_PRIVATE_KEY") {
		t.Fatalf("expected warning to mention GATEWAY_JWT_PRIVATE_KEY, got %s", logs)
	}

	user := authstore.User{ID: uuid.New(), Username: "admin", Role: authstore.RoleAdmin}
	token, err := signer.IssueAccessToken(user, uuid.New())
	if err != nil {
		t.Fatalf("IssueAccessToken() error = %v", err)
	}
	if _, err := authtoken.Verify(token, signer.PublicKey()); err != nil {
		t.Fatalf("token from temporary key did not verify: %v", err)
	}
}

func TestLoadSignerUsesEncodedPrivateKey(t *testing.T) {
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	encoded := base64.StdEncoding.EncodeToString(key.Seed())
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	signer, err := LoadSigner(encoded, 2*time.Hour, logger)
	if err != nil {
		t.Fatalf("LoadSigner() error = %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no warning for encoded key, got %s", buf.String())
	}
	if !bytes.Equal(signer.PublicKey(), key.Public().(ed25519.PublicKey)) {
		t.Fatal("loaded signer public key does not match encoded key")
	}

	user := authstore.User{ID: uuid.New(), Username: "admin", Role: authstore.RoleAdmin}
	sessionID := uuid.New()
	token, err := signer.IssueAccessToken(user, sessionID)
	if err != nil {
		t.Fatalf("IssueAccessToken() error = %v", err)
	}
	claims, err := authtoken.Verify(token, signer.PublicKey())
	if err != nil {
		t.Fatalf("verify with signer public key: %v", err)
	}
	if claims.Subject != user.ID.String() || claims.SessionID != sessionID.String() {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 2*time.Hour {
		t.Fatalf("exp - iat = %v, want 2h", claims.ExpiresAt.Sub(claims.IssuedAt.Time))
	}
}

func TestLoadSignerRejectsInvalidInput(t *testing.T) {
	if _, err := LoadSigner("not-base64!!!", time.Hour, nil); !errors.Is(err, authtoken.ErrInvalidKey) {
		t.Fatalf("invalid key error = %v, want ErrInvalidKey", err)
	}
	if _, err := LoadSigner(base64.StdEncoding.EncodeToString(make([]byte, 16)), time.Hour, nil); !errors.Is(err, authtoken.ErrInvalidKey) {
		t.Fatalf("short seed error = %v, want ErrInvalidKey", err)
	}
	if _, err := LoadSigner("", 0, nil); err == nil {
		t.Fatal("expected error for zero access ttl")
	}
	// Whitespace-only key is treated as empty.
	if _, err := LoadSigner("   ", time.Minute, nil); err != nil {
		t.Fatalf("whitespace key should generate temporary key, got %v", err)
	}
}

func TestIssueAccessTokenRejectsInvalidInput(t *testing.T) {
	signer := newTestSigner(t, time.Hour)
	validUser := authstore.User{ID: uuid.New(), Username: "admin", Role: authstore.RoleAdmin}

	if _, err := signer.IssueAccessToken(authstore.User{Username: "admin"}, uuid.New()); err == nil {
		t.Fatal("expected error for nil user id")
	}
	if _, err := signer.IssueAccessToken(validUser, uuid.Nil); err == nil {
		t.Fatal("expected error for nil session id")
	}
	var nilSigner *Signer
	if _, err := nilSigner.IssueAccessToken(validUser, uuid.New()); err == nil {
		t.Fatal("expected error for nil signer")
	}
}
