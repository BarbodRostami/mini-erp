package middlewares

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const testRequestID = "req-auth-1"

type fakeStore struct {
	authstore.Store

	session    authstore.Session
	sessionErr error
	user       authstore.User
	userErr    error

	sessionCalls int
	gotSessionID uuid.UUID
	userCalls    int
	gotUserID    uuid.UUID
}

func (s *fakeStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	s.sessionCalls++
	s.gotSessionID = id
	if s.sessionErr != nil {
		return authstore.Session{}, s.sessionErr
	}
	return s.session, nil
}

func (s *fakeStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	s.userCalls++
	s.gotUserID = id
	if s.userErr != nil {
		return authstore.User{}, s.userErr
	}
	return s.user, nil
}

type authFixture struct {
	store      *fakeStore
	signer     *auth.Signer
	privateKey ed25519.PrivateKey
	user       authstore.User
	session    authstore.Session
}

func newAuthFixture(t *testing.T) *authFixture {
	t.Helper()

	privateKey, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := auth.NewSigner(privateKey, auth.DefaultAccessTokenTTL)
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
	store := &fakeStore{session: session, user: user}
	return &authFixture{
		store:      store,
		signer:     signer,
		privateKey: privateKey,
		user:       user,
		session:    session,
	}
}

func (f *authFixture) token(t *testing.T) string {
	t.Helper()
	token, err := f.signer.IssueAccessToken(f.user, f.session.ID)
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}
	return token
}

type nextCapture struct {
	called    bool
	user      authstore.User
	userOK    bool
	sessionID uuid.UUID
	sessionOK bool
}

func (f *authFixture) serve(t *testing.T, authHeader string) (*httptest.ResponseRecorder, *nextCapture) {
	t.Helper()

	capture := &nextCapture{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capture.called = true
		capture.user, capture.userOK = UserFromContext(r.Context())
		capture.sessionID, capture.sessionOK = SessionIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	handler := requestid.Middleware(AuthMiddleware(f.store, f.signer.PublicKey())(next))

	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	req.Header.Set(requestid.Header, testRequestID)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, capture
}

type errorEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func assertErrorEnvelope(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code) errorEnvelope {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	if got := rec.Header().Get(requestid.Header); got != testRequestID {
		t.Fatalf("response X-Request-ID = %q, want %q", got, testRequestID)
	}

	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v; body=%s", err, rec.Body.String())
	}
	if env.Success {
		t.Fatal("expected success=false")
	}
	if env.Code != wantStatus || env.Code != xerror.Status(wantCode) {
		t.Fatalf("code = %d, want %d", env.Code, wantStatus)
	}
	if env.Message != xerror.Message(wantCode) {
		t.Fatalf("message = %q, want %q", env.Message, xerror.Message(wantCode))
	}
	if env.RequestID != testRequestID {
		t.Fatalf("request_id = %q, want %q", env.RequestID, testRequestID)
	}
	if len(env.Fields) != 0 {
		t.Fatalf("expected no fields, got %v", env.Fields)
	}
	return env
}

func assertUnauthorized(t *testing.T, rec *httptest.ResponseRecorder, capture *nextCapture) {
	t.Helper()
	assertErrorEnvelope(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized)
	if capture.called {
		t.Fatal("next handler must not be called on unauthorized request")
	}
}

func TestAuthMiddlewareValidToken(t *testing.T) {
	f := newAuthFixture(t)
	rec, capture := f.serve(t, "Bearer "+f.token(t))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if !capture.called {
		t.Fatal("next handler was not called")
	}
	if !capture.userOK || capture.user != f.user {
		t.Fatalf("context user = %+v (ok=%v), want %+v", capture.user, capture.userOK, f.user)
	}
	if !capture.sessionOK || capture.sessionID != f.session.ID {
		t.Fatalf("context session id = %v (ok=%v), want %v", capture.sessionID, capture.sessionOK, f.session.ID)
	}
	if f.store.sessionCalls != 1 || f.store.gotSessionID != f.session.ID {
		t.Fatalf("session lookup = %d calls for %v, want 1 call for %v", f.store.sessionCalls, f.store.gotSessionID, f.session.ID)
	}
	if f.store.userCalls != 1 || f.store.gotUserID != f.user.ID {
		t.Fatalf("user lookup = %d calls for %v, want 1 call for %v", f.store.userCalls, f.store.gotUserID, f.user.ID)
	}
}

