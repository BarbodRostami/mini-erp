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
	revokeSessionErr error

	getUserByIDCalls []uuid.UUID
	getUserByIDErr   error

	sessionsByHash               map[string]authstore.Session
	getSessionByRefreshHashCalls []string
	getSessionByRefreshHashErr   error
	refreshUpdates               []refreshUpdateCall
	updateRefreshErr             error

	passwordUpdates   []passwordUpdateCall
	updatePasswordErr error

	revokeExceptCalls []revokeExceptCall
	revokeExceptErr   error
}

type refreshUpdateCall struct {
	sessionID uuid.UUID
	hash      string
	expiresAt time.Time
}

type passwordUpdateCall struct {
	userID       uuid.UUID
	passwordHash string
}

type revokeExceptCall struct {
	userID          uuid.UUID
	exceptSessionID uuid.UUID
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
	if f.revokeSessionErr != nil {
		return f.revokeSessionErr
	}
	for hash, session := range f.sessionsByHash {
		if session.ID == id && session.RevokedAt == nil {
			now := time.Now()
			session.RevokedAt = &now
			f.sessionsByHash[hash] = session
		}
	}
	return nil
}

func (f *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	f.getUserByIDCalls = append(f.getUserByIDCalls, id)
	if f.getUserByIDErr != nil {
		return authstore.User{}, f.getUserByIDErr
	}
	for _, user := range f.users {
		if user.ID == id {
			return user, nil
		}
	}
	return authstore.User{}, authstore.ErrNotFound
}

func (f *fakeStore) GetSessionByRefreshHash(_ context.Context, refreshHash string) (authstore.Session, error) {
	f.getSessionByRefreshHashCalls = append(f.getSessionByRefreshHashCalls, refreshHash)
	if f.getSessionByRefreshHashErr != nil {
		return authstore.Session{}, f.getSessionByRefreshHashErr
	}
	session, ok := f.sessionsByHash[refreshHash]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
}

func (f *fakeStore) UpdateSessionRefresh(_ context.Context, id uuid.UUID, refreshHash string, expiresAt time.Time) error {
	f.refreshUpdates = append(f.refreshUpdates, refreshUpdateCall{sessionID: id, hash: refreshHash, expiresAt: expiresAt})
	if f.updateRefreshErr != nil {
		return f.updateRefreshErr
	}
	for oldHash, session := range f.sessionsByHash {
		if session.ID == id {
			delete(f.sessionsByHash, oldHash)
			session.RefreshTokenHash = refreshHash
			session.ExpiresAt = expiresAt
			f.sessionsByHash[refreshHash] = session
			break
		}
	}
	return nil
}

func (f *fakeStore) UpdateUserPassword(_ context.Context, id uuid.UUID, passwordHash string) error {
	f.passwordUpdates = append(f.passwordUpdates, passwordUpdateCall{userID: id, passwordHash: passwordHash})
	if f.updatePasswordErr != nil {
		return f.updatePasswordErr
	}
	for name, user := range f.users {
		if user.ID == id {
			user.PasswordHash = passwordHash
			f.users[name] = user
		}
	}
	return nil
}

func (f *fakeStore) RevokeUserSessionsExcept(_ context.Context, userID, exceptSessionID uuid.UUID) error {
	f.revokeExceptCalls = append(f.revokeExceptCalls, revokeExceptCall{userID: userID, exceptSessionID: exceptSessionID})
	if f.revokeExceptErr != nil {
		return f.revokeExceptErr
	}
	for hash, session := range f.sessionsByHash {
		if session.UserID == userID && session.ID != exceptSessionID && session.RevokedAt == nil {
			now := time.Now()
			session.RevokedAt = &now
			f.sessionsByHash[hash] = session
		}
	}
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

func newRefreshFixture(t *testing.T) (*fakeStore, *service, authstore.User, authstore.Session, string, time.Time) {
	t.Helper()

	const refreshTTL = 7 * 24 * time.Hour
	fixedNow := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: testPasswordHash(t),
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	}
	oldRaw := "old-refresh-token-value"
	oldHash := hashRefreshToken(oldRaw)
	session := authstore.Session{
		ID:               uuid.New(),
		UserID:           user.ID,
		RefreshTokenHash: oldHash,
		ExpiresAt:        fixedNow.Add(time.Hour),
		CreatedAt:        fixedNow.Add(-time.Hour),
	}
	store := &fakeStore{
		users:          map[string]authstore.User{"admin": user},
		sessionsByHash: map[string]authstore.Session{oldHash: session},
	}
	signer := newTestSigner(t, 15*time.Minute)
	svcIface, err := NewService(store, signer, refreshTTL)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	svc := svcIface.(*service)
	svc.now = func() time.Time { return fixedNow }
	return store, svc, user, session, oldRaw, fixedNow
}

