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
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

type fakeAppReversalPeriodLedger struct {
	ledgerclient.API
	journal *ledgerv1.Journal
	lock    *ledgerv1.PeriodLock
	locks   []*ledgerv1.PeriodLock

	reverseErr    error
	reverseCalls  int
	reverseActors []string
	reverseKeys   []string
	reverseIDs    []string
	lockCalls     int
	lockActors    []string
	listLockCalls int
}

var _ ledgerclient.API = (*fakeAppReversalPeriodLedger)(nil)

func (f *fakeAppReversalPeriodLedger) actor(ctx context.Context) string {
	md, _ := metadata.FromOutgoingContext(ctx)
	values := md.Get(ledgerclient.ActorMetadataKey)
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func (f *fakeAppReversalPeriodLedger) ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error) {
	f.reverseCalls++
	f.reverseActors = append(f.reverseActors, f.actor(ctx))
	f.reverseKeys = append(f.reverseKeys, req.GetIdempotencyKey())
	f.reverseIDs = append(f.reverseIDs, req.GetJournalId())
	if f.reverseErr != nil {
		return nil, f.reverseErr
	}
	journal := f.journal
	if journal == nil {
		journal = &ledgerv1.Journal{Id: uuid.NewString(), Number: 8, PostingDate: "2026-03-15", Currency: "USD", CreatedAt: timestamppb.New(time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC))}
	}
	reversal := &ledgerv1.Journal{
		Id:               journal.GetId(),
		Number:           journal.GetNumber(),
		PostingDate:      journal.GetPostingDate(),
		Description:      journal.GetDescription(),
		Currency:         journal.GetCurrency(),
		TotalDebitMinor:  journal.GetTotalDebitMinor(),
		TotalCreditMinor: journal.GetTotalCreditMinor(),
		IdempotencyKey:   req.GetIdempotencyKey(),
		ReversalOfId:     req.GetJournalId(),
		CreatedAt:        journal.GetCreatedAt(),
		Lines:            journal.GetLines(),
	}
	return &ledgerv1.ReverseJournalResponse{
		Journal:          reversal,
		IdempotentReplay: req.GetIdempotencyKey() == "replay",
	}, nil
}

func (f *fakeAppReversalPeriodLedger) LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error) {
	f.lockCalls++
	f.lockActors = append(f.lockActors, f.actor(ctx))
	lock := f.lock
	if lock == nil {
		lock = &ledgerv1.PeriodLock{Period: req.GetPeriod(), LockedAt: timestamppb.New(time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC))}
	}
	return &ledgerv1.LockPeriodResponse{Lock: lock}, nil
}

func (f *fakeAppReversalPeriodLedger) ListPeriodLocks(_ context.Context, _ *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error) {
	f.listLockCalls++
	return &ledgerv1.ListPeriodLocksResponse{Locks: f.locks}, nil
}