func TestAuthMiddlewareAcceptsCaseInsensitiveBearerScheme(t *testing.T) {
	f := newAuthFixture(t)
	rec, capture := f.serve(t, "bearer "+f.token(t))

	if rec.Code != http.StatusOK || !capture.called {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestAuthMiddlewareHeaderErrors(t *testing.T) {
	f := newAuthFixture(t)
	token := f.token(t)

	cases := []struct {
		name   string
		header string
	}{
		{name: "missing header", header: ""},
		{name: "wrong scheme", header: "Basic " + token},
		{name: "token scheme instead of bearer", header: "Token " + token},
		{name: "missing token", header: "Bearer"},
		{name: "empty token", header: "Bearer "},
		{name: "extra parts", header: "Bearer " + token + " extra"},
		{name: "token without scheme", header: token},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAuthFixture(t)
			rec, capture := f.serve(t, tc.header)
			assertUnauthorized(t, rec, capture)
			if f.store.sessionCalls != 0 || f.store.userCalls != 0 {
				t.Fatalf("store must not be called on header error, got session=%d user=%d", f.store.sessionCalls, f.store.userCalls)
			}
		})
	}
}

func TestAuthMiddlewareTokenErrors(t *testing.T) {
	expiredSignerKey, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	expiredSigner, err := auth.NewSigner(expiredSignerKey, time.Millisecond)
	if err != nil {
		t.Fatalf("new expired signer: %v", err)
	}

	otherKey, err := authtoken.GenerateKey()
	if err != nil {
		t.Fatalf("generate other key: %v", err)
	}
	otherSigner, err := auth.NewSigner(otherKey, auth.DefaultAccessTokenTTL)
	if err != nil {
		t.Fatalf("new other signer: %v", err)
	}

	cases := []struct {
		name  string
		token func(t *testing.T, f *authFixture) string
	}{
		{
			name: "expired token",
			token: func(t *testing.T, f *authFixture) string {
				t.Helper()
				token, err := expiredSigner.IssueAccessToken(f.user, f.session.ID)
				if err != nil {
					t.Fatalf("issue expired token: %v", err)
				}
				return token
			},
		},
		{
			name: "tampered signature",
			token: func(t *testing.T, f *authFixture) string {
				t.Helper()
				parts := strings.Split(f.token(t), ".")
				if len(parts) != 3 {
					t.Fatalf("unexpected token format: %q", f.token(t))
				}
				sig := []byte(parts[2])
				mid := len(sig) / 2
				if sig[mid] == 'x' {
					sig[mid] = 'y'
				} else {
					sig[mid] = 'x'
				}
				return parts[0] + "." + parts[1] + "." + string(sig)
			},
		},
		{
			name: "signed with another key",
			token: func(t *testing.T, f *authFixture) string {
				t.Helper()
				token, err := otherSigner.IssueAccessToken(f.user, f.session.ID)
				if err != nil {
					t.Fatalf("issue other token: %v", err)
				}
				return token
			},
		},
		{
			name: "malformed token",
			token: func(t *testing.T, f *authFixture) string {
				return "not-a-jwt"
			},
		},
		{
			name: "invalid subject claim",
			token: func(t *testing.T, f *authFixture) string {
				t.Helper()
				token, err := authtoken.Sign(f.privateKey, authtoken.Claims{
					SessionID: f.session.ID.String(),
					RegisteredClaims: jwt.RegisteredClaims{
						Subject: "not-a-uuid",
					},
				}, time.Hour)
				if err != nil {
					t.Fatalf("sign token: %v", err)
				}
				return token
			},
		},
		{
			name: "invalid session id claim",
			token: func(t *testing.T, f *authFixture) string {
				t.Helper()
				token, err := authtoken.Sign(f.privateKey, authtoken.Claims{
					SessionID: "not-a-uuid",
					RegisteredClaims: jwt.RegisteredClaims{
						Subject: f.user.ID.String(),
					},
				}, time.Hour)
				if err != nil {
					t.Fatalf("sign token: %v", err)
				}
				return token
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAuthFixture(t)
			rec, capture := f.serve(t, "Bearer "+tc.token(t, f))
			assertUnauthorized(t, rec, capture)
			if f.store.sessionCalls != 0 || f.store.userCalls != 0 {
				t.Fatalf("store must not be called on token error, got session=%d user=%d", f.store.sessionCalls, f.store.userCalls)
			}
		})
	}
}

func TestAuthMiddlewareSessionAndUserErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(f *authFixture)
	}{
		{
			name: "session not found",
			mutate: func(f *authFixture) {
				f.store.sessionErr = authstore.ErrNotFound
			},
		},
		{
			name: "session belongs to another user",
			mutate: func(f *authFixture) {
				f.store.session.UserID = uuid.New()
			},
		},
		{
			name: "session revoked",
			mutate: func(f *authFixture) {
				revokedAt := time.Now().Add(-time.Minute)
				f.store.session.RevokedAt = &revokedAt
			},
		},
		{
			name: "session expired",
			mutate: func(f *authFixture) {
				f.store.session.ExpiresAt = time.Now().Add(-time.Minute)
			},
		},
		{
			name: "user not found",
			mutate: func(f *authFixture) {
				f.store.userErr = authstore.ErrNotFound
			},
		},
		{
			name: "user inactive",
			mutate: func(f *authFixture) {
				f.store.user.IsActive = false
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAuthFixture(t)
			token := f.token(t)
			tc.mutate(f)
			rec, capture := f.serve(t, "Bearer "+token)
			assertUnauthorized(t, rec, capture)
		})
	}
}

func TestAuthMiddlewareInternalStoreErrors(t *testing.T) {
	t.Run("session lookup error", func(t *testing.T) {
		f := newAuthFixture(t)
		token := f.token(t)
		f.store.sessionErr = errors.New("raw session database detail")
		rec, capture := f.serve(t, "Bearer "+token)
		assertErrorEnvelope(t, rec, http.StatusInternalServerError, xerror.CodeInternal)
		if capture.called {
			t.Fatal("next handler must not be called on internal error")
		}
		if strings.Contains(rec.Body.String(), "raw session database detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})

	t.Run("user lookup error", func(t *testing.T) {
		f := newAuthFixture(t)
		token := f.token(t)
		f.store.userErr = errors.New("raw user database detail")
		rec, capture := f.serve(t, "Bearer "+token)
		assertErrorEnvelope(t, rec, http.StatusInternalServerError, xerror.CodeInternal)
		if capture.called {
			t.Fatal("next handler must not be called on internal error")
		}
		if strings.Contains(rec.Body.String(), "raw user database detail") {
			t.Fatalf("response leaked internal error: %s", rec.Body.String())
		}
	})
}

func TestContextHelpersWithoutAuth(t *testing.T) {
	if _, ok := UserFromContext(context.Background()); ok {
		t.Fatal("expected no user in empty context")
	}
	if _, ok := SessionIDFromContext(context.Background()); ok {
		t.Fatal("expected no session id in empty context")
	}
	if _, ok := UserFromContext(nil); ok {
		t.Fatal("expected no user in nil context")
	}
	if _, ok := SessionIDFromContext(nil); ok {
		t.Fatal("expected no session id in nil context")
	}
}
