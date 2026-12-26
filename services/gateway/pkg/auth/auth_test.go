package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/passwordhash"
)

const testLoginPassword = "secret123"

var (
	testHashOnce sync.Once
	testHash     string
	testHashErr  error
)

func testPasswordHash(t *testing.T) string {
	t.Helper()
	testHashOnce.Do(func() {
		testHash, testHashErr = passwordhash.Hash(testLoginPassword)
	})
	if testHashErr != nil {
		t.Fatalf("hash test password: %v", testHashErr)
	}
	return testHash
}

func newTestSigner(t *testing.T, ttl time.Duration) *Signer {
	t.Helper()
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := NewSigner(key, ttl)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	return signer
}

type fakeStore struct {
	authstore.Store

	users            map[string]authstore.User
	getCalls         []string
	getErr           error
	createUserCalls  []authstore.User
	createUserErr    error
	createSessions   []authstore.Session
	createSessionErr error
	revokedSessions  []uuid.UUID
}

func (f *fakeStore) GetUserByUsername(_ context.Context, username string) (authstore.User, error) {
	f.getCalls = append(f.getCalls, username)
	if f.getErr != nil {
		return authstore.User{}, f.getErr
	}
	user, ok := f.users[username]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	return user, nil
}

func (f *fakeStore) CreateUser(_ context.Context, user authstore.User) (authstore.User, error) {
	f.createUserCalls = append(f.createUserCalls, user)
	if f.createUserErr != nil {
		return authstore.User{}, f.createUserErr
	}
	if _, exists := f.users[user.Username]; exists {
		return authstore.User{}, authstore.ErrConflict
	}
	if f.users == nil {
		f.users = make(map[string]authstore.User)
	}
	user.ID = uuid.New()
	user.CreatedAt = time.Now()
	user.UpdatedAt = user.CreatedAt
	f.users[user.Username] = user
	return user, nil
}

func (f *fakeStore) CreateSession(_ context.Context, session authstore.Session) (authstore.Session, error) {
	if f.createSessionErr != nil {
		return authstore.Session{}, f.createSessionErr
	}
	session.ID = uuid.New()
	session.CreatedAt = time.Now()
	f.createSessions = append(f.createSessions, session)
	return session, nil
}

func (f *fakeStore) RevokeSession(_ context.Context, id uuid.UUID) error {
	f.revokedSessions = append(f.revokedSessions, id)
	return nil
}

func TestNewServiceValidatesDependencies(t *testing.T) {
	signer := newTestSigner(t, time.Minute)
	store := &fakeStore{}
	if _, err := NewService(nil, signer, time.Hour); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := NewService(store, nil, time.Hour); err == nil {
		t.Fatal("expected error for nil signer")
	}
	if _, err := NewService(store, signer, 0); err == nil {
		t.Fatal("expected error for zero refresh ttl")
	}
	if _, err := NewService(store, signer, -time.Minute); err == nil {
		t.Fatal("expected error for negative refresh ttl")
	}
}