func TestRefreshSuccessRotatesToken(t *testing.T) {
	store, svc, user, session, oldRaw, fixedNow := newRefreshFixture(t)
	const refreshTTL = 7 * 24 * time.Hour

	result, err := svc.Refresh(context.Background(), oldRaw)
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if result.User != user {
		t.Fatalf("Refresh() user = %+v, want %+v", result.User, user)
	}
	if result.AccessToken == "" {
		t.Fatal("expected non-empty access token")
	}
	if result.RefreshToken == "" || result.RefreshToken == oldRaw {
		t.Fatalf("expected rotated refresh token, got %q", result.RefreshToken)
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

	if len(store.getSessionByRefreshHashCalls) != 1 || store.getSessionByRefreshHashCalls[0] != hashRefreshToken(oldRaw) {
		t.Fatalf("refresh hash lookups = %v, want [%s]", store.getSessionByRefreshHashCalls, hashRefreshToken(oldRaw))
	}
	if len(store.refreshUpdates) != 1 {
		t.Fatalf("refresh updates = %d, want 1", len(store.refreshUpdates))
	}
	update := store.refreshUpdates[0]
	if update.sessionID != session.ID {
		t.Fatalf("updated session id = %s, want %s", update.sessionID, session.ID)
	}
	if update.hash != hashRefreshToken(result.RefreshToken) {
		t.Fatalf("updated refresh hash = %q, want hash of new token", update.hash)
	}
	if !update.expiresAt.Equal(fixedNow.Add(refreshTTL)) {
		t.Fatalf("updated expires_at = %v, want %v", update.expiresAt, fixedNow.Add(refreshTTL))
	}

	claims, err := authtoken.Verify(result.AccessToken, svc.signer.PublicKey())
	if err != nil {
		t.Fatalf("verify access token: %v", err)
	}
	if claims.Subject != user.ID.String() || claims.SessionID != session.ID.String() {
		t.Fatalf("unexpected sub/sid claims: sub=%q sid=%q", claims.Subject, claims.SessionID)
	}
	if claims.Role != user.Role || claims.Username != user.Username {
		t.Fatalf("unexpected role/username claims: role=%q username=%q", claims.Role, claims.Username)
	}
	if claims.ExpiresAt == nil || claims.IssuedAt == nil || claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 15*time.Minute {
		t.Fatalf("unexpected token lifetime: iat=%v exp=%v", claims.IssuedAt, claims.ExpiresAt)
	}

	reused, err := svc.Refresh(context.Background(), oldRaw)
	if !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("Refresh(old token) error = %v, want ErrInvalidRefreshToken", err)
	}
	if reused != (LoginResult{}) {
		t.Fatalf("Refresh(old token) result = %+v, want zero value", reused)
	}
	if len(store.refreshUpdates) != 1 {
		t.Fatalf("old token must not update session again, updates = %d", len(store.refreshUpdates))
	}

	rotated, err := svc.Refresh(context.Background(), result.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh(new token) error = %v", err)
	}
	if rotated.RefreshToken == result.RefreshToken || rotated.RefreshToken == oldRaw {
		t.Fatalf("expected another rotated refresh token, got %q", rotated.RefreshToken)
	}
	if len(store.refreshUpdates) != 2 {
		t.Fatalf("refresh updates = %d, want 2", len(store.refreshUpdates))
	}
	secondUpdate := store.refreshUpdates[1]
	if secondUpdate.sessionID != session.ID {
		t.Fatalf("second updated session id = %s, want %s", secondUpdate.sessionID, session.ID)
	}
	if secondUpdate.hash != hashRefreshToken(rotated.RefreshToken) {
		t.Fatal("second update hash does not match rotated token")
	}
	if !secondUpdate.expiresAt.Equal(fixedNow.Add(refreshTTL)) {
		t.Fatalf("second updated expires_at = %v, want %v", secondUpdate.expiresAt, fixedNow.Add(refreshTTL))
	}
	rotatedClaims, err := authtoken.Verify(rotated.AccessToken, svc.signer.PublicKey())
	if err != nil {
		t.Fatalf("verify rotated access token: %v", err)
	}
	if rotatedClaims.SessionID != session.ID.String() {
		t.Fatalf("rotated access token sid = %q, want %q", rotatedClaims.SessionID, session.ID.String())
	}
}