type reversalsPeriodsAppFixture struct {
	app             *App
	ledger          *fakeAppReversalPeriodLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newReversalsPeriodsAppFixture(t *testing.T) *reversalsPeriodsAppFixture {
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

	ledger := &fakeAppReversalPeriodLedger{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(Config{}, store, signer, ledger, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return &reversalsPeriodsAppFixture{
		app:             a,
		ledger:          ledger,
		admin:           admin,
		accountant:      accountant,
		viewer:          viewer,
		adminToken:      tokens[admin.ID],
		accountantToken: tokens[accountant.ID],
		viewerToken:     tokens[viewer.ID],
	}
}

func doRequestWithHeaders(t *testing.T, handler http.Handler, method, reqPath, body, token string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, reqPath, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestReverseJournalRouteWiringAndRBAC(t *testing.T) {
	f := newReversalsPeriodsAppFixture(t)
	handler := f.app.Handler()
	journalID := uuid.NewString()
	payload := `{"posting_date":"2026-03-15","description":"Reversing entry"}`

	rec := doJSONRequest(t, handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, "", "reverse-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("reverse without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "reverse-noauth" {
		t.Fatalf("unexpected unauthenticated envelope: %+v", body)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.viewerToken, "reverse-viewer")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("reverse as viewer status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusForbidden || body.Message != xerror.Message(xerror.CodeForbidden) {
		t.Fatalf("unexpected forbidden envelope: %+v", body)
	}
	if f.ledger.reverseCalls != 0 {
		t.Fatalf("ledger unexpectedly called for viewer reverse: %d", f.ledger.reverseCalls)
	}

	rec = doRequestWithHeaders(t, handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.accountantToken, map[string]string{
		"Idempotency-Key": "  rev-key  ",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("reverse as accountant status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Journal struct {
			ID           string `json:"id"`
			ReversalOfID string `json:"reversal_of_id"`
		} `json:"journal"`
		IdempotentReplay bool `json:"idempotent_replay"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode reverse response: %v", err)
	}
	if created.Journal.ID == "" || created.Journal.ReversalOfID != journalID || created.IdempotentReplay {
		t.Fatalf("unexpected reverse response: %+v", created)
	}
	if f.ledger.reverseCalls != 1 || len(f.ledger.reverseActors) != 1 || f.ledger.reverseActors[0] != f.accountant.ID.String() {
		t.Fatalf("unexpected reverse calls/actors: calls=%d actors=%v", f.ledger.reverseCalls, f.ledger.reverseActors)
	}
	if len(f.ledger.reverseKeys) != 1 || f.ledger.reverseKeys[0] != "rev-key" {
		t.Fatalf("reverse idempotency keys = %v, want [rev-key]", f.ledger.reverseKeys)
	}
	if len(f.ledger.reverseIDs) != 1 || f.ledger.reverseIDs[0] != journalID {
		t.Fatalf("reverse journal ids = %v, want [%s]", f.ledger.reverseIDs, journalID)
	}

	rec = doRequestWithHeaders(t, handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.adminToken, map[string]string{
		"Idempotency-Key": "replay",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("replay reverse as admin status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode replay reverse response: %v", err)
	}
	if !created.IdempotentReplay {
		t.Fatalf("expected idempotent_replay=true, body=%s", rec.Body.String())
	}
	if len(f.ledger.reverseActors) != 2 || f.ledger.reverseActors[1] != f.admin.ID.String() {
		t.Fatalf("unexpected reverse actors: %v", f.ledger.reverseActors)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/journals/not-a-uuid/reverse", payload, f.adminToken, "reverse-invalid-id")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reverse invalid id status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	st := status.New(codes.FailedPrecondition, "raw-secret")
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "ledger", Reason: "JOURNAL_ALREADY_REVERSED"})
	if err != nil {
		t.Fatalf("with details: %v", err)
	}
	f.ledger.reverseErr = detailed.Err()
	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.adminToken, "reverse-conflict")
	if rec.Code != http.StatusConflict {
		t.Fatalf("reverse already reversed status = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Message != xerror.Message(xerror.CodeJournalAlreadyReversed) || strings.Contains(rec.Body.String(), "raw-secret") {
		t.Fatalf("unexpected conflict envelope: %+v", body)
	}
}

func TestPeriodLocksRouteWiringAndRBAC(t *testing.T) {
	f := newReversalsPeriodsAppFixture(t)
	handler := f.app.Handler()
	lockTime := time.Date(2026, 3, 15, 9, 0, 0, 0, time.UTC)
	f.ledger.lock = &ledgerv1.PeriodLock{Period: "2026-03", LockedAt: timestamppb.New(lockTime)}
	f.ledger.locks = []*ledgerv1.PeriodLock{f.ledger.lock}

	rec := doJSONRequest(t, handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, "", "period-post-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("lock without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-03"}`, f.accountantToken, "period-post-accountant")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("lock as accountant status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusForbidden || body.Message != xerror.Message(xerror.CodeForbidden) {
		t.Fatalf("unexpected forbidden envelope: %+v", body)
	}
	if f.ledger.lockCalls != 0 {
		t.Fatalf("ledger unexpectedly called for accountant lock: %d", f.ledger.lockCalls)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/period-locks", `{"period":"  2026-03  "}`, f.adminToken, "period-post-admin")
	if rec.Code != http.StatusOK {
		t.Fatalf("lock as admin status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var lock struct {
		Period   string `json:"period"`
		LockedAt string `json:"locked_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &lock); err != nil {
		t.Fatalf("decode lock: %v", err)
	}
	lockedAt, err := time.Parse(time.RFC3339, lock.LockedAt)
	if err != nil {
		t.Fatalf("locked_at %q is not RFC3339: %v", lock.LockedAt, err)
	}
	if lock.Period != "2026-03" || !lockedAt.Equal(lockTime) {
		t.Fatalf("unexpected lock response: %+v", lock)
	}
	if f.ledger.lockCalls != 1 || len(f.ledger.lockActors) != 1 || f.ledger.lockActors[0] != f.admin.ID.String() {
		t.Fatalf("unexpected lock calls/actors: calls=%d actors=%v", f.ledger.lockCalls, f.ledger.lockActors)
	}

	rec = doJSONRequest(t, handler, http.MethodPost, "/v1/period-locks", `{"period":"2026-13"}`, f.adminToken, "period-post-invalid")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("lock invalid period status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/period-locks", "", "", "period-list-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("list without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/period-locks", "", f.viewerToken, "period-list-viewer")
	if rec.Code != http.StatusOK {
		t.Fatalf("list as viewer status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []struct {
			Period   string `json:"period"`
			LockedAt string `json:"locked_at"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode period list: %v", err)
	}
	if len(list.Items) != 1 || list.Items[0].Period != "2026-03" {
		t.Fatalf("unexpected period list: %+v", list.Items)
	}
	if f.ledger.listLockCalls != 1 {
		t.Fatalf("list calls = %d, want 1", f.ledger.listLockCalls)
	}
}
