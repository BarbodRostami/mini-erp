package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

type fakeAppLedger struct {
	ledgerclient.API
	accounts []*ledgerv1.Account
	actors   []string
}

var _ ledgerclient.API = (*fakeAppLedger)(nil)

func ledgerDetailError(code codes.Code, reason string) error {
	st := status.New(code, "raw-ledger-internal-detail")
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "ledger", Reason: reason})
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}

func (f *fakeAppLedger) actor(ctx context.Context) string {
	md, _ := metadata.FromOutgoingContext(ctx)
	values := md.Get(ledgerclient.ActorMetadataKey)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (f *fakeAppLedger) CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error) {
	f.actors = append(f.actors, f.actor(ctx))
	for _, acc := range f.accounts {
		if acc.GetCode() == req.GetCode() {
			return nil, ledgerDetailError(codes.AlreadyExists, "ACCOUNT_CODE_EXISTS")
		}
	}
	now := time.Date(2026, 3, 5, 10, 0, 0, 0, time.UTC)
	acc := &ledgerv1.Account{
		Id:        uuid.NewString(),
		Code:      req.GetCode(),
		Name:      req.GetName(),
		Type:      req.GetType(),
		IsActive:  true,
		CreatedAt: timestamppb.New(now),
		UpdatedAt: timestamppb.New(now),
	}
	f.accounts = append(f.accounts, acc)
	return &ledgerv1.CreateAccountResponse{Account: acc}, nil
}

func (f *fakeAppLedger) GetAccount(_ context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error) {
	for _, acc := range f.accounts {
		if acc.GetId() == req.GetId() {
			return &ledgerv1.GetAccountResponse{Account: acc}, nil
		}
	}
	return nil, ledgerDetailError(codes.NotFound, "ACCOUNT_NOT_FOUND")
}

func (f *fakeAppLedger) ListAccounts(_ context.Context, _ *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error) {
	return &ledgerv1.ListAccountsResponse{Accounts: f.accounts}, nil
}

func (f *fakeAppLedger) DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error) {
	f.actors = append(f.actors, f.actor(ctx))
	for _, acc := range f.accounts {
		if acc.GetId() == req.GetId() {
			acc.IsActive = false
			return &ledgerv1.DeactivateAccountResponse{Account: acc}, nil
		}
	}
	return nil, ledgerDetailError(codes.NotFound, "ACCOUNT_NOT_FOUND")
}

type accountsAppFixture struct {
	app         *App
	ledger      *fakeAppLedger
	admin       authstore.User
	accountant  authstore.User
	viewer      authstore.User
	adminToken  string
	viewerToken string
}

func newAccountsAppFixture(t *testing.T) *accountsAppFixture {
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
	admin := authstore.User{ID: uuid.New(), Username: "admin", PasswordHash: "hash", DisplayName: "Admin", Role: authstore.RoleAdmin, IsActive: true, CreatedAt: now, UpdatedAt: now}
	accountant := authstore.User{ID: uuid.New(), Username: "accountant", PasswordHash: "hash", DisplayName: "Accountant", Role: authstore.RoleAccountant, IsActive: true, CreatedAt: now, UpdatedAt: now}
	viewer := authstore.User{ID: uuid.New(), Username: "viewer", PasswordHash: "hash", DisplayName: "Viewer", Role: authstore.RoleViewer, IsActive: true, CreatedAt: now, UpdatedAt: now}
	store := newFakeAuthStore()
	store.users[admin.ID] = admin
	store.users[accountant.ID] = accountant
	store.users[viewer.ID] = viewer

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
		store.sessionsByHash[session.RefreshTokenHash] = session.ID
		token, err := signer.IssueAccessToken(user, session.ID)
		if err != nil {
			t.Fatalf("issue token: %v", err)
		}
		tokens[user.ID] = token
	}

	ledger := &fakeAppLedger{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(Config{}, store, signer, ledger, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return &accountsAppFixture{
		app:         a,
		ledger:      ledger,
		admin:       admin,
		accountant:  accountant,
		viewer:      viewer,
		adminToken:  tokens[admin.ID],
		viewerToken: tokens[viewer.ID],
	}
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) testEnvelope {
	t.Helper()
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode envelope: %v (body=%s)", err, rec.Body.String())
	}
	return body
}

