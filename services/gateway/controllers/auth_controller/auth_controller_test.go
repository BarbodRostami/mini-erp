package authcontroller

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

type fakeService struct {
	calls       int
	gotUsername string
	gotPassword string
	result      auth.LoginResult
	err         error

	refreshCalls  []string
	refreshResult auth.LoginResult
	refreshErr    error

	logoutCalls []uuid.UUID
	logoutErr   error

	changePasswordCalls []changePasswordCall
	changePasswordErr   error
}

type changePasswordCall struct {
	userID          uuid.UUID
	sessionID       uuid.UUID
	currentPassword string
	newPassword     string
}

func (f *fakeService) Login(_ context.Context, username, password string) (auth.LoginResult, error) {
	f.calls++
	f.gotUsername = username
	f.gotPassword = password
	return f.result, f.err
}

func (f *fakeService) Refresh(_ context.Context, refreshToken string) (auth.LoginResult, error) {
	f.refreshCalls = append(f.refreshCalls, refreshToken)
	return f.refreshResult, f.refreshErr
}

func (f *fakeService) Logout(_ context.Context, sessionID uuid.UUID) error {
	f.logoutCalls = append(f.logoutCalls, sessionID)
	return f.logoutErr
}

func (f *fakeService) ChangePassword(_ context.Context, userID, currentSessionID uuid.UUID, currentPassword, newPassword string) error {
	f.changePasswordCalls = append(f.changePasswordCalls, changePasswordCall{
		userID:          userID,
		sessionID:       currentSessionID,
		currentPassword: currentPassword,
		newPassword:     newPassword,
	})
	return f.changePasswordErr
}

type errorEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func doLogin(t *testing.T, svc Service, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := New(svc)
	handler := requestid.Middleware(http.HandlerFunc(h.Login))
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(requestid.Header, "req-login-1")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestLoginSuccess(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		result: auth.LoginResult{
			AccessToken:  "access-token-value",
			RefreshToken: "refresh-token-value",
			ExpiresIn:    900,
			User: authstore.User{
				ID:           userID,
				Username:     "admin",
				PasswordHash: "argon2id-hash-must-not-leak",
				DisplayName:  "Administrator",
				Role:         authstore.RoleAdmin,
				IsActive:     true,
			},
		},
	}

	rec := doLogin(t, svc, `{"username":"  Admin ","password":"secret123"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if svc.calls != 1 {
		t.Fatalf("service calls = %d, want 1", svc.calls)
	}
	if svc.gotUsername != "  Admin " || svc.gotPassword != "secret123" {
		t.Fatalf("service received username=%q password=%q", svc.gotUsername, svc.gotPassword)
	}

	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		User         struct {
			ID          string `json:"id"`
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
			Role        string `json:"role"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AccessToken != "access-token-value" {
		t.Fatalf("access_token = %q", body.AccessToken)
	}
	if body.RefreshToken != "refresh-token-value" {
		t.Fatalf("refresh_token = %q", body.RefreshToken)
	}
	if body.TokenType != "Bearer" {
		t.Fatalf("token_type = %q, want Bearer", body.TokenType)
	}
	if body.ExpiresIn != 900 {
		t.Fatalf("expires_in = %d, want 900", body.ExpiresIn)
	}
	if body.User.ID != userID.String() || body.User.Username != "admin" ||
		body.User.DisplayName != "Administrator" || body.User.Role != authstore.RoleAdmin {
		t.Fatalf("unexpected user response: %+v", body.User)
	}

	if strings.Contains(rec.Body.String(), "password_hash") || strings.Contains(rec.Body.String(), "argon2id-hash-must-not-leak") {
		t.Fatalf("response leaked password hash: %s", rec.Body.String())
	}
	var raw struct {
		AccessToken  string         `json:"access_token"`
		RefreshToken string         `json:"refresh_token"`
		TokenType    string         `json:"token_type"`
		ExpiresIn    int            `json:"expires_in"`
		User         map[string]any `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if len(raw.User) != 4 {
		t.Fatalf("user response has %d fields, want 4: %v", len(raw.User), raw.User)
	}
}

func TestLoginValidationErrors(t *testing.T) {
	cases := []struct {
		name         string
		body         string
		wantFields   map[string]string
		expectFields bool
	}{
		{
			name: "missing username",
			body: `{"password":"secret123"}`,
			wantFields: map[string]string{
				"username": "این فیلد الزامی است.",
			},
			expectFields: true,
		},
		{
			name: "missing password",
			body: `{"username":"admin"}`,
			wantFields: map[string]string{
				"password": "این فیلد الزامی است.",
			},
			expectFields: true,
		},
		{
			name: "short password",
			body: `{"username":"admin","password":"12345"}`,
			wantFields: map[string]string{
				"password": "طول این فیلد نباید کمتر از 6 کاراکتر باشد.",
			},
			expectFields: true,
		},
		{
			name:         "invalid json",
			body:         `{"username":`,
			expectFields: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{}
			rec := doLogin(t, svc, tc.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if svc.calls != 0 {
				t.Fatalf("service calls = %d, want 0", svc.calls)
			}

			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Success {
				t.Fatal("expected success=false")
			}
			if env.Code != http.StatusBadRequest {
				t.Fatalf("code = %d, want 400", env.Code)
			}
			if env.RequestID != "req-login-1" {
				t.Fatalf("request_id = %q, want req-login-1", env.RequestID)
			}
			if tc.expectFields {
				if env.Message != xerror.Message(xerror.CodeValidation) {
					t.Fatalf("message = %q, want validation catalog message", env.Message)
				}
				if len(env.Fields) != len(tc.wantFields) {
					t.Fatalf("fields = %v, want %v", env.Fields, tc.wantFields)
				}
				for field, want := range tc.wantFields {
					if env.Fields[field] != want {
						t.Fatalf("fields[%q] = %q, want %q", field, env.Fields[field], want)
					}
				}
			} else {
				if env.Message != xerror.Message(xerror.CodeBadRequest) {
					t.Fatalf("message = %q, want bad request catalog message", env.Message)
				}
				if len(env.Fields) != 0 {
					t.Fatalf("expected fields to be omitted, got %v", env.Fields)
				}
			}
		})
	}
}

func TestLoginErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
	}{
		{
			name:       "invalid credentials",
			err:        fmt.Errorf("wrapped: %w", auth.ErrInvalidCredentials),
			wantStatus: http.StatusUnauthorized,
			wantCode:   xerror.CodeUnauthorized,
		},
		{
			name:       "inactive user",
			err:        auth.ErrInactiveUser,
			wantStatus: http.StatusForbidden,
			wantCode:   xerror.CodeForbidden,
		},
		{
			name:       "internal error",
			err:        errors.New("raw database detail"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   xerror.CodeInternal,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{err: tc.err}
			rec := doLogin(t, svc, `{"username":"admin","password":"secret123"}`)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Success {
				t.Fatal("expected success=false")
			}
			if env.Code != tc.wantStatus {
				t.Fatalf("code = %d, want %d", env.Code, tc.wantStatus)
			}
			if env.Message != xerror.Message(tc.wantCode) {
				t.Fatalf("message = %q, want %q", env.Message, xerror.Message(tc.wantCode))
			}
			if env.RequestID != "req-login-1" {
				t.Fatalf("request_id = %q, want req-login-1", env.RequestID)
			}
			if strings.Contains(rec.Body.String(), "raw database detail") || strings.Contains(rec.Body.String(), "wrapped:") {
				t.Fatalf("response leaked internal error: %s", rec.Body.String())
			}
		})
	}
}

func TestMeWithoutAuthenticatedUser(t *testing.T) {
	h := New(&fakeService{})
	handler := requestid.Middleware(http.HandlerFunc(h.Me))

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set(requestid.Header, "req-me-noauth")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Success {
		t.Fatal("expected success=false")
	}
	if env.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d, want 401", env.Code)
	}
	if env.Message != xerror.Message(xerror.CodeUnauthorized) {
		t.Fatalf("message = %q, want %q", env.Message, xerror.Message(xerror.CodeUnauthorized))
	}
	if env.RequestID != "req-me-noauth" {
		t.Fatalf("request_id = %q, want req-me-noauth", env.RequestID)
	}
}

type handlerAuthStore struct {
	authstore.Store
	user    authstore.User
	session authstore.Session
}

func (s *handlerAuthStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	if id != s.session.ID {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return s.session, nil
}

func (s *handlerAuthStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	if id != s.user.ID {
		return authstore.User{}, authstore.ErrNotFound
	}
	return s.user, nil
}

type protectedFixture struct {
	handler http.Handler
	user    authstore.User
	session authstore.Session
	token   string
}

func newProtectedFixture(t *testing.T, endpoint http.HandlerFunc) *protectedFixture {
	t.Helper()

	key, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(key, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}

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
	store := &handlerAuthStore{user: user, session: session}
	token, err := signer.IssueAccessToken(user, session.ID)
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}

	handler := requestid.Middleware(middlewares.AuthMiddleware(store, signer.PublicKey())(endpoint))
	return &protectedFixture{handler: handler, user: user, session: session, token: token}
}

func (f *protectedFixture) do(t *testing.T, method, path, body, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set(requestid.Header, reqID)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, req)
	return rec
}

func doPublicRequest(t *testing.T, endpoint http.HandlerFunc, method, path, body, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(requestid.Header, reqID)
	rec := httptest.NewRecorder()
	requestid.Middleware(endpoint).ServeHTTP(rec, req)
	return rec
}

func assertControllerError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) errorEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if env.Success {
		t.Fatal("expected success=false")
	}
	if env.Code != wantStatus {
		t.Fatalf("code = %d, want %d", env.Code, wantStatus)
	}
	if env.Message != xerror.Message(wantCode) {
		t.Fatalf("message = %q, want %q", env.Message, xerror.Message(wantCode))
	}
	if env.RequestID != reqID {
		t.Fatalf("request_id = %q, want %q", env.RequestID, reqID)
	}
	return env
}

func assertStatusOKResponse(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(raw) != 1 {
		t.Fatalf("response has %d fields, want 1: %s", len(raw), rec.Body.String())
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("status = %q, want ok", body.Status)
	}
}

func TestRefreshSuccess(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		refreshResult: auth.LoginResult{
			AccessToken:  "new-access-token",
			RefreshToken: "new-refresh-token",
			ExpiresIn:    900,
			User: authstore.User{
				ID:           userID,
				Username:     "admin",
				PasswordHash: "argon2id-hash-must-not-leak",
				DisplayName:  "Administrator",
				Role:         authstore.RoleAdmin,
				IsActive:     true,
			},
		},
	}
	h := New(svc)

	rec := doPublicRequest(t, h.Refresh, http.MethodPost, "/v1/auth/refresh", `{"refresh_token":"old-refresh-token"}`, "req-refresh-1")

	if len(svc.refreshCalls) != 1 || svc.refreshCalls[0] != "old-refresh-token" {
		t.Fatalf("refresh calls = %v, want [old-refresh-token]", svc.refreshCalls)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	var body struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		ExpiresIn    int    `json:"expires_in"`
		User         struct {
			ID          string `json:"id"`
			Username    string `json:"username"`
			DisplayName string `json:"display_name"`
			Role        string `json:"role"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AccessToken != "new-access-token" || body.RefreshToken != "new-refresh-token" {
		t.Fatalf("unexpected tokens: access=%q refresh=%q", body.AccessToken, body.RefreshToken)
	}
	if body.TokenType != "Bearer" || body.ExpiresIn != 900 {
		t.Fatalf("unexpected token metadata: type=%q expires_in=%d", body.TokenType, body.ExpiresIn)
	}
	if body.User.ID != userID.String() || body.User.Username != "admin" ||
		body.User.DisplayName != "Administrator" || body.User.Role != authstore.RoleAdmin {
		t.Fatalf("unexpected user response: %+v", body.User)
	}
	if strings.Contains(rec.Body.String(), "argon2id-hash-must-not-leak") {
		t.Fatalf("response leaked password hash: %s", rec.Body.String())
	}
}

func TestRefreshValidationErrors(t *testing.T) {
	cases := []struct {
		name         string
		body         string
		wantMessage  string
		wantFields   map[string]string
		expectFields bool
	}{
		{
			name:         "missing refresh token",
			body:         `{}`,
			wantFields:   map[string]string{"refresh_token": "این فیلد الزامی است."},
			expectFields: true,
		},
		{
			name:         "empty refresh token",
			body:         `{"refresh_token":""}`,
			wantFields:   map[string]string{"refresh_token": "این فیلد الزامی است."},
			expectFields: true,
		},
		{
			name:        "invalid json",
			body:        `{"refresh_token":`,
			wantMessage: xerror.Message(xerror.CodeBadRequest),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{}
			h := New(svc)
			rec := doPublicRequest(t, h.Refresh, http.MethodPost, "/v1/auth/refresh", tc.body, "req-refresh-val")

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if len(svc.refreshCalls) != 0 {
				t.Fatalf("service calls = %d, want 0", len(svc.refreshCalls))
			}
			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Success || env.Code != http.StatusBadRequest || env.RequestID != "req-refresh-val" {
				t.Fatalf("unexpected envelope: %+v", env)
			}
			if tc.expectFields {
				if env.Message != xerror.Message(xerror.CodeValidation) {
					t.Fatalf("message = %q, want validation catalog message", env.Message)
				}
				if len(env.Fields) != len(tc.wantFields) {
					t.Fatalf("fields = %v, want %v", env.Fields, tc.wantFields)
				}
				for field, want := range tc.wantFields {
					if env.Fields[field] != want {
						t.Fatalf("fields[%q] = %q, want %q", field, env.Fields[field], want)
					}
				}
			} else {
				if env.Message != tc.wantMessage {
					t.Fatalf("message = %q, want %q", env.Message, tc.wantMessage)
				}
				if len(env.Fields) != 0 {
					t.Fatalf("expected no fields, got %v", env.Fields)
				}
			}
		})
	}
}

func TestRefreshErrorMapping(t *testing.T) {
	t.Run("invalid refresh token", func(t *testing.T) {
		svc := &fakeService{refreshErr: fmt.Errorf("wrapped: %w", auth.ErrInvalidRefreshToken)}
		h := New(svc)
		rec := doPublicRequest(t, h.Refresh, http.MethodPost, "/v1/auth/refresh", `{"refresh_token":"bad-token"}`, "req-refresh-bad")

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-refresh-bad")
		if len(svc.refreshCalls) != 1 || svc.refreshCalls[0] != "bad-token" {
			t.Fatalf("refresh calls = %v, want [bad-token]", svc.refreshCalls)
		}
	})

	t.Run("internal error", func(t *testing.T) {
		svc := &fakeService{refreshErr: errors.New("raw refresh database detail")}
		h := New(svc)
		rec := doPublicRequest(t, h.Refresh, http.MethodPost, "/v1/auth/refresh", `{"refresh_token":"any-token"}`, "req-refresh-err")

		assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-refresh-err")
		if strings.Contains(rec.Body.String(), "raw refresh database detail") || strings.Contains(rec.Body.String(), "wrapped:") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})
}

func TestLogoutSuccess(t *testing.T) {
	svc := &fakeService{}
	h := New(svc)
	f := newProtectedFixture(t, h.Logout)

	rec := f.do(t, http.MethodPost, "/v1/auth/logout", "", "req-logout-1")

	assertStatusOKResponse(t, rec)
	if len(svc.logoutCalls) != 1 || svc.logoutCalls[0] != f.session.ID {
		t.Fatalf("logout calls = %v, want [%s]", svc.logoutCalls, f.session.ID)
	}
}

func TestLogoutRequiresAuth(t *testing.T) {
	t.Run("middleware rejects missing token", func(t *testing.T) {
		svc := &fakeService{}
		h := New(svc)
		f := newProtectedFixture(t, h.Logout)

		req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
		req.Header.Set(requestid.Header, "req-logout-noauth")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-logout-noauth")
		if len(svc.logoutCalls) != 0 {
			t.Fatalf("logout service calls = %d, want 0", len(svc.logoutCalls))
		}
	})

	t.Run("handler without session context", func(t *testing.T) {
		svc := &fakeService{}
		h := New(svc)
		rec := doPublicRequest(t, h.Logout, http.MethodPost, "/v1/auth/logout", "", "req-logout-direct")

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-logout-direct")
		if len(svc.logoutCalls) != 0 {
			t.Fatalf("logout service calls = %d, want 0", len(svc.logoutCalls))
		}
	})
}

func TestLogoutErrorMapping(t *testing.T) {
	svc := &fakeService{logoutErr: errors.New("raw logout store detail")}
	h := New(svc)
	f := newProtectedFixture(t, h.Logout)

	rec := f.do(t, http.MethodPost, "/v1/auth/logout", "", "req-logout-err")

	assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-logout-err")
	if strings.Contains(rec.Body.String(), "raw logout store detail") {
		t.Fatalf("response leaked internal error: %s", rec.Body.String())
	}
}

func TestChangePasswordSuccess(t *testing.T) {
	svc := &fakeService{}
	h := New(svc)
	f := newProtectedFixture(t, h.ChangePassword)

	rec := f.do(t, http.MethodPut, "/v1/me/password", `{"current_password":"secret123","new_password":"newsecret456"}`, "req-pass-1")

	assertStatusOKResponse(t, rec)
	if len(svc.changePasswordCalls) != 1 {
		t.Fatalf("change password calls = %d, want 1", len(svc.changePasswordCalls))
	}
	call := svc.changePasswordCalls[0]
	if call.userID != f.user.ID || call.sessionID != f.session.ID {
		t.Fatalf("change password ids = user %s session %s, want user %s session %s", call.userID, call.sessionID, f.user.ID, f.session.ID)
	}
	if call.currentPassword != "secret123" || call.newPassword != "newsecret456" {
		t.Fatalf("change password payload = current %q new %q", call.currentPassword, call.newPassword)
	}
}

func TestChangePasswordValidationErrors(t *testing.T) {
	cases := []struct {
		name         string
		body         string
		wantMessage  string
		wantFields   map[string]string
		expectFields bool
	}{
		{
			name: "missing both fields",
			body: `{}`,
			wantFields: map[string]string{
				"current_password": "این فیلد الزامی است.",
				"new_password":     "این فیلد الزامی است.",
			},
			expectFields: true,
		},
		{
			name: "missing new password",
			body: `{"current_password":"secret123"}`,
			wantFields: map[string]string{
				"new_password": "این فیلد الزامی است.",
			},
			expectFields: true,
		},
		{
			name: "short new password",
			body: `{"current_password":"secret123","new_password":"12345"}`,
			wantFields: map[string]string{
				"new_password": "طول این فیلد نباید کمتر از 6 کاراکتر باشد.",
			},
			expectFields: true,
		},
		{
			name:        "invalid json",
			body:        `{"current_password":`,
			wantMessage: xerror.Message(xerror.CodeBadRequest),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &fakeService{}
			h := New(svc)
			rec := doPublicRequest(t, h.ChangePassword, http.MethodPut, "/v1/me/password", tc.body, "req-pass-val")

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", rec.Code, rec.Body.String())
			}
			if len(svc.changePasswordCalls) != 0 {
				t.Fatalf("service calls = %d, want 0", len(svc.changePasswordCalls))
			}
			var env errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if env.Success || env.Code != http.StatusBadRequest || env.RequestID != "req-pass-val" {
				t.Fatalf("unexpected envelope: %+v", env)
			}
			if tc.expectFields {
				if env.Message != xerror.Message(xerror.CodeValidation) {
					t.Fatalf("message = %q, want validation catalog message", env.Message)
				}
				if len(env.Fields) != len(tc.wantFields) {
					t.Fatalf("fields = %v, want %v", env.Fields, tc.wantFields)
				}
				for field, want := range tc.wantFields {
					if env.Fields[field] != want {
						t.Fatalf("fields[%q] = %q, want %q", field, env.Fields[field], want)
					}
				}
			} else {
				if env.Message != tc.wantMessage {
					t.Fatalf("message = %q, want %q", env.Message, tc.wantMessage)
				}
				if len(env.Fields) != 0 {
					t.Fatalf("expected no fields, got %v", env.Fields)
				}
			}
		})
	}
}

