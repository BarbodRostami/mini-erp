package app

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/passwordhash"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

type stubStore struct {
	authstore.Store
}

type stubLedgerClient struct {
	ledgerclient.API
}

type fakeAuthStore struct {
	authstore.Store
	users          map[uuid.UUID]authstore.User
	sessions       map[uuid.UUID]authstore.Session
	sessionsByHash map[string]uuid.UUID
}

func newFakeAuthStore() *fakeAuthStore {
	return &fakeAuthStore{
		users:          make(map[uuid.UUID]authstore.User),
		sessions:       make(map[uuid.UUID]authstore.Session),
		sessionsByHash: make(map[string]uuid.UUID),
	}
}

func (s *fakeAuthStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	return user, nil
}

func (s *fakeAuthStore) GetUserByUsername(_ context.Context, username string) (authstore.User, error) {
	for _, user := range s.users {
		if user.Username == username {
			return user, nil
		}
	}
	return authstore.User{}, authstore.ErrNotFound
}

func (s *fakeAuthStore) UpdateUserPassword(_ context.Context, id uuid.UUID, passwordHash string) error {
	user, ok := s.users[id]
	if !ok {
		return authstore.ErrNotFound
	}
	user.PasswordHash = passwordHash
	s.users[id] = user
	return nil
}

func (s *fakeAuthStore) CreateSession(_ context.Context, session authstore.Session) (authstore.Session, error) {
	session.ID = uuid.New()
	session.CreatedAt = time.Now().UTC()
	s.sessions[session.ID] = session
	s.sessionsByHash[session.RefreshTokenHash] = session.ID
	return session, nil
}

func (s *fakeAuthStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
}

func (s *fakeAuthStore) GetSessionByRefreshHash(_ context.Context, refreshHash string) (authstore.Session, error) {
	id, ok := s.sessionsByHash[refreshHash]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	session, ok := s.sessions[id]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
}

func (s *fakeAuthStore) UpdateSessionRefresh(_ context.Context, id uuid.UUID, refreshHash string, expiresAt time.Time) error {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.ErrNotFound
	}
	delete(s.sessionsByHash, session.RefreshTokenHash)
	session.RefreshTokenHash = refreshHash
	session.ExpiresAt = expiresAt
	s.sessions[id] = session
	s.sessionsByHash[refreshHash] = id
	return nil
}

func (s *fakeAuthStore) RevokeSession(_ context.Context, id uuid.UUID) error {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.ErrNotFound
	}
	if session.RevokedAt == nil {
		now := time.Now().UTC()
		session.RevokedAt = &now
	}
	s.sessions[id] = session
	return nil
}

func (s *fakeAuthStore) RevokeUserSessionsExcept(_ context.Context, userID, exceptSessionID uuid.UUID) error {
	for id, session := range s.sessions {
		if session.UserID == userID && id != exceptSessionID && session.RevokedAt == nil {
			now := time.Now().UTC()
			session.RevokedAt = &now
			s.sessions[id] = session
		}
	}
	return nil
}