func TestLoginSuccess(t *testing.T) {
	hash := testPasswordHash(t)
	userID := uuid.New()
	user := authstore.User{
		ID:           userID,
		Username:     "admin",
		PasswordHash: hash,
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	}
	store := &fakeStore{users: map[string]authstore.User{"admin": user}}
	signer := newTestSigner(t, 15*time.Minute)
	const refreshTTL = 7 * 24 * time.Hour
	svcIface, err := NewService(store, signer, refreshTTL)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc := svcIface.(*service)
	fixedNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixedNow }

	result, err := svc.Login(context.Background(), "  ADMIN	", testLoginPassword)
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	if len(store.getCalls) != 1 || store.getCalls[0] != "admin" {
		t.Fatalf("expected normalized username lookup admin, got %v", store.getCalls)
	}
	if result.User != user {
		t.Fatalf("Login() user = %+v, want %+v", result.User, user)
	}
	if result.AccessToken == "" {
		t.Fatal("expected non-empty access token")
	}
	if result.RefreshToken == "" {
		t.Fatal("expected non-empty refresh token")
	}
	if result.ExpiresIn != 900 {
		t.Fatalf("ExpiresIn = %d, want 900", result.ExpiresIn)
	}

	raw, err := base64.RawURLEncoding.DecodeString(result.RefreshToken)
	if err != nil {
		t.Fatalf("refresh token is not raw base64url: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("refresh token decoded length = %d, want 32", len(raw))
	}
	if strings.ContainsAny(result.RefreshToken, "+/=") {
		t.Fatalf("refresh token must be unpadded base64url, got %q", result.RefreshToken)
	}

	if len(store.createSessions) != 1 {
		t.Fatalf("created %d sessions, want 1", len(store.createSessions))
	}
	session := store.createSessions[0]
	if session.ID == uuid.Nil {
		t.Fatal("expected session UUID")
	}
	if session.UserID != userID {
		t.Fatalf("session user id = %s, want %s", session.UserID, userID)
	}
	sum := sha256.Sum256([]byte(result.RefreshToken))
	wantHash := hex.EncodeToString(sum[:])
	if session.RefreshTokenHash != wantHash {
		t.Fatalf("stored refresh hash = %q, want %q", session.RefreshTokenHash, wantHash)
	}
	if session.RefreshTokenHash == result.RefreshToken {
		t.Fatal("refresh token must not be stored in plaintext")
	}
	if !session.ExpiresAt.Equal(fixedNow.Add(refreshTTL)) {
		t.Fatalf("session expires_at = %v, want %v", session.ExpiresAt, fixedNow.Add(refreshTTL))
	}

	claims, err := authtoken.Verify(result.AccessToken, signer.PublicKey())
	if err != nil {
		t.Fatalf("verify access token: %v", err)
	}
	if claims.Subject != userID.String() {
		t.Fatalf("sub = %q, want %q", claims.Subject, userID.String())
	}
	if claims.SessionID != session.ID.String() {
		t.Fatalf("sid = %q, want %q", claims.SessionID, session.ID.String())
	}
	if claims.Role != authstore.RoleAdmin {
		t.Fatalf("role = %q, want %q", claims.Role, authstore.RoleAdmin)
	}
	if claims.Username != "admin" {
		t.Fatalf("username = %q, want admin", claims.Username)
	}
	if claims.ExpiresAt == nil || claims.IssuedAt == nil {
		t.Fatalf("missing iat/exp claims: %+v", claims.RegisteredClaims)
	}
	if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != 15*time.Minute {
		t.Fatalf("exp - iat = %v, want 15m", got)
	}
}

func TestLoginInvalidCredentials(t *testing.T) {
	hash := testPasswordHash(t)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	}

	cases := []struct {
		name     string
		username string
		password string
	}{
		{name: "wrong password", username: "admin", password: "wrong-password"},
		{name: "unknown user", username: "nobody", password: testLoginPassword},
		{name: "empty username", username: "", password: testLoginPassword},
		{name: "whitespace username", username: "   ", password: testLoginPassword},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeStore{users: map[string]authstore.User{"admin": user}}
			signer := newTestSigner(t, 15*time.Minute)
			svc, err := NewService(store, signer, 7*24*time.Hour)
			if err != nil {
				t.Fatalf("NewService() error = %v", err)
			}

			result, err := svc.Login(context.Background(), tc.username, tc.password)
			if !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
			}
			if result != (LoginResult{}) {
				t.Fatalf("Login() result = %+v, want zero value", result)
			}
			if len(store.createSessions) != 0 {
				t.Fatalf("expected no session creation, got %d", len(store.createSessions))
			}
		})
	}
}

func TestLoginInactiveUser(t *testing.T) {
	hash := testPasswordHash(t)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         authstore.RoleAdmin,
		IsActive:     false,
	}
	store := &fakeStore{users: map[string]authstore.User{"admin": user}}
	signer := newTestSigner(t, 15*time.Minute)
	svc, err := NewService(store, signer, 7*24*time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	result, err := svc.Login(context.Background(), "admin", testLoginPassword)
	if !errors.Is(err, ErrInactiveUser) {
		t.Fatalf("Login() error = %v, want ErrInactiveUser", err)
	}
	if errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("inactive user error must not match ErrInvalidCredentials")
	}
	if result != (LoginResult{}) {
		t.Fatalf("Login() result = %+v, want zero value", result)
	}
	if len(store.createSessions) != 0 {
		t.Fatalf("expected no session creation, got %d", len(store.createSessions))
	}
}

func TestLoginInactiveUserWrongPasswordIsInvalidCredentials(t *testing.T) {
	hash := testPasswordHash(t)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         authstore.RoleAdmin,
		IsActive:     false,
	}
	store := &fakeStore{users: map[string]authstore.User{"admin": user}}
	svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	_, err = svc.Login(context.Background(), "admin", "wrong-password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want ErrInvalidCredentials", err)
	}
	if len(store.createSessions) != 0 {
		t.Fatalf("expected no session creation, got %d", len(store.createSessions))
	}
}

