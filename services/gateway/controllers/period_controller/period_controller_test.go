package periodcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

var fixedPeriodTime = time.Date(2026, 3, 15, 9, 45, 0, 0, time.UTC)

type fakeAuthStore struct {
	authstore.Store
	users    map[uuid.UUID]authstore.User
	sessions map[uuid.UUID]authstore.Session
}

func (s *fakeAuthStore) GetSessionByID(_ context.Context, id uuid.UUID) (authstore.Session, error) {
	session, ok := s.sessions[id]
	if !ok {
		return authstore.Session{}, authstore.ErrNotFound
	}
	return session, nil
}

func (s *fakeAuthStore) GetUserByID(_ context.Context, id uuid.UUID) (authstore.User, error) {
	user, ok := s.users[id]
	if !ok {
		return authstore.User{}, authstore.ErrNotFound
	}
	return user, nil
}

type fakePeriodLedger struct {
	lockResp   *ledgerv1.LockPeriodResponse
	lockErr    error
	lockCalls  []*ledgerv1.LockPeriodRequest
	lockActors []string

	listResp  *ledgerv1.ListPeriodLocksResponse
	listErr   error
	listCalls []*ledgerv1.ListPeriodLocksRequest
}

func outgoingActor(ctx context.Context) string {
	md, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		return ""
	}
	values := md.Get(ledgerclient.ActorMetadataKey)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (f *fakePeriodLedger) LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error) {
	f.lockCalls = append(f.lockCalls, req)
	f.lockActors = append(f.lockActors, outgoingActor(ctx))
	if f.lockErr != nil {
		return nil, f.lockErr
	}
	if f.lockResp != nil {
		return f.lockResp, nil
	}
	return &ledgerv1.LockPeriodResponse{Lock: samplePeriodLock(req.GetPeriod())}, nil
}

func (f *fakePeriodLedger) ListPeriodLocks(_ context.Context, req *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error) {
	f.listCalls = append(f.listCalls, req)
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResp != nil {
		return f.listResp, nil
	}
	return &ledgerv1.ListPeriodLocksResponse{}, nil
}

func samplePeriodLock(period string) *ledgerv1.PeriodLock {
	return &ledgerv1.PeriodLock{
		Period:   period,
		LockedAt: timestamppb.New(fixedPeriodTime),
	}
}

type periodFixture struct {
	handler         http.Handler
	ledger          *fakePeriodLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newPeriodFixture(t *testing.T) *periodFixture {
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
	admin := authstore.User{
		ID:           uuid.New(),
		Username:     "admin",
		PasswordHash: "hash-admin",
		DisplayName:  "Administrator",
		Role:         authstore.RoleAdmin,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	accountant := authstore.User{
		ID:           uuid.New(),
		Username:     "accountant",
		PasswordHash: "hash-accountant",
		DisplayName:  "Accountant",
		Role:         authstore.RoleAccountant,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	viewer := authstore.User{
		ID:           uuid.New(),
		Username:     "viewer",
		PasswordHash: "hash-viewer",
		DisplayName:  "Viewer",
		Role:         authstore.RoleViewer,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	store := &fakeAuthStore{
		users:    map[uuid.UUID]authstore.User{admin.ID: admin, accountant.ID: accountant, viewer.ID: viewer},
		sessions: make(map[uuid.UUID]authstore.Session),
	}
	tokens := make(map[uuid.UUID]string, 3)
	for _, user := range []authstore.User{admin, accountant, viewer} {
		session := authstore.Session{
			ID:               uuid.New(),
			UserID:           user.ID,
			RefreshTokenHash: "refresh-" + user.Username,
			ExpiresAt:        now.Add(time.Hour),
			CreatedAt:        now,
		}
		store.sessions[session.ID] = session
		token, err := signer.IssueAccessToken(user, session.ID)
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		tokens[user.ID] = token
	}

	ledger := &fakePeriodLedger{}
	h := New(ledger)
	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	authMiddleware := middlewares.AuthMiddleware(store, signer.PublicKey())
	adminOnly := []func(http.Handler) http.Handler{
		authMiddleware,
		middlewares.RequireRole(authstore.RoleAdmin),
	}
	router.With(adminOnly...).Post("/v1/period-locks", h.Lock)
	router.With(authMiddleware).Get("/v1/period-locks", h.List)

	return &periodFixture{
		handler:         router,
		ledger:          ledger,
		admin:           admin,
		accountant:      accountant,
		viewer:          viewer,
		adminToken:      tokens[admin.ID],
		accountantToken: tokens[accountant.ID],
		viewerToken:     tokens[viewer.ID],
	}
}

func doPeriodRequest(t *testing.T, handler http.Handler, method, reqPath, body, token, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, reqPath, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if reqID != "" {
		req.Header.Set(requestid.Header, reqID)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type periodEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func assertPeriodError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) periodEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env periodEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (body=%s)", err, rec.Body.String())
	}
	if env.Success {
		t.Fatalf("expected success=false, body=%s", rec.Body.String())
	}
	if env.Code != wantStatus {
		t.Fatalf("body code = %d, want %d", env.Code, wantStatus)
	}
	if env.Message != xerror.Message(wantCode) {
		t.Fatalf("body message = %q, want %q", env.Message, xerror.Message(wantCode))
	}
	if env.RequestID != reqID {
		t.Fatalf("body request_id = %q, want %q", env.RequestID, reqID)
	}
	return env
}

type periodLockJSON struct {
	Period   string `json:"period"`
	LockedAt string `json:"locked_at"`
}

func parsePeriodLockJSON(t *testing.T, data []byte, want *ledgerv1.PeriodLock) periodLockJSON {
	t.Helper()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode raw period lock: %v (body=%s)", err, data)
	}
	if len(raw) != 2 {
		t.Fatalf("period lock JSON has %d fields, want 2: %s", len(raw), data)
	}
	for _, key := range []string{"period", "locked_at"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("period lock JSON missing %q: %s", key, data)
		}
	}

	var got periodLockJSON
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode period lock: %v", err)
	}
	if got.Period != want.GetPeriod() {
		t.Fatalf("period = %q, want %q", got.Period, want.GetPeriod())
	}
	lockedAt, err := time.Parse(time.RFC3339, got.LockedAt)
	if err != nil {
		t.Fatalf("locked_at %q is not RFC3339: %v", got.LockedAt, err)
	}
	if !lockedAt.Equal(want.GetLockedAt().AsTime()) {
		t.Fatalf("locked_at = %s, want %s", lockedAt, want.GetLockedAt().AsTime())
	}
	return got
}

