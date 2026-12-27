package accountcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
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

var fixedAccountTime = time.Date(2026, 3, 5, 10, 30, 0, 0, time.UTC)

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

type fakeLedger struct {
	createResp   *ledgerv1.CreateAccountResponse
	createErr    error
	createCalls  []*ledgerv1.CreateAccountRequest
	createActors []string

	getResp  *ledgerv1.GetAccountResponse
	getErr   error
	getCalls []*ledgerv1.GetAccountRequest

	listResp  *ledgerv1.ListAccountsResponse
	listErr   error
	listCalls []*ledgerv1.ListAccountsRequest

	deactivateResp   *ledgerv1.DeactivateAccountResponse
	deactivateErr    error
	deactivateCalls  []*ledgerv1.DeactivateAccountRequest
	deactivateActors []string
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

func (f *fakeLedger) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	f.createCalls = append(f.createCalls, req)
	f.createActors = append(f.createActors, outgoingActor(ctx))
	if f.createErr != nil {
		return nil, f.createErr
	}
	if f.createResp != nil {
		return f.createResp, nil
	}
	return &ledgerv1.CreateAccountResponse{Account: sampleAccount(uuid.NewString(), req.GetCode(), req.GetName(), req.GetType(), true)}, nil
}

func (f *fakeLedger) GetAccount(_ context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	f.getCalls = append(f.getCalls, req)
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.getResp != nil {
		return f.getResp, nil
	}
	return &ledgerv1.GetAccountResponse{}, nil
}

func (f *fakeLedger) ListAccounts(_ context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	f.listCalls = append(f.listCalls, req)
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResp != nil {
		return f.listResp, nil
	}
	return &ledgerv1.ListAccountsResponse{}, nil
}

func (f *fakeLedger) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	f.deactivateCalls = append(f.deactivateCalls, req)
	f.deactivateActors = append(f.deactivateActors, outgoingActor(ctx))
	if f.deactivateErr != nil {
		return nil, f.deactivateErr
	}
	if f.deactivateResp != nil {
		return f.deactivateResp, nil
	}
	acc := sampleAccount(req.GetId(), "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, false)
	return &ledgerv1.DeactivateAccountResponse{Account: acc}, nil
}

func sampleAccount(id, code, name string, typ ledgerv1.AccountType, active bool) *ledgerv1.Account {
	return &ledgerv1.Account{
		Id:        id,
		Code:      code,
		Name:      name,
		Type:      typ,
		IsActive:  active,
		CreatedAt: timestamppb.New(fixedAccountTime),
		UpdatedAt: timestamppb.New(fixedAccountTime.Add(2 * time.Hour)),
	}
}

func ledgerDomainError(code codes.Code, reason, raw string) error {
	st := status.New(code, raw)
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "ledger", Reason: reason})
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}