func TestLoginErrors(t *testing.T) {
	hash := testPasswordHash(t)

	t.Run("lookup error", func(t *testing.T) {
		boom := errors.New("db unavailable")
		store := &fakeStore{getErr: boom}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		_, err = svc.Login(context.Background(), "admin", testLoginPassword)
		if !errors.Is(err, boom) {
			t.Fatalf("Login() error = %v, want wrapped lookup error", err)
		}
		if errors.Is(err, ErrInvalidCredentials) {
			t.Fatal("lookup error must not match ErrInvalidCredentials")
		}
		if len(store.createSessions) != 0 {
			t.Fatal("expected no session creation")
		}
	})

	t.Run("invalid stored hash", func(t *testing.T) {
		user := authstore.User{
			ID:           uuid.New(),
			Username:     "admin",
			PasswordHash: "not-a-valid-hash",
			Role:         authstore.RoleAdmin,
			IsActive:     true,
		}
		store := &fakeStore{users: map[string]authstore.User{"admin": user}}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		_, err = svc.Login(context.Background(), "admin", testLoginPassword)
		if err == nil || !errors.Is(err, passwordhash.ErrInvalidHash) {
			t.Fatalf("Login() error = %v, want wrapped ErrInvalidHash", err)
		}
		if errors.Is(err, ErrInvalidCredentials) {
			t.Fatal("invalid hash must not match ErrInvalidCredentials")
		}
		if len(store.createSessions) != 0 {
			t.Fatal("expected no session creation")
		}
	})

	t.Run("create session error", func(t *testing.T) {
		boom := errors.New("insert session failed")
		user := authstore.User{
			ID:           uuid.New(),
			Username:     "admin",
			PasswordHash: hash,
			Role:         authstore.RoleAdmin,
			IsActive:     true,
		}
		store := &fakeStore{
			users:            map[string]authstore.User{"admin": user},
			createSessionErr: boom,
		}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		result, err := svc.Login(context.Background(), "admin", testLoginPassword)
		if !errors.Is(err, boom) {
			t.Fatalf("Login() error = %v, want wrapped create session error", err)
		}
		if result != (LoginResult{}) {
			t.Fatalf("Login() result = %+v, want zero value", result)
		}
	})

	t.Run("signing error revokes session", func(t *testing.T) {
		user := authstore.User{
			ID:           uuid.Nil,
			Username:     "admin",
			PasswordHash: hash,
			Role:         authstore.RoleAdmin,
			IsActive:     true,
		}
		store := &fakeStore{users: map[string]authstore.User{"admin": user}}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		result, err := svc.Login(context.Background(), "admin", testLoginPassword)
		if err == nil {
			t.Fatal("Login() error = nil, want signing error")
		}
		if result != (LoginResult{}) {
			t.Fatalf("Login() result = %+v, want zero value", result)
		}
		if len(store.createSessions) != 1 {
			t.Fatalf("created %d sessions, want 1", len(store.createSessions))
		}
		if len(store.revokedSessions) != 1 || store.revokedSessions[0] != store.createSessions[0].ID {
			t.Fatalf("expected created session to be revoked, got %v", store.revokedSessions)
		}
	})
}

func TestLoginGeneratesUniqueRefreshTokens(t *testing.T) {
	hash := testPasswordHash(t)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	}
	store := &fakeStore{users: map[string]authstore.User{"admin": user}}
	svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	first, err := svc.Login(context.Background(), "admin", testLoginPassword)
	if err != nil {
		t.Fatalf("first Login() error = %v", err)
	}
	second, err := svc.Login(context.Background(), "admin", testLoginPassword)
	if err != nil {
		t.Fatalf("second Login() error = %v", err)
	}
	if first.RefreshToken == second.RefreshToken {
		t.Fatal("refresh tokens must be unique per login")
	}
	if first.AccessToken == second.AccessToken {
		t.Fatal("access tokens must differ because they carry different session IDs")
	}
	if len(store.createSessions) != 2 {
		t.Fatalf("created %d sessions, want 2", len(store.createSessions))
	}
	if store.createSessions[0].ID == store.createSessions[1].ID {
		t.Fatal("session IDs must be unique")
	}
}