func TestAccountsRoutesWiringAndRBAC(t *testing.T) {
	f := newAccountsAppFixture(t)
	handler := f.app.Handler()

	rec := doJSONRequest(t, handler, http.MethodGet, "/v1/accounts", "", "", "acc-list-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("list without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "acc-list-noauth" {
		t.Fatalf("unexpected unauthenticated envelope: %+v", body)
	}

	createBody := `{"code":" 1000 ","name":" Cash ","type":" asset "}`
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/accounts", createBody, f.viewerToken, "acc-create-viewer")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusForbidden || body.Message != xerror.Message(xerror.CodeForbidden) {
		t.Fatalf("unexpected forbidden envelope: %+v", body)
	}
	if len(f.ledger.accounts) != 0 {
		t.Fatalf("ledger unexpectedly called for forbidden create: %+v", f.ledger.accounts)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/accounts", createBody, f.adminToken, "acc-create-admin")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create as admin status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		ID        string `json:"id"`
		Code      string `json:"code"`
		Name      string `json:"name"`
		Type      string `json:"type"`
		IsActive  bool   `json:"is_active"`
		CreatedAt string `json:"created_at"`
		UpdatedAt string `json:"updated_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode created account: %v", err)
	}
	if created.ID == "" || created.Code != "1000" || created.Name != "Cash" || created.Type != "asset" || !created.IsActive {
		t.Fatalf("unexpected created account: %+v", created)
	}
	if _, err := time.Parse(time.RFC3339, created.CreatedAt); err != nil {
		t.Fatalf("created_at is not RFC3339: %q (%v)", created.CreatedAt, err)
	}
	if _, err := time.Parse(time.RFC3339, created.UpdatedAt); err != nil {
		t.Fatalf("updated_at is not RFC3339: %q (%v)", created.UpdatedAt, err)
	}
	if len(f.ledger.actors) != 1 || f.ledger.actors[0] != f.admin.ID.String() {
		t.Fatalf("create actor metadata = %v, want [%s]", f.ledger.actors, f.admin.ID)
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/"+created.ID, "", f.viewerToken, "acc-get-viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("get as viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts", "", f.viewerToken, "acc-list-viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("list as viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != created.ID {
		t.Fatalf("unexpected list items: %+v", list.Items)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/accounts/"+created.ID+"/deactivate", "", f.viewerToken, "acc-deactivate-viewer")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("deactivate as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/accounts/"+created.ID+"/deactivate", "", f.adminToken, "acc-deactivate-admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("deactivate as admin status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var deactivated struct {
		IsActive bool `json:"is_active"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &deactivated); err != nil {
		t.Fatalf("decode deactivated account: %v", err)
	}
	if deactivated.IsActive {
		t.Fatal("expected account to be deactivated")
	}
	if len(f.ledger.actors) != 2 || f.ledger.actors[1] != f.admin.ID.String() {
		t.Fatalf("deactivate actor metadata = %v, want second actor %s", f.ledger.actors, f.admin.ID)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/accounts", createBody, f.adminToken, "acc-create-dup")
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate create status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusConflict || body.Message != xerror.Message(xerror.CodeAccountCodeExists) ||
		body.RequestID != "acc-create-dup" {
		t.Fatalf("unexpected duplicate envelope: %+v", body)
	}
	if strings.Contains(rec.Body.String(), "raw-ledger") {
		t.Fatalf("duplicate response leaked raw gRPC message: %s", rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/"+uuid.NewString(), "", f.adminToken, "acc-get-missing")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing get status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Code != http.StatusNotFound || body.Message != xerror.Message(xerror.CodeAccountNotFound) ||
		body.RequestID != "acc-get-missing" {
		t.Fatalf("unexpected missing envelope: %+v", body)
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/not-a-uuid", "", f.viewerToken, "acc-get-bad-id")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get(requestid.Header); got != "acc-get-bad-id" {
		t.Fatalf("request id header = %q, want acc-get-bad-id", got)
	}
}