func TestLockPeriodSuccessTrimsAndSendsActor(t *testing.T) {
	f := newPeriodFixture(t)
	lock := samplePeriodLock("2026-03")
	f.ledger.lockResp = &ledgerv1.LockPeriodResponse{Lock: lock}

	rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":"  2026-03  "}`, f.adminToken, "period-lock-ok")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	parsePeriodLockJSON(t, rec.Body.Bytes(), lock)

	if len(f.ledger.lockCalls) != 1 {
		t.Fatalf("lock calls = %d, want 1", len(f.ledger.lockCalls))
	}
	if f.ledger.lockCalls[0].GetPeriod() != "2026-03" {
		t.Fatalf("lock request period = %q, want 2026-03", f.ledger.lockCalls[0].GetPeriod())
	}
	if len(f.ledger.lockActors) != 1 || f.ledger.lockActors[0] != f.admin.ID.String() {
		t.Fatalf("lock actors = %v, want [%s]", f.ledger.lockActors, f.admin.ID)
	}
}

func TestLockPeriodValidation(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"missing period", `{}`},
		{"empty period", `{"period":""}`},
		{"whitespace period", `{"period":"   "}`},
		{"unpadded month", `{"period":"2026-3"}`},
		{"month out of range", `{"period":"2026-13"}`},
		{"month zero", `{"period":"2026-00"}`},
		{"full date instead of month", `{"period":"2026-03-01"}`},
		{"compact format", `{"period":"202603"}`},
		{"reversed format", `{"period":"03-2026"}`},
		{"slash format", `{"period":"2026/03"}`},
		{"non numeric", `{"period":"abcd-ef"}`},
		{"datetime format", `{"period":"2026-03-01T00:00:00Z"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPeriodFixture(t)
			reqID := "period-validation-" + strings.ReplaceAll(tc.name, " ", "-")
			rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", tc.payload, f.adminToken, reqID)

			env := assertPeriodError(t, rec, http.StatusBadRequest, xerror.CodeValidation, reqID)
			if env.Fields["period"] == "" {
				t.Fatalf("expected field error for period, got %v", env.Fields)
			}
			if len(f.ledger.lockCalls) != 0 || len(f.ledger.lockActors) != 0 {
				t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.lockCalls), f.ledger.lockActors)
			}
		})
	}

	t.Run("malformed JSON", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":`, f.adminToken, "period-bad-json")
		env := assertPeriodError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "period-bad-json")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.lockCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.lockCalls))
		}
	})
}