func (s *fakeAuthStore) ListUsers(_ context.Context, limit, offset int) ([]authstore.User, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	users := make([]authstore.User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	sort.Slice(users, func(i, j int) bool {
		if !users[i].CreatedAt.Equal(users[j].CreatedAt) {
			return users[i].CreatedAt.Before(users[j].CreatedAt)
		}
		return users[i].ID.String() < users[j].ID.String()
	})
	if offset >= len(users) {
		return []authstore.User{}, nil
	}
	users = users[offset:]
	if len(users) > limit {
		users = users[:limit]
	}
	return users, nil
}

func (s *fakeAuthStore) CreateUser(_ context.Context, user authstore.User) (authstore.User, error) {
	for _, existing := range s.users {
		if existing.Username == user.Username {
			return authstore.User{}, authstore.ErrConflict
		}
	}
	user.ID = uuid.New()
	now := time.Now().UTC()
	user.CreatedAt = now
	user.UpdatedAt = now
	s.users[user.ID] = user
	return user, nil
}

func (s *fakeAuthStore) UpdateUser(_ context.Context, id uuid.UUID, displayName, role string, isActive bool) (authstore.User, error) {
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	user.DisplayName = displayName
	user.Role = role
	user.IsActive = isActive
	user.UpdatedAt = time.Now().UTC()
	s.users[id] = user
	return user, nil
}

func newTestApp(t *testing.T, cfg Config, logger *slog.Logger) *App {
	t.Helper()
	a, _ := newTestAppWithDeps(t, cfg, stubStore{}, logger)
	return a
}

func newTestAppWithDeps(t *testing.T, cfg Config, store authstore.Store, logger *slog.Logger) (*App, *auth.Signer) {
	t.Helper()
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(key, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	a, err := New(cfg, store, signer, stubLedgerClient{}, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return a, signer
}

func TestLoadConfig(t *testing.T) {
	for _, name := range []string{
		HTTPAddrEnv,
		DatabaseURLEnv,
		JWTPrivateKeyEnv,
		AccessTokenTTLEnv,
		RefreshTokenTTLEnv,
		AdminUsernameEnv,
		AdminPasswordEnv,
		AdminDisplayNameEnv,
		LedgerGRPCAddrEnv,
		LedgerRPCTimeoutEnv,
	} {
		t.Setenv(name, "")
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.HTTPAddr != DefaultHTTPAddr {
		t.Fatalf("expected default addr %q, got %q", DefaultHTTPAddr, cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "" {
		t.Fatalf("expected empty database URL, got %q", cfg.DatabaseURL)
	}
	if cfg.JWTPrivateKey != "" {
		t.Fatalf("expected empty JWT key, got %q", cfg.JWTPrivateKey)
	}
	if cfg.AccessTokenTTL != DefaultAccessTokenTTL || DefaultAccessTokenTTL != 15*time.Minute {
		t.Fatalf("expected 15m access ttl, got %v", cfg.AccessTokenTTL)
	}
	if cfg.RefreshTokenTTL != DefaultRefreshTokenTTL || DefaultRefreshTokenTTL != 168*time.Hour {
		t.Fatalf("expected 168h refresh ttl, got %v", cfg.RefreshTokenTTL)
	}
	if cfg.AdminUsername != DefaultAdminUsername || DefaultAdminUsername != "admin" {
		t.Fatalf("expected default admin username admin, got %q", cfg.AdminUsername)
	}
	if cfg.AdminPassword != DefaultAdminPassword || DefaultAdminPassword != "admin123" {
		t.Fatalf("expected default admin password admin123, got %q", cfg.AdminPassword)
	}
	if cfg.AdminDisplayName != DefaultAdminDisplayName || DefaultAdminDisplayName != "Administrator" {
		t.Fatalf("expected default admin display name Administrator, got %q", cfg.AdminDisplayName)
	}
	if cfg.LedgerGRPCAddr != DefaultLedgerGRPCAddr || DefaultLedgerGRPCAddr != "localhost:18081" {
		t.Fatalf("expected default ledger addr localhost:18081, got %q", cfg.LedgerGRPCAddr)
	}
	if cfg.LedgerRPCTimeout != DefaultLedgerRPCTimeout || DefaultLedgerRPCTimeout != 5*time.Second {
		t.Fatalf("expected default ledger rpc timeout 5s, got %v", cfg.LedgerRPCTimeout)
	}

	const (
		dsn        = "postgres://minierp:minierp_dev_password@localhost:5432/minierp?sslmode=disable"
		jwtKey     = "c2VlZC1zZWVkLXNlZWQtc2VlZC1zZWVkLXNlZWQtc2VlZA"
		username   = "root"
		password   = "s3cret-pass"
		display    = "Root User"
		ledgerAddr = "ledger:18081"
	)
	t.Setenv(HTTPAddrEnv, "127.0.0.1:19090")
	t.Setenv(DatabaseURLEnv, dsn)
	t.Setenv(JWTPrivateKeyEnv, jwtKey)
	t.Setenv(AccessTokenTTLEnv, "30m")
	t.Setenv(RefreshTokenTTLEnv, "24h")
	t.Setenv(AdminUsernameEnv, username)
	t.Setenv(AdminPasswordEnv, password)
	t.Setenv(AdminDisplayNameEnv, display)
	t.Setenv(LedgerGRPCAddrEnv, ledgerAddr)
	t.Setenv(LedgerRPCTimeoutEnv, "2s")

	cfg, err = LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.HTTPAddr != "127.0.0.1:19090" {
		t.Fatalf("expected env addr, got %q", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != dsn {
		t.Fatalf("expected env database URL %q, got %q", dsn, cfg.DatabaseURL)
	}
	if cfg.JWTPrivateKey != jwtKey {
		t.Fatalf("expected env JWT key, got %q", cfg.JWTPrivateKey)
	}
	if cfg.AccessTokenTTL != 30*time.Minute {
		t.Fatalf("expected 30m access ttl, got %v", cfg.AccessTokenTTL)
	}
	if cfg.RefreshTokenTTL != 24*time.Hour {
		t.Fatalf("expected 24h refresh ttl, got %v", cfg.RefreshTokenTTL)
	}
	if cfg.AdminUsername != username || cfg.AdminPassword != password || cfg.AdminDisplayName != display {
		t.Fatalf("unexpected admin config: %+v", cfg)
	}
	if cfg.LedgerGRPCAddr != ledgerAddr {
		t.Fatalf("expected env ledger addr %q, got %q", ledgerAddr, cfg.LedgerGRPCAddr)
	}
	if cfg.LedgerRPCTimeout != 2*time.Second {
		t.Fatalf("expected 2s ledger rpc timeout, got %v", cfg.LedgerRPCTimeout)
	}
}

func TestLoadConfigRejectsInvalidDurations(t *testing.T) {
	t.Setenv(LedgerRPCTimeoutEnv, "")
	t.Setenv(RefreshTokenTTLEnv, "")
	t.Setenv(AccessTokenTTLEnv, "not-a-duration")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error for invalid access token ttl")
	}

	t.Setenv(AccessTokenTTLEnv, "")
	t.Setenv(RefreshTokenTTLEnv, "0s")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error for non-positive refresh token ttl")
	}

	t.Setenv(RefreshTokenTTLEnv, "")
	t.Setenv(LedgerRPCTimeoutEnv, "not-a-duration")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error for invalid ledger rpc timeout")
	}

	t.Setenv(LedgerRPCTimeoutEnv, "0s")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error for zero ledger rpc timeout")
	}

	t.Setenv(LedgerRPCTimeoutEnv, "-1s")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("expected error for negative ledger rpc timeout")
	}
}

func TestNewRejectsNilDependencies(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(key, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

	if _, err := New(Config{}, nil, signer, stubLedgerClient{}, logger); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := New(Config{}, stubStore{}, nil, stubLedgerClient{}, logger); err == nil {
		t.Fatal("expected error for nil signer")
	}
	if _, err := New(Config{}, stubStore{}, signer, nil, logger); err == nil {
		t.Fatal("expected error for nil ledger client")
	}
}

func TestLoginRouteRegistered(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(requestid.Header, "login-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 from login validation, got %d: %s", rec.Code, rec.Body.String())
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success || body.Code != http.StatusBadRequest {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	if body.RequestID != "login-req-1" {
		t.Fatalf("expected request_id login-req-1, got %q", body.RequestID)
	}
	if body.Fields["username"] == "" || body.Fields["password"] == "" {
		t.Fatalf("expected username and password field errors, got %v", body.Fields)
	}
}

func TestHealthz(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", got)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("expected status ok, got %q", body.Status)
	}
}

type testEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNotFoundEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	req.Header.Set(requestid.Header, "req-404")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}
	if got := rec.Header().Get(requestid.Header); got != "req-404" {
		t.Fatalf("expected response header %q, got %q", "req-404", got)
	}

	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusNotFound {
		t.Fatalf("expected body code 404, got %d", body.Code)
	}
	if body.Message != xerror.Message(xerror.CodeNotFound) {
		t.Fatalf("expected message %q, got %q", xerror.Message(xerror.CodeNotFound), body.Message)
	}
	if body.RequestID != "req-404" {
		t.Fatalf("expected request_id req-404, got %q", body.RequestID)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if _, ok := raw["fields"]; ok {
		t.Fatalf("expected fields to be omitted, body: %s", rec.Body.String())
	}
}

func TestMethodNotAllowedEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", rec.Code)
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected body code 405, got %d", body.Code)
	}
	if body.Message != xerror.Message(xerror.CodeMethodNotAllowed) {
		t.Fatalf("expected message %q, got %q", xerror.Message(xerror.CodeMethodNotAllowed), body.Message)
	}
	headerID := rec.Header().Get(requestid.Header)
	if !uuidV4Pattern.MatchString(headerID) {
		t.Fatalf("expected generated UUID request id, got %q", headerID)
	}
	if body.RequestID != headerID {
		t.Fatalf("expected body request_id %q, got %q", headerID, body.RequestID)
	}
}

func TestInvalidRequestIDIsReplaced(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	req.Header.Set(requestid.Header, "bad id!")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	headerID := rec.Header().Get(requestid.Header)
	if !uuidV4Pattern.MatchString(headerID) {
		t.Fatalf("expected generated UUID request id, got %q", headerID)
	}
	if headerID == "bad id!" {
		t.Fatal("expected invalid incoming request id to be replaced")
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.RequestID != headerID {
		t.Fatalf("expected body request_id %q, got %q", headerID, body.RequestID)
	}
}

func TestHealthzPropagatesRequestID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(requestid.Header, "health-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if got := rec.Header().Get(requestid.Header); got != "health-req-1" {
		t.Fatalf("expected response header %q, got %q", "health-req-1", got)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("expected status ok, got %q", body.Status)
	}
}

func TestRequestLogIncludesRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(requestid.Header, "log-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	logs := buf.String()
	if !strings.Contains(logs, `"request_id":"log-req-1"`) {
		t.Fatalf("expected logs to include request_id, got %s", logs)
	}
	if !strings.Contains(logs, `"path":"/healthz"`) {
		t.Fatalf("expected logs to include request path, got %s", logs)
	}
}

func TestMeRouteRequiresAuth(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set(requestid.Header, "req-me-noauth")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}
	if got := rec.Header().Get(requestid.Header); got != "req-me-noauth" {
		t.Fatalf("expected response header %q, got %q", "req-me-noauth", got)
	}

	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusUnauthorized {
		t.Fatalf("expected body code 401, got %d", body.Code)
	}
	if body.Message != xerror.Message(xerror.CodeUnauthorized) {
		t.Fatalf("expected message %q, got %q", xerror.Message(xerror.CodeUnauthorized), body.Message)
	}
	if body.RequestID != "req-me-noauth" {
		t.Fatalf("expected request_id req-me-noauth, got %q", body.RequestID)
	}
}