type accountFixture struct {
	handler         http.Handler
	ledger          *fakeLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newAccountFixture(t *testing.T) *accountFixture {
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

	ledger := &fakeLedger{}
	h := New(ledger)
	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	authMiddleware := middlewares.AuthMiddleware(store, signer.PublicKey())
	mutators := []func(http.Handler) http.Handler{
		authMiddleware,
		middlewares.RequireRole(authstore.RoleAdmin, authstore.RoleAccountant),
	}
	router.With(authMiddleware).Get("/v1/accounts", h.List)
	router.With(authMiddleware).Get("/v1/accounts/{id}", h.Get)
	router.With(mutators...).Post("/v1/accounts", h.Create)
	router.With(mutators...).Post("/v1/accounts/{id}/deactivate", h.Deactivate)

	return &accountFixture{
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

func doAccountRequest(t *testing.T, handler http.Handler, method, reqPath, body, token, reqID string) *httptest.ResponseRecorder {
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

type accountJSON struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type accountEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func decodeAccountError(t *testing.T, rec *httptest.ResponseRecorder) accountEnvelope {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env accountEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (body=%s)", err, rec.Body.String())
	}
	if env.Success {
		t.Fatalf("expected success=false, body=%s", rec.Body.String())
	}
	return env
}

func assertErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) accountEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	env := decodeAccountError(t, rec)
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

func assertAccountBody(t *testing.T, rec *httptest.ResponseRecorder, want *ledgerv1.Account, wantType string) {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw account: %v (body=%s)", err, rec.Body.String())
	}
	if len(raw) != 7 {
		t.Fatalf("account JSON has %d fields, want 7: %s", len(raw), rec.Body.String())
	}
	for _, key := range []string{"id", "code", "name", "type", "is_active", "created_at", "updated_at"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("account JSON missing %q: %s", key, rec.Body.String())
		}
	}

	var got accountJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode account: %v", err)
	}
	if got.ID != want.GetId() || got.Code != want.GetCode() || got.Name != want.GetName() ||
		got.Type != wantType || got.IsActive != want.GetIsActive() {
		t.Fatalf("unexpected account response: %+v", got)
	}
	createdAt, err := time.Parse(time.RFC3339, got.CreatedAt)
	if err != nil {
		t.Fatalf("created_at %q is not RFC3339: %v", got.CreatedAt, err)
	}
	if !createdAt.Equal(want.GetCreatedAt().AsTime()) {
		t.Fatalf("created_at = %s, want %s", createdAt, want.GetCreatedAt().AsTime())
	}
	updatedAt, err := time.Parse(time.RFC3339, got.UpdatedAt)
	if err != nil {
		t.Fatalf("updated_at %q is not RFC3339: %v", got.UpdatedAt, err)
	}
	if !updatedAt.Equal(want.GetUpdatedAt().AsTime()) {
		t.Fatalf("updated_at = %s, want %s", updatedAt, want.GetUpdatedAt().AsTime())
	}
}

func TestCreateAccountSuccessTrimsAndMapsTypes(t *testing.T) {
	cases := []struct {
		input    string
		wantType string
		wantEnum ledgerv1.AccountType
	}{
		{"asset", "asset", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET},
		{"liability", "liability", ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY},
		{"equity", "equity", ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY},
		{"income", "income", ledgerv1.AccountType_ACCOUNT_TYPE_INCOME},
		{"expense", "expense", ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE},
	}

	for _, tc := range cases {
		t.Run(tc.wantType, func(t *testing.T) {
			f := newAccountFixture(t)
			accID := uuid.NewString()
			acc := sampleAccount(accID, "1000", "Cash", tc.wantEnum, true)
			f.ledger.createResp = &ledgerv1.CreateAccountResponse{Account: acc}

			payload := fmt.Sprintf(`{"code":" 1000 ","name":" Cash ","type":" %s "}`, tc.input)
			rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", payload, f.adminToken, "create-req")

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
			}
			assertAccountBody(t, rec, acc, tc.wantType)

			if len(f.ledger.createCalls) != 1 {
				t.Fatalf("create calls = %d, want 1", len(f.ledger.createCalls))
			}
			req := f.ledger.createCalls[0]
			if req.GetCode() != "1000" || req.GetName() != "Cash" || req.GetType() != tc.wantEnum {
				t.Fatalf("unexpected create request: %+v", req)
			}
			if len(f.ledger.createActors) != 1 || f.ledger.createActors[0] != f.admin.ID.String() {
				t.Fatalf("create actors = %v, want [%s]", f.ledger.createActors, f.admin.ID)
			}
		})
	}
}

func TestCreateAccountMaxLengthsAfterTrim(t *testing.T) {
	f := newAccountFixture(t)
	code := strings.Repeat("c", 32)
	name := strings.Repeat("n", 128)
	acc := sampleAccount(uuid.NewString(), code, name, ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, true)
	f.ledger.createResp = &ledgerv1.CreateAccountResponse{Account: acc}

	payload := fmt.Sprintf(`{"code":"  %s  ","name":"  %s  ","type":" asset "}`, code, name)
	rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", payload, f.adminToken, "max-len")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if got := f.ledger.createCalls[0].GetCode(); got != code {
		t.Fatalf("code len = %d, want %d", len(got), len(code))
	}
	if got := f.ledger.createCalls[0].GetName(); got != name {
		t.Fatalf("name len = %d, want %d", len(got), len(name))
	}
}