func TestLockPeriodRBAC(t *testing.T) {
	t.Run("unauthenticated returns 401", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, "", "period-noauth")
		assertPeriodError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "period-noauth")
		if len(f.ledger.lockCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.lockCalls))
		}
	})

	t.Run("accountant cannot lock period", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, f.accountantToken, "period-accountant")
		assertPeriodError(t, rec, http.StatusForbidden, xerror.CodeForbidden, "period-accountant")
		if len(f.ledger.lockCalls) != 0 || len(f.ledger.lockActors) != 0 {
			t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.lockCalls), f.ledger.lockActors)
		}
	})

	t.Run("viewer cannot lock period", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, f.viewerToken, "period-viewer")
		assertPeriodError(t, rec, http.StatusForbidden, xerror.CodeForbidden, "period-viewer")
		if len(f.ledger.lockCalls) != 0 || len(f.ledger.lockActors) != 0 {
			t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.lockCalls), f.ledger.lockActors)
		}
	})
}

func TestLockPeriodLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "invalid argument maps to 400",
			err:        status.Error(codes.InvalidArgument, "raw-invalid-secret"),
			wantStatus: http.StatusBadRequest,
			wantCode:   xerror.CodeBadRequest,
			rawSecret:  "raw-invalid-secret",
		},
		{
			name:       "unavailable maps to 503",
			err:        status.Error(codes.Unavailable, "raw-unavailable-secret"),
			wantStatus: http.StatusServiceUnavailable,
			wantCode:   xerror.CodeServiceUnavailable,
			rawSecret:  "raw-unavailable-secret",
		},
		{
			name:       "unknown maps to internal",
			err:        status.Error(codes.Internal, "raw-internal-secret"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   xerror.CodeInternal,
			rawSecret:  "raw-internal-secret",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newPeriodFixture(t)
			f.ledger.lockErr = tc.err
			rec := doPeriodRequest(t, f.handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, f.adminToken, "period-lock-err")
			assertPeriodError(t, rec, tc.wantStatus, tc.wantCode, "period-lock-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func TestListPeriodLocksSuccessAndEmpty(t *testing.T) {
	t.Run("returns locks for every role", func(t *testing.T) {
		f := newPeriodFixture(t)
		first := samplePeriodLock("2026-01")
		second := samplePeriodLock("2026-02")
		f.ledger.listResp = &ledgerv1.ListPeriodLocksResponse{Locks: []*ledgerv1.PeriodLock{first, second}}

		for _, tc := range []struct {
			name  string
			token string
		}{
			{"admin", f.adminToken},
			{"accountant", f.accountantToken},
			{"viewer", f.viewerToken},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := doPeriodRequest(t, f.handler, http.MethodGet, "/v1/period-locks", "", tc.token, "period-list-"+tc.name)
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
				}
				var raw map[string]json.RawMessage
				if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
					t.Fatalf("decode list raw: %v", err)
				}
				if len(raw) != 1 {
					t.Fatalf("list response keys = %d, want only items: %s", len(raw), rec.Body.String())
				}
				itemsRaw, ok := raw["items"]
				if !ok {
					t.Fatalf("list response missing items: %s", rec.Body.String())
				}
				var items []json.RawMessage
				if err := json.Unmarshal(itemsRaw, &items); err != nil {
					t.Fatalf("decode items: %v", err)
				}
				if len(items) != 2 {
					t.Fatalf("items len = %d, want 2", len(items))
				}
				parsePeriodLockJSON(t, items[0], first)
				parsePeriodLockJSON(t, items[1], second)
			})
		}

		if len(f.ledger.listCalls) != 3 {
			t.Fatalf("list calls = %d, want 3", len(f.ledger.listCalls))
		}
	})

	t.Run("empty list returns empty array", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodGet, "/v1/period-locks", "", f.viewerToken, "period-list-empty")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
			t.Fatalf("body = %s, want {\"items\":[]}", rec.Body.String())
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		f := newPeriodFixture(t)
		rec := doPeriodRequest(t, f.handler, http.MethodGet, "/v1/period-locks", "", "", "period-list-noauth")
		assertPeriodError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "period-list-noauth")
		if len(f.ledger.listCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.listCalls))
		}
	})

	t.Run("ledger error maps and does not leak", func(t *testing.T) {
		f := newPeriodFixture(t)
		f.ledger.listErr = status.Error(codes.Unavailable, "raw-list-unavailable")
		rec := doPeriodRequest(t, f.handler, http.MethodGet, "/v1/period-locks", "", f.viewerToken, "period-list-err")
		assertPeriodError(t, rec, http.StatusServiceUnavailable, xerror.CodeServiceUnavailable, "period-list-err")
		if strings.Contains(rec.Body.String(), "raw-list-unavailable") {
			t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
		}
	})
}