func TestChangePasswordErrorMapping(t *testing.T) {
	const validBody = `{"current_password":"secret123","new_password":"newsecret456"}`

	t.Run("wrong current password", func(t *testing.T) {
		svc := &fakeService{changePasswordErr: auth.ErrInvalidCurrentPassword}
		h := New(svc)
		f := newProtectedFixture(t, h.ChangePassword)

		rec := f.do(t, http.MethodPut, "/v1/me/password", validBody, "req-pass-wrong")

		env := assertControllerError(t, rec, http.StatusBadRequest, xerror.CodeInvalidCurrentPassword, "req-pass-wrong")
		if !strings.Contains(env.Message, "رمز") {
			t.Fatalf("expected Persian password error message, got %q", env.Message)
		}
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
	})

	t.Run("user not found", func(t *testing.T) {
		svc := &fakeService{changePasswordErr: fmt.Errorf("auth: get user: %w", authstore.ErrNotFound)}
		h := New(svc)
		f := newProtectedFixture(t, h.ChangePassword)

		rec := f.do(t, http.MethodPut, "/v1/me/password", validBody, "req-pass-missing")

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-pass-missing")
	})

	t.Run("internal error", func(t *testing.T) {
		svc := &fakeService{changePasswordErr: errors.New("raw password hash detail")}
		h := New(svc)
		f := newProtectedFixture(t, h.ChangePassword)

		rec := f.do(t, http.MethodPut, "/v1/me/password", validBody, "req-pass-err")

		assertControllerError(t, rec, http.StatusInternalServerError, xerror.CodeInternal, "req-pass-err")
		if strings.Contains(rec.Body.String(), "raw password hash detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})
}

func TestChangePasswordRequiresAuth(t *testing.T) {
	const validBody = `{"current_password":"secret123","new_password":"newsecret456"}`

	t.Run("middleware rejects missing token", func(t *testing.T) {
		svc := &fakeService{}
		h := New(svc)
		f := newProtectedFixture(t, h.ChangePassword)

		req := httptest.NewRequest(http.MethodPut, "/v1/me/password", strings.NewReader(validBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(requestid.Header, "req-pass-noauth")
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, req)

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-pass-noauth")
		if len(svc.changePasswordCalls) != 0 {
			t.Fatalf("change password service calls = %d, want 0", len(svc.changePasswordCalls))
		}
	})

	t.Run("handler without auth context", func(t *testing.T) {
		svc := &fakeService{}
		h := New(svc)
		rec := doPublicRequest(t, h.ChangePassword, http.MethodPut, "/v1/me/password", validBody, "req-pass-direct")

		assertControllerError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "req-pass-direct")
		if len(svc.changePasswordCalls) != 0 {
			t.Fatalf("change password service calls = %d, want 0", len(svc.changePasswordCalls))
		}
	})
}