func TestCreateAccountValidation(t *testing.T) {
	longCode := strings.Repeat("a", 33)
	longName := strings.Repeat("b", 129)
	cases := []struct {
		name       string
		payload    string
		wantFields []string
	}{
		{"missing all", `{}`, []string{"code", "name", "type"}},
		{"whitespace only", `{"code":"   ","name":"   ","type":"   "}`, []string{"code", "name", "type"}},
		{"code too long", fmt.Sprintf(`{"code":"%s","name":"Cash","type":"asset"}`, longCode), []string{"code"}},
		{"name too long", fmt.Sprintf(`{"code":"1000","name":"%s","type":"asset"}`, longName), []string{"name"}},
		{"uppercase type", `{"code":"1000","name":"Cash","type":"ASSET"}`, []string{"type"}},
		{"unknown type", `{"code":"1000","name":"Cash","type":"debit"}`, []string{"type"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountFixture(t)
			reqID := "validation-" + strings.ReplaceAll(tc.name, " ", "-")
			rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", tc.payload, f.adminToken, reqID)

			env := assertErrorResponse(t, rec, http.StatusBadRequest, xerror.CodeValidation, reqID)
			for _, field := range tc.wantFields {
				if env.Fields[field] == "" {
					t.Fatalf("expected field error for %q, got %v", field, env.Fields)
				}
			}
			if len(f.ledger.createCalls) != 0 || len(f.ledger.createActors) != 0 {
				t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.createCalls), f.ledger.createActors)
			}
		})
	}

	t.Run("malformed JSON", func(t *testing.T) {
		f := newAccountFixture(t)
		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", `{"code":`, f.adminToken, "bad-json")
		env := assertErrorResponse(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "bad-json")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.createCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.createCalls))
		}
	})
}

func TestCreateAccountLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "duplicate code maps to 409",
			err:        ledgerDomainError(codes.AlreadyExists, "ACCOUNT_CODE_EXISTS", "raw-duplicate-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodeAccountCodeExists,
			rawSecret:  "raw-duplicate-secret",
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
			f := newAccountFixture(t)
			f.ledger.createErr = tc.err
			payload := `{"code":"1000","name":"Cash","type":"asset"}`
			rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", payload, f.adminToken, "create-err")

			assertErrorResponse(t, rec, tc.wantStatus, tc.wantCode, "create-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func TestListAccountsSuccessAndPagination(t *testing.T) {
	t.Run("default pagination and response shape", func(t *testing.T) {
		f := newAccountFixture(t)
		asset := sampleAccount(uuid.NewString(), "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, true)
		expense := sampleAccount(uuid.NewString(), "5000", "Rent", ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE, false)
		f.ledger.listResp = &ledgerv1.ListAccountsResponse{Accounts: []*ledgerv1.Account{asset, expense}}

		rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts", "", f.viewerToken, "list-default")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.listCalls) != 1 {
			t.Fatalf("list calls = %d, want 1", len(f.ledger.listCalls))
		}
		req := f.ledger.listCalls[0]
		if req.GetLimit() != 50 || req.GetOffset() != 0 || req.GetIncludeInactive() {
			t.Fatalf("unexpected default list request: %+v", req)
		}

		var raw map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
			t.Fatalf("decode list raw: %v", err)
		}
		if len(raw) != 1 {
			t.Fatalf("list response keys = %d, want only items: %s", len(raw), rec.Body.String())
		}
		if _, ok := raw["items"]; !ok {
			t.Fatalf("list response missing items: %s", rec.Body.String())
		}
		var list struct {
			Items []accountJSON `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("decode list: %v", err)
		}
		if len(list.Items) != 2 {
			t.Fatalf("items len = %d, want 2", len(list.Items))
		}
		if list.Items[0].ID != asset.GetId() || list.Items[0].Type != "asset" || !list.Items[0].IsActive ||
			list.Items[1].ID != expense.GetId() || list.Items[1].Type != "expense" || list.Items[1].IsActive {
			t.Fatalf("unexpected items: %+v", list.Items)
		}
		for _, item := range list.Items {
			if _, err := time.Parse(time.RFC3339, item.CreatedAt); err != nil {
				t.Fatalf("created_at %q is not RFC3339: %v", item.CreatedAt, err)
			}
			if _, err := time.Parse(time.RFC3339, item.UpdatedAt); err != nil {
				t.Fatalf("updated_at %q is not RFC3339: %v", item.UpdatedAt, err)
			}
		}
	})

	t.Run("empty list returns empty array", func(t *testing.T) {
		f := newAccountFixture(t)
		rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts", "", f.viewerToken, "list-empty")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
			t.Fatalf("body = %s, want {\"items\":[]}", rec.Body.String())
		}
	})

	queryCases := []struct {
		name        string
		query       string
		wantLimit   int32
		wantOffset  int32
		wantInclude bool
	}{
		{"explicit values", "?limit=10&offset=5&include_inactive=true", 10, 5, true},
		{"include inactive one", "?include_inactive=1", 50, 0, true},
		{"include inactive false", "?include_inactive=false", 50, 0, false},
		{"limit above max clamps", "?limit=500", 100, 0, false},
		{"limit at max", "?limit=100", 100, 0, false},
		{"non-positive limit defaults", "?limit=0", 50, 0, false},
		{"negative limit defaults", "?limit=-5", 50, 0, false},
		{"negative offset clamps", "?offset=-7", 50, 0, false},
	}
	for _, tc := range queryCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newAccountFixture(t)
			rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts"+tc.query, "", f.viewerToken, "list-query")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if len(f.ledger.listCalls) != 1 {
				t.Fatalf("list calls = %d, want 1", len(f.ledger.listCalls))
			}
			req := f.ledger.listCalls[0]
			if req.GetLimit() != tc.wantLimit || req.GetOffset() != tc.wantOffset || req.GetIncludeInactive() != tc.wantInclude {
				t.Fatalf("request = (limit=%d, offset=%d, include=%v), want (%d, %d, %v)",
					req.GetLimit(), req.GetOffset(), req.GetIncludeInactive(), tc.wantLimit, tc.wantOffset, tc.wantInclude)
			}
		})
	}

	invalidQueries := []string{"?limit=abc", "?offset=abc", "?include_inactive=maybe", "?limit=1.5"}
	for _, query := range invalidQueries {
		t.Run("invalid query "+query, func(t *testing.T) {
			f := newAccountFixture(t)
			rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts"+query, "", f.viewerToken, "list-invalid")
			env := assertErrorResponse(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "list-invalid")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.listCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.listCalls))
			}
		})
	}
}

func TestListAccountsLedgerError(t *testing.T) {
	f := newAccountFixture(t)
	f.ledger.listErr = status.Error(codes.Unavailable, "raw-list-unavailable")
	rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts", "", f.viewerToken, "list-err")
	assertErrorResponse(t, rec, http.StatusServiceUnavailable, xerror.CodeServiceUnavailable, "list-err")
	if strings.Contains(rec.Body.String(), "raw-list-unavailable") {
		t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
	}
}

func TestGetAccountSuccessAndErrors(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f := newAccountFixture(t)
		accID := uuid.NewString()
		acc := sampleAccount(accID, "2000", "Bank", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, true)
		f.ledger.getResp = &ledgerv1.GetAccountResponse{Account: acc}

		rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+accID, "", f.viewerToken, "get-success")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		assertAccountBody(t, rec, acc, "asset")
		if len(f.ledger.getCalls) != 1 || f.ledger.getCalls[0].GetId() != accID {
			t.Fatalf("unexpected get calls: %+v", f.ledger.getCalls)
		}
	})

	invalidIDs := []string{"not-a-uuid", "123", "00000000-0000-0000-0000-000000000000", "550e8400-e29b-41d4-a716-44665544000"}
	for _, id := range invalidIDs {
		t.Run("invalid id "+id, func(t *testing.T) {
			f := newAccountFixture(t)
			rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+id, "", f.viewerToken, "get-invalid")
			env := assertErrorResponse(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "get-invalid")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.getCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.getCalls))
			}
		})
	}

	t.Run("ledger not found maps to 404", func(t *testing.T) {
		f := newAccountFixture(t)
		f.ledger.getErr = ledgerDomainError(codes.NotFound, "ACCOUNT_NOT_FOUND", "raw-missing-secret")
		rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+uuid.NewString(), "", f.viewerToken, "get-missing")
		assertErrorResponse(t, rec, http.StatusNotFound, xerror.CodeAccountNotFound, "get-missing")
		if strings.Contains(rec.Body.String(), "raw-missing-secret") {
			t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
		}
	})

	t.Run("ledger unavailable maps to 503", func(t *testing.T) {
		f := newAccountFixture(t)
		f.ledger.getErr = status.Error(codes.DeadlineExceeded, "raw-timeout-secret")
		rec := doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+uuid.NewString(), "", f.viewerToken, "get-timeout")
		assertErrorResponse(t, rec, http.StatusServiceUnavailable, xerror.CodeServiceUnavailable, "get-timeout")
		if strings.Contains(rec.Body.String(), "raw-timeout-secret") {
			t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
		}
	})
}

func TestDeactivateAccountSuccessAndErrors(t *testing.T) {
	t.Run("success sends actor metadata", func(t *testing.T) {
		f := newAccountFixture(t)
		accID := uuid.NewString()
		acc := sampleAccount(accID, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, false)
		f.ledger.deactivateResp = &ledgerv1.DeactivateAccountResponse{Account: acc}

		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/"+accID+"/deactivate", "", f.accountantToken, "deactivate-ok")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		assertAccountBody(t, rec, acc, "asset")
		if len(f.ledger.deactivateCalls) != 1 || f.ledger.deactivateCalls[0].GetId() != accID {
			t.Fatalf("unexpected deactivate calls: %+v", f.ledger.deactivateCalls)
		}
		if len(f.ledger.deactivateActors) != 1 || f.ledger.deactivateActors[0] != f.accountant.ID.String() {
			t.Fatalf("deactivate actors = %v, want [%s]", f.ledger.deactivateActors, f.accountant.ID)
		}
	})

	t.Run("invalid id returns 400 without ledger call", func(t *testing.T) {
		f := newAccountFixture(t)
		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/not-a-uuid/deactivate", "", f.accountantToken, "deactivate-bad-id")
		assertErrorResponse(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "deactivate-bad-id")
		if len(f.ledger.deactivateCalls) != 0 || len(f.ledger.deactivateActors) != 0 {
			t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.deactivateCalls), f.ledger.deactivateActors)
		}
	})

	t.Run("ledger not found maps to 404", func(t *testing.T) {
		f := newAccountFixture(t)
		f.ledger.deactivateErr = ledgerDomainError(codes.NotFound, "ACCOUNT_NOT_FOUND", "raw-deactivate-missing")
		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/"+uuid.NewString()+"/deactivate", "", f.accountantToken, "deactivate-missing")
		assertErrorResponse(t, rec, http.StatusNotFound, xerror.CodeAccountNotFound, "deactivate-missing")
		if strings.Contains(rec.Body.String(), "raw-deactivate-missing") {
			t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
		}
	})

	t.Run("already inactive error maps from ledger reason", func(t *testing.T) {
		f := newAccountFixture(t)
		f.ledger.deactivateErr = ledgerDomainError(codes.FailedPrecondition, "ACCOUNT_INACTIVE", "raw-inactive")
		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/"+uuid.NewString()+"/deactivate", "", f.accountantToken, "deactivate-inactive")
		assertErrorResponse(t, rec, http.StatusConflict, xerror.CodeAccountInactive, "deactivate-inactive")
	})

	t.Run("missing user context returns 401 without ledger call", func(t *testing.T) {
		f := newAccountFixture(t)
		h := New(f.ledger)
		id := uuid.NewString()
		req := httptest.NewRequest(http.MethodPost, "/v1/accounts/"+id+"/deactivate", nil)
		req = withURLParam(req, "id", id)
		req = req.WithContext(requestid.WithContext(req.Context(), "direct-deactivate"))
		rec := httptest.NewRecorder()
		h.Deactivate(rec, req)
		assertErrorResponse(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "direct-deactivate")
		if len(f.ledger.deactivateCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.deactivateCalls))
		}
	})
}

func TestAccountRBAC(t *testing.T) {
	t.Run("unauthenticated requests return 401", func(t *testing.T) {
		f := newAccountFixture(t)
		id := uuid.NewString()
		requests := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodGet, "/v1/accounts", ""},
			{http.MethodGet, "/v1/accounts/" + id, ""},
			{http.MethodPost, "/v1/accounts", `{"code":"1000","name":"Cash","type":"asset"}`},
			{http.MethodPost, "/v1/accounts/" + id + "/deactivate", ""},
		}
		for i, tc := range requests {
			reqID := fmt.Sprintf("unauth-%d", i)
			rec := doAccountRequest(t, f.handler, tc.method, tc.path, tc.body, "", reqID)
			assertErrorResponse(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, reqID)
		}
		if len(f.ledger.createCalls) != 0 || len(f.ledger.deactivateCalls) != 0 || len(f.ledger.listCalls) != 0 || len(f.ledger.getCalls) != 0 {
			t.Fatal("ledger unexpectedly called for unauthenticated requests")
		}
	})

	t.Run("viewer forbidden for mutations but allowed reads", func(t *testing.T) {
		f := newAccountFixture(t)
		accID := uuid.NewString()
		f.ledger.getResp = &ledgerv1.GetAccountResponse{Account: sampleAccount(accID, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, true)}

		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", `{"code":"1000","name":"Cash","type":"asset"}`, f.viewerToken, "viewer-create")
		assertErrorResponse(t, rec, http.StatusForbidden, xerror.CodeForbidden, "viewer-create")

		rec = doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/"+accID+"/deactivate", "", f.viewerToken, "viewer-deactivate")
		assertErrorResponse(t, rec, http.StatusForbidden, xerror.CodeForbidden, "viewer-deactivate")

		if len(f.ledger.createCalls) != 0 || len(f.ledger.deactivateCalls) != 0 || len(f.ledger.deactivateActors) != 0 {
			t.Fatal("ledger mutations unexpectedly called for viewer")
		}

		rec = doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts", "", f.viewerToken, "viewer-list")
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer list status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		rec = doAccountRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+accID, "", f.viewerToken, "viewer-get")
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer get status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("accountant allowed for mutations", func(t *testing.T) {
		f := newAccountFixture(t)
		accID := uuid.NewString()
		f.ledger.createResp = &ledgerv1.CreateAccountResponse{Account: sampleAccount(accID, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, true)}
		rec := doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts", `{"code":"1000","name":"Cash","type":"asset"}`, f.accountantToken, "accountant-create")
		if rec.Code != http.StatusCreated {
			t.Fatalf("accountant create status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.createActors) != 1 || f.ledger.createActors[0] != f.accountant.ID.String() {
			t.Fatalf("accountant create actors = %v, want [%s]", f.ledger.createActors, f.accountant.ID)
		}

		f.ledger.deactivateResp = &ledgerv1.DeactivateAccountResponse{Account: sampleAccount(accID, "1000", "Cash", ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, false)}
		rec = doAccountRequest(t, f.handler, http.MethodPost, "/v1/accounts/"+accID+"/deactivate", "", f.accountantToken, "accountant-deactivate")
		if rec.Code != http.StatusOK {
			t.Fatalf("accountant deactivate status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.deactivateActors) != 1 || f.ledger.deactivateActors[0] != f.accountant.ID.String() {
			t.Fatalf("accountant deactivate actors = %v, want [%s]", f.ledger.deactivateActors, f.accountant.ID)
		}
	})
}

func withURLParam(r *http.Request, key, value string) *http.Request {
	chiCtx := chi.NewRouteContext()
	chiCtx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, chiCtx))
}