func TestMeRouteReturnsCurrentUser(t *testing.T) {
	now := time.Now().UTC()
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: "argon2id-hash-must-not-leak",
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	session := authstore.Session{
		ID:               uuid.New(),
		UserID:           user.ID,
		RefreshTokenHash: "refresh-hash",
		ExpiresAt:        now.Add(time.Hour),
		CreatedAt:        now,
	}
	store := &fakeAuthStore{
		users:    map[uuid.UUID]authstore.User{user.ID: user},
		sessions: map[uuid.UUID]authstore.Session{session.ID: session},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, signer := newTestAppWithDeps(t, Config{}, store, logger)

	token, err := signer.IssueAccessToken(user, session.ID)
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(requestid.Header, "req-me-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}

	var body struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		IsActive    bool   `json:"is_active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.ID != user.ID.String() || body.Username != user.Username ||
		body.DisplayName != user.DisplayName || body.Role != user.Role || !body.IsActive {
		t.Fatalf("unexpected /v1/me response: %+v", body)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if len(raw) != 5 {
		t.Fatalf("/v1/me response has %d fields, want 5: %v", len(raw), raw)
	}
	for _, key := range []string{"id", "username", "display_name", "role", "is_active"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("/v1/me response missing field %q: %s", key, rec.Body.String())
		}
	}
	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "argon2id-hash-must-not-leak") {
		t.Fatalf("/v1/me response leaked password hash: %s", rec.Body.String())
	}
}

func doJSONRequest(t *testing.T, handler http.Handler, method, path, body, bearerToken, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+bearerToken)
	}
	if reqID != "" {
		req.Header.Set(requestid.Header, reqID)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type loginTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

func loginForTest(t *testing.T, handler http.Handler, username, password, reqID string) loginTokens {
	t.Helper()
	body, err := json.Marshal(map[string]string{"username": username, "password": password})
	if err != nil {
		t.Fatalf("marshal login body: %v", err)
	}
	rec := doJSONRequest(t, handler, http.MethodPost, "/v1/auth/login", string(body), "", reqID)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var tokens loginTokens
	if err := json.Unmarshal(rec.Body.Bytes(), &tokens); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("login returned empty tokens: %+v", tokens)
	}
	return tokens
}

func newIntegrationApp(t *testing.T) (*App, *fakeAuthStore, uuid.UUID) {
	t.Helper()
	now := time.Now().UTC()
	hash, err := passwordhash.Hash("secret123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	user := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	store := newFakeAuthStore()
	store.users[user.ID] = user
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, _ := newTestAppWithDeps(t, Config{}, store, logger)
	return a, store, user.ID
}

func TestRefreshRouteRegistered(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/refresh", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(requestid.Header, "refresh-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 from refresh validation, got %d: %s", rec.Code, rec.Body.String())
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success || body.Code != http.StatusBadRequest || body.RequestID != "refresh-req-1" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	if body.Fields["refresh_token"] == "" {
		t.Fatalf("expected refresh_token field error, got %v", body.Fields)
	}
}

func TestLogoutRouteRequiresAuth(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	rec := doJSONRequest(t, a.Handler(), http.MethodPost, "/v1/auth/logout", "", "", "logout-req-1")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", rec.Code, rec.Body.String())
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "logout-req-1" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
	if body.Message != xerror.Message(xerror.CodeUnauthorized) {
		t.Fatalf("unexpected message: %q", body.Message)
	}
}

func TestChangePasswordRouteRequiresAuth(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := newTestApp(t, Config{}, logger)

	rec := doJSONRequest(t, a.Handler(), http.MethodPut, "/v1/me/password",
		`{"current_password":"secret123","new_password":"newsecret456"}`, "", "password-req-1")

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected status 401, got %d: %s", rec.Code, rec.Body.String())
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "password-req-1" {
		t.Fatalf("unexpected envelope: %+v", body)
	}
}

func TestRefreshRotationAndLogoutFlow(t *testing.T) {
	a, _, _ := newIntegrationApp(t)
	handler := a.Handler()

	initial := loginForTest(t, handler, "admin", "secret123", "flow-login")

	rec := doJSONRequest(t, handler, http.MethodPost, "/v1/auth/refresh",
		`{"refresh_token":"`+initial.RefreshToken+`"}`, "", "flow-refresh-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("refresh status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var rotated loginTokens
	if err := json.Unmarshal(rec.Body.Bytes(), &rotated); err != nil {
		t.Fatalf("decode refresh response: %v", err)
	}
	if rotated.AccessToken == "" || rotated.RefreshToken == "" {
		t.Fatalf("refresh returned empty tokens: %+v", rotated)
	}
	if rotated.RefreshToken == initial.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/refresh",
		`{"refresh_token":"`+initial.RefreshToken+`"}`, "", "flow-refresh-old")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("old refresh token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	var env testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode old refresh response: %v", err)
	}
	if env.Success || env.Code != http.StatusUnauthorized || env.RequestID != "flow-refresh-old" ||
		env.Message != xerror.Message(xerror.CodeUnauthorized) {
		t.Fatalf("unexpected old refresh envelope: %+v", env)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/logout", "", rotated.AccessToken, "flow-logout")
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("logout body = %s, want status ok", rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/me", "", rotated.AccessToken, "flow-me-after-logout")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("me after logout status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/refresh",
		`{"refresh_token":"`+rotated.RefreshToken+`"}`, "", "flow-refresh-after-logout")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh after logout status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
}

func TestChangePasswordFlow(t *testing.T) {
	a, _, _ := newIntegrationApp(t)
	handler := a.Handler()

	sessionA := loginForTest(t, handler, "admin", "secret123", "pass-login-a")
	sessionB := loginForTest(t, handler, "admin", "secret123", "pass-login-b")

	rec := doJSONRequest(t, handler, http.MethodPut, "/v1/me/password",
		`{"current_password":"wrong-password","new_password":"newsecret456"}`, sessionA.AccessToken, "pass-wrong")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong current password status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	var env testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode wrong password response: %v", err)
	}
	if env.Success || env.Code != http.StatusBadRequest || env.RequestID != "pass-wrong" ||
		env.Message != xerror.Message(xerror.CodeInvalidCurrentPassword) {
		t.Fatalf("unexpected wrong password envelope: %+v", env)
	}

	rec = doJSONRequest(t, handler, http.MethodPut, "/v1/me/password",
		`{"current_password":"secret123","new_password":"newsecret456"}`, sessionA.AccessToken, "pass-change")
	if rec.Code != http.StatusOK {
		t.Fatalf("change password status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("change password body = %s, want status ok", rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/me", "", sessionA.AccessToken, "pass-me-a")
	if rec.Code != http.StatusOK {
		t.Fatalf("current session after password change status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/me", "", sessionB.AccessToken, "pass-me-b")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session after password change status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/refresh",
		`{"refresh_token":"`+sessionB.RefreshToken+`"}`, "", "pass-refresh-b")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("other session refresh after password change status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/refresh",
		`{"refresh_token":"`+sessionA.RefreshToken+`"}`, "", "pass-refresh-a")
	if rec.Code != http.StatusOK {
		t.Fatalf("current session refresh after password change status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/login",
		`{"username":"admin","password":"secret123"}`, "", "pass-login-old")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("login with old password status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/login",
		`{"username":"admin","password":"newsecret456"}`, "", "pass-login-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("login with new password status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestUsersRoutesRBACAndAdminFlow(t *testing.T) {
	now := time.Now().UTC()
	hash, err := passwordhash.Hash("secret123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	admin := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: hash,
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	viewer := authstore.User{
		ID:           uuid.New(),
		Username:     "viewer",
		PasswordHash: hash,
		DisplayName:  "Viewer",
		Role:         authstore.RoleViewer,
		IsActive:     true,
		CreatedAt:    now.Add(time.Second),
		UpdatedAt:    now.Add(time.Second),
	}
	store := newFakeAuthStore()
	store.users[admin.ID] = admin
	store.users[viewer.ID] = viewer
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, _ := newTestAppWithDeps(t, Config{}, store, logger)
	handler := a.Handler()

	adminTokens := loginForTest(t, handler, "admin", "secret123", "users-login-admin")
	viewerTokens := loginForTest(t, handler, "viewer", "secret123", "users-login-viewer")
	createBody := `{"username":"  Accountant ","password":"newpass123","display_name":"Accountant","role":"accountant"}`

	rec := doJSONRequest(t, handler, http.MethodGet, "/v1/users", "", "", "users-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("list without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/users", "", viewerTokens.AccessToken, "users-viewer")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("list as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	var env testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode forbidden envelope: %v", err)
	}
	if env.Success || env.Code != http.StatusForbidden || env.RequestID != "users-viewer" ||
		env.Message != xerror.Message(xerror.CodeForbidden) {
		t.Fatalf("unexpected forbidden envelope: %+v", env)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/users", createBody, viewerTokens.AccessToken, "users-viewer-create")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/users?limit=1&offset=0", "", adminTokens.AccessToken, "users-list")
	if rec.Code != http.StatusOK {
		t.Fatalf("list as admin status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []struct {
			ID          string `json:"id"`
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
			Role        string `json:"role"`
			IsActive    bool   `json:"is_active"`
			CreatedAt   string `json:"created_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != admin.ID.String() || list.Items[0].Role != authstore.RoleAdmin {
		t.Fatalf("unexpected limited list: %+v", list.Items)
	}
	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), hash) {
		t.Fatalf("list leaked password hash: %s", rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/users", createBody, adminTokens.AccessToken, "users-create")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create as admin status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID          string `json:"id"`
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		IsActive    bool   `json:"is_active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created user: %v", err)
	}
	if created.ID == "" || created.Username != "accountant" || created.Role != authstore.RoleAccountant || !created.IsActive {
		t.Fatalf("unexpected created user: %+v", created)
	}
	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "newpass123") || strings.Contains(rec.Body.String(), hash) {
		t.Fatalf("create leaked password data: %s", rec.Body.String())
	}

	loginForTest(t, handler, "accountant", "newpass123", "users-login-accountant")

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/users", createBody, adminTokens.AccessToken, "users-create-conflict")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want 409: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPatch, "/v1/users/"+admin.ID.String(), `{"is_active":false}`, adminTokens.AccessToken, "users-self-off")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("self deactivate status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPatch, "/v1/users/"+created.ID,
		`{"display_name":"Updated Accountant","role":"viewer","is_active":false}`, adminTokens.AccessToken, "users-update")
	if rec.Code != http.StatusOK {
		t.Fatalf("update as admin status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var updated struct {
		DisplayName string `json:"display_name"`
		Role        string `json:"role"`
		IsActive    bool   `json:"is_active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("decode updated user: %v", err)
	}
	if updated.DisplayName != "Updated Accountant" || updated.Role != authstore.RoleViewer || updated.IsActive {
		t.Fatalf("unexpected updated user: %+v", updated)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/auth/login",
		`{"username":"accountant","password":"newpass123"}`, "", "users-login-inactive")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("login after deactivation status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}