func TestRefreshErrors(t *testing.T) {
	boom := errors.New("db unavailable")

	cases := []struct {
		name            string
		token           func(old string) string
		mutate          func(f *fakeStore, fixedNow time.Time)
		wantInvalid     bool
		wantErr         error
		wantLookupCalls int
		wantUpdates     int
	}{
		{
			name:            "empty token",
			token:           func(string) string { return "" },
			wantInvalid:     true,
			wantLookupCalls: 0,
		},
		{
			name: "unknown token",
			mutate: func(f *fakeStore, _ time.Time) {
				f.sessionsByHash = map[string]authstore.Session{}
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
		},
		{
			name: "lookup error",
			mutate: func(f *fakeStore, _ time.Time) {
				f.getSessionByRefreshHashErr = boom
			},
			wantErr:         boom,
			wantLookupCalls: 1,
		},
		{
			name: "revoked session",
			mutate: func(f *fakeStore, fixedNow time.Time) {
				revokedAt := fixedNow.Add(-time.Minute)
				for hash, session := range f.sessionsByHash {
					session.RevokedAt = &revokedAt
					f.sessionsByHash[hash] = session
				}
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
		},
		{
			name: "expired session",
			mutate: func(f *fakeStore, fixedNow time.Time) {
				for hash, session := range f.sessionsByHash {
					session.ExpiresAt = fixedNow
					f.sessionsByHash[hash] = session
				}
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
		},
		{
			name: "user not found",
			mutate: func(f *fakeStore, _ time.Time) {
				f.users = map[string]authstore.User{}
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
		},
		{
			name: "inactive user",
			mutate: func(f *fakeStore, _ time.Time) {
				for name, user := range f.users {
					user.IsActive = false
					f.users[name] = user
				}
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
		},
		{
			name: "user lookup error",
			mutate: func(f *fakeStore, _ time.Time) {
				f.getUserByIDErr = boom
			},
			wantErr:         boom,
			wantLookupCalls: 1,
		},
		{
			name: "update session not found",
			mutate: func(f *fakeStore, _ time.Time) {
				f.updateRefreshErr = authstore.ErrNotFound
			},
			wantInvalid:     true,
			wantLookupCalls: 1,
			wantUpdates:     1,
		},
		{
			name: "update session error",
			mutate: func(f *fakeStore, _ time.Time) {
				f.updateRefreshErr = boom
			},
			wantErr:         boom,
			wantLookupCalls: 1,
			wantUpdates:     1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store, svc, _, _, oldRaw, fixedNow := newRefreshFixture(t)
			if tc.mutate != nil {
				tc.mutate(store, fixedNow)
			}
			token := oldRaw
			if tc.token != nil {
				token = tc.token(oldRaw)
			}

			result, err := svc.Refresh(context.Background(), token)
			if result != (LoginResult{}) {
				t.Fatalf("Refresh() result = %+v, want zero value", result)
			}
			if tc.wantInvalid {
				if !errors.Is(err, ErrInvalidRefreshToken) {
					t.Fatalf("Refresh() error = %v, want ErrInvalidRefreshToken", err)
				}
			}
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("Refresh() error = %v, want wrapped %v", err, tc.wantErr)
				}
				if errors.Is(err, ErrInvalidRefreshToken) {
					t.Fatal("internal error must not match ErrInvalidRefreshToken")
				}
			}
			if len(store.getSessionByRefreshHashCalls) != tc.wantLookupCalls {
				t.Fatalf("refresh hash lookups = %d, want %d", len(store.getSessionByRefreshHashCalls), tc.wantLookupCalls)
			}
			if len(store.refreshUpdates) != tc.wantUpdates {
				t.Fatalf("refresh updates = %d, want %d", len(store.refreshUpdates), tc.wantUpdates)
			}
		})
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	sessionID := uuid.New()
	store := &fakeStore{}
	svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	if err := svc.Logout(context.Background(), sessionID); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
	if len(store.revokedSessions) != 1 || store.revokedSessions[0] != sessionID {
		t.Fatalf("revoked sessions = %v, want [%s]", store.revokedSessions, sessionID)
	}
}

func TestLogoutErrors(t *testing.T) {
	t.Run("not found is idempotent", func(t *testing.T) {
		store := &fakeStore{revokeSessionErr: authstore.ErrNotFound}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		if err := svc.Logout(context.Background(), uuid.New()); err != nil {
			t.Fatalf("Logout() error = %v, want nil", err)
		}
		if len(store.revokedSessions) != 1 {
			t.Fatalf("revoked sessions = %d, want 1 attempt", len(store.revokedSessions))
		}
	})

	t.Run("store error", func(t *testing.T) {
		boom := errors.New("update failed")
		store := &fakeStore{revokeSessionErr: boom}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		err = svc.Logout(context.Background(), uuid.New())
		if !errors.Is(err, boom) {
			t.Fatalf("Logout() error = %v, want wrapped boom", err)
		}
	})

	t.Run("nil session id", func(t *testing.T) {
		store := &fakeStore{}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		if err := svc.Logout(context.Background(), uuid.Nil); err == nil {
			t.Fatal("Logout(nil) error = nil, want error")
		}
		if len(store.revokedSessions) != 0 {
			t.Fatal("store must not be called for nil session id")
		}
	})
}

func TestChangePasswordSuccess(t *testing.T) {
	hash := testPasswordHash(t)
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		Role:         authstore.RoleAdmin,
		IsActive:     true,
	}
	currentSessionID := uuid.New()
	otherSessionID := uuid.New()
	store := &fakeStore{
		users: map[string]authstore.User{"admin": user},
		sessionsByHash: map[string]authstore.Session{
			"current": {ID: currentSessionID, UserID: user.ID},
			"other":   {ID: otherSessionID, UserID: user.ID},
		},
	}
	svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}

	const newPassword = "new-secret-456"
	if err := svc.ChangePassword(context.Background(), user.ID, currentSessionID, testLoginPassword, newPassword); err != nil {
		t.Fatalf("ChangePassword() error = %v", err)
	}

	if len(store.passwordUpdates) != 1 {
		t.Fatalf("password updates = %d, want 1", len(store.passwordUpdates))
	}
	update := store.passwordUpdates[0]
	if update.userID != user.ID {
		t.Fatalf("password update user id = %s, want %s", update.userID, user.ID)
	}
	if update.passwordHash == hash || update.passwordHash == newPassword {
		t.Fatal("stored password must be a new hash")
	}
	ok, err := passwordhash.Verify(newPassword, update.passwordHash)
	if err != nil || !ok {
		t.Fatalf("new password hash does not verify: ok=%v err=%v", ok, err)
	}
	ok, err = passwordhash.Verify(testLoginPassword, update.passwordHash)
	if err != nil {
		t.Fatalf("verify old password against new hash: %v", err)
	}
	if ok {
		t.Fatal("old password must not verify against the new hash")
	}
	stored := store.users["admin"]
	if stored.PasswordHash != update.passwordHash {
		t.Fatal("store user password hash was not updated")
	}

	if len(store.revokeExceptCalls) != 1 {
		t.Fatalf("revoke except calls = %d, want 1", len(store.revokeExceptCalls))
	}
	call := store.revokeExceptCalls[0]
	if call.userID != user.ID || call.exceptSessionID != currentSessionID {
		t.Fatalf("revoke except call = %+v, want user=%s except=%s", call, user.ID, currentSessionID)
	}
	current := store.sessionsByHash["current"]
	if current.RevokedAt != nil {
		t.Fatal("current session must remain active")
	}
	other := store.sessionsByHash["other"]
	if other.RevokedAt == nil {
		t.Fatal("other sessions must be revoked")
	}
}

func TestChangePasswordErrors(t *testing.T) {
	boom := errors.New("db unavailable")

	type fixture struct {
		store *fakeStore
		svc   Service
		user  authstore.User
	}
	newFixture := func(t *testing.T) fixture {
		t.Helper()
		user := authstore.User{
			ID:           uuid.New(),
			Username:     "admin",
			PasswordHash: testPasswordHash(t),
			Role:         authstore.RoleAdmin,
			IsActive:     true,
		}
		store := &fakeStore{users: map[string]authstore.User{"admin": user}}
		svc, err := NewService(store, newTestSigner(t, time.Minute), time.Hour)
		if err != nil {
			t.Fatalf("NewService() error = %v", err)
		}
		return fixture{store: store, svc: svc, user: user}
	}

	t.Run("wrong current password", func(t *testing.T) {
		f := newFixture(t)
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), "wrong-password", "new-secret-456")
		if !errors.Is(err, ErrInvalidCurrentPassword) {
			t.Fatalf("ChangePassword() error = %v, want ErrInvalidCurrentPassword", err)
		}
		if len(f.store.passwordUpdates) != 0 || len(f.store.revokeExceptCalls) != 0 {
			t.Fatal("wrong password must not update password or revoke sessions")
		}
	})

	t.Run("user lookup error", func(t *testing.T) {
		f := newFixture(t)
		f.store.getUserByIDErr = boom
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), testLoginPassword, "new-secret-456")
		if !errors.Is(err, boom) {
			t.Fatalf("ChangePassword() error = %v, want wrapped boom", err)
		}
		if len(f.store.passwordUpdates) != 0 || len(f.store.revokeExceptCalls) != 0 {
			t.Fatal("lookup error must not update password or revoke sessions")
		}
	})

	t.Run("user not found", func(t *testing.T) {
		f := newFixture(t)
		f.store.users = map[string]authstore.User{}
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), testLoginPassword, "new-secret-456")
		if !errors.Is(err, authstore.ErrNotFound) {
			t.Fatalf("ChangePassword() error = %v, want ErrNotFound", err)
		}
	})

	t.Run("invalid stored hash", func(t *testing.T) {
		f := newFixture(t)
		user := f.user
		user.PasswordHash = "not-a-valid-hash"
		f.store.users["admin"] = user
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), testLoginPassword, "new-secret-456")
		if !errors.Is(err, passwordhash.ErrInvalidHash) {
			t.Fatalf("ChangePassword() error = %v, want wrapped ErrInvalidHash", err)
		}
		if len(f.store.passwordUpdates) != 0 || len(f.store.revokeExceptCalls) != 0 {
			t.Fatal("invalid hash must not update password or revoke sessions")
		}
	})

	t.Run("update password error", func(t *testing.T) {
		f := newFixture(t)
		f.store.updatePasswordErr = boom
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), testLoginPassword, "new-secret-456")
		if !errors.Is(err, boom) {
			t.Fatalf("ChangePassword() error = %v, want wrapped boom", err)
		}
		if len(f.store.passwordUpdates) != 1 || len(f.store.revokeExceptCalls) != 0 {
			t.Fatalf("updates=%d revokeExcept=%d, want 1 and 0", len(f.store.passwordUpdates), len(f.store.revokeExceptCalls))
		}
	})

	t.Run("revoke other sessions error", func(t *testing.T) {
		f := newFixture(t)
		f.store.revokeExceptErr = boom
		err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.New(), testLoginPassword, "new-secret-456")
		if !errors.Is(err, boom) {
			t.Fatalf("ChangePassword() error = %v, want wrapped boom", err)
		}
		if len(f.store.passwordUpdates) != 1 || len(f.store.revokeExceptCalls) != 1 {
			t.Fatalf("updates=%d revokeExcept=%d, want 1 and 1", len(f.store.passwordUpdates), len(f.store.revokeExceptCalls))
		}
	})

	t.Run("nil ids", func(t *testing.T) {
		f := newFixture(t)
		if err := f.svc.ChangePassword(context.Background(), uuid.Nil, uuid.New(), testLoginPassword, "new-secret-456"); err == nil {
			t.Fatal("expected error for nil user id")
		}
		if err := f.svc.ChangePassword(context.Background(), f.user.ID, uuid.Nil, testLoginPassword, "new-secret-456"); err == nil {
			t.Fatal("expected error for nil session id")
		}
		if len(f.store.passwordUpdates) != 0 || len(f.store.revokeExceptCalls) != 0 {
			t.Fatal("nil ids must not touch the store")
		}
	})
}
