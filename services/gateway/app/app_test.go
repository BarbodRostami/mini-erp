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
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

type stubStore struct {
	authstore.Store
}

type fakeAuthStore struct {
	authstore.Store
	users    map[uuid.UUID]authstore.User
	sessions map[uuid.UUID]authstore.Session
}

func (s *fakeAuthStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	return user, nil
}

func (s *fakeAuthStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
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
	a, err := New(cfg, store, signer, logger)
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

	const (
		dsn      = "postgres://minierp:minierp_dev_password@localhost:5432/minierp?sslmode=disable"
		jwtKey   = "c2VlZC1zZWVkLXNlZWQtc2VlZC1zZWVkLXNlZWQtc2VlZA"
		username = "root"
		password = "s3cret-pass"
		display  = "Root User"
	)
	t.Setenv(HTTPAddrEnv, "127.0.0.1:19090")
	t.Setenv(DatabaseURLEnv, dsn)
	t.Setenv(JWTPrivateKeyEnv, jwtKey)
	t.Setenv(AccessTokenTTLEnv, "30m")
	t.Setenv(RefreshTokenTTLEnv, "24h")
	t.Setenv(AdminUsernameEnv, username)
	t.Setenv(AdminPasswordEnv, password)
	t.Setenv(AdminDisplayNameEnv, display)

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
}

func TestLoadConfigRejectsInvalidDurations(t *testing.T) {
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

	if _, err := New(Config{}, nil, signer, logger); err == nil {
		t.Fatal("expected error for nil store")
	}
	if _, err := New(Config{}, stubStore{}, nil, logger); err == nil {
		t.Fatal("expected error for nil signer")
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
