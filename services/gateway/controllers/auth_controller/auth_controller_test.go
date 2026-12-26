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

	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

type fakeService struct {
	calls       int
	gotUsername string
	gotPassword string
	result      auth.LoginResult
	err         error
}

func (f *fakeService) Login(_ context.Context, username, password string) (auth.LoginResult, error) {
	f.calls++
	f.gotUsername = username
	f.gotPassword = password
	return f.result, f.err
}

type errorEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func doLogin(t *testing.T, svc LoginService, body string) *httptest.ResponseRecorder {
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