func TestEnsureAdminCreatesAdmin(t *testing.T) {
	store := &fakeStore{}
	const password = "admin-secret-123"
	err := EnsureAdmin(context.Background(), store, "  AdMiN  ", password, "Administrator")
	if err != nil {
		t.Fatalf("EnsureAdmin() error = %v", err)
	}
	if len(store.getCalls) != 1 || store.getCalls[0] != "admin" {
		t.Fatalf("expected normalized lookup admin, got %v", store.getCalls)
	}
	if len(store.createUserCalls) != 1 {
		t.Fatalf("created %d users, want 1", len(store.createUserCalls))
	}
	created := store.createUserCalls[0]
	if created.Username != "admin" {
		t.Fatalf("created username = %q, want admin", created.Username)
	}
	if created.DisplayName != "Administrator" {
		t.Fatalf("created display name = %q, want Administrator", created.DisplayName)
	}
	if created.Role != authstore.RoleAdmin {
		t.Fatalf("created role = %q, want %q", created.Role, authstore.RoleAdmin)
	}
	if !created.IsActive {
		t.Fatal("created admin must be active")
	}
	if created.PasswordHash == password {
		t.Fatal("admin password must be hashed")
	}
	ok, err := passwordhash.Verify(password, created.PasswordHash)
	if err != nil || !ok {
		t.Fatalf("stored hash does not verify password: ok=%v err=%v", ok, err)
	}
	stored := store.users["admin"]
	if stored.ID == uuid.Nil {
		t.Fatal("expected created admin to have an ID")
	}
}

func TestEnsureAdminExistingUserUntouched(t *testing.T) {
	existing := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: "existing-password-hash",
		DisplayName:  "Old Display",
		Role:         authstore.RoleViewer,
		IsActive:     false,
		CreatedAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
	store := &fakeStore{users: map[string]authstore.User{"admin": existing}}
	err := EnsureAdmin(context.Background(), store, "admin", "new-password", "New Display")
	if err != nil {
		t.Fatalf("EnsureAdmin() error = %v", err)
	}
	if len(store.createUserCalls) != 0 {
		t.Fatalf("expected no user creation, got %d", len(store.createUserCalls))
	}
	if got := store.users["admin"]; got != existing {
		t.Fatalf("existing user was modified: got %+v, want %+v", got, existing)
	}
}

func TestEnsureAdminConflictIsIdempotent(t *testing.T) {
	store := &fakeStore{createUserErr: authstore.ErrConflict}
	err := EnsureAdmin(context.Background(), store, "admin", "admin123", "Administrator")
	if err != nil {
		t.Fatalf("EnsureAdmin() error = %v, want nil on conflict", err)
	}
	if len(store.createUserCalls) != 1 {
		t.Fatalf("expected one create attempt, got %d", len(store.createUserCalls))
	}
}

func TestEnsureAdminErrors(t *testing.T) {
	const password = "top-secret-password"

	t.Run("nil store", func(t *testing.T) {
		if err := EnsureAdmin(context.Background(), nil, "admin", password, "Administrator"); err == nil {
			t.Fatal("expected error for nil store")
		}
	})
	t.Run("empty username", func(t *testing.T) {
		store := &fakeStore{}
		if err := EnsureAdmin(context.Background(), store, "   ", password, "Administrator"); err == nil {
			t.Fatal("expected error for empty username")
		}
		if len(store.getCalls) != 0 {
			t.Fatal("store should not be queried with empty username")
		}
	})
	t.Run("empty password", func(t *testing.T) {
		store := &fakeStore{}
		if err := EnsureAdmin(context.Background(), store, "admin", "", "Administrator"); err == nil {
			t.Fatal("expected error for empty password")
		}
		if len(store.getCalls) != 0 {
			t.Fatal("store should not be queried with empty password")
		}
	})
	t.Run("lookup error", func(t *testing.T) {
		boom := errors.New("select failed")
		store := &fakeStore{getErr: boom}
		err := EnsureAdmin(context.Background(), store, "admin", password, "Administrator")
		if !errors.Is(err, boom) {
			t.Fatalf("EnsureAdmin() error = %v, want wrapped lookup error", err)
		}
		if len(store.createUserCalls) != 0 {
			t.Fatal("user must not be created after lookup error")
		}
	})
	t.Run("create error", func(t *testing.T) {
		boom := errors.New("insert failed")
		store := &fakeStore{createUserErr: boom}
		err := EnsureAdmin(context.Background(), store, "admin", password, "Administrator")
		if !errors.Is(err, boom) {
			t.Fatalf("EnsureAdmin() error = %v, want wrapped create error", err)
		}
		if strings.Contains(err.Error(), password) {
			t.Fatal("error must not contain the admin password")
		}
	})
}
