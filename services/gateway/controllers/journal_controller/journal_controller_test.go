package journalcontroller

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

var fixedJournalTime = time.Date(2026, 3, 15, 9, 45, 0, 0, time.UTC)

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
	postResp   *ledgerv1.PostJournalResponse
	postErr    error
	postCalls  []*ledgerv1.PostJournalRequest
	postActors []string

	reverseResp   *ledgerv1.ReverseJournalResponse
	reverseErr    error
	reverseCalls  []*ledgerv1.ReverseJournalRequest
	reverseActors []string

	getResp  *ledgerv1.GetJournalResponse
	getErr   error
	getCalls []*ledgerv1.GetJournalRequest

	listResp  *ledgerv1.ListJournalsResponse
	listErr   error
	listCalls []*ledgerv1.ListJournalsRequest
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

func (f *fakeLedger) PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error) {
	f.postCalls = append(f.postCalls, req)
	f.postActors = append(f.postActors, outgoingActor(ctx))
	if f.postErr != nil {
		return nil, f.postErr
	}
	if f.postResp != nil {
		return f.postResp, nil
	}
	return &ledgerv1.PostJournalResponse{Journal: sampleJournal(uuid.NewString())}, nil
}

func (f *fakeLedger) ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error) {
	f.reverseCalls = append(f.reverseCalls, req)
	f.reverseActors = append(f.reverseActors, outgoingActor(ctx))
	if f.reverseErr != nil {
		return nil, f.reverseErr
	}
	if f.reverseResp != nil {
		return f.reverseResp, nil
	}
	journal := sampleJournal(uuid.NewString())
	journal.ReversalOfId = req.GetJournalId()
	return &ledgerv1.ReverseJournalResponse{Journal: journal}, nil
}

func (f *fakeLedger) GetJournal(_ context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error) {
	f.getCalls = append(f.getCalls, req)
	if f.getErr != nil {
		return nil, f.getErr
	}
	if f.getResp != nil {
		return f.getResp, nil
	}
	return &ledgerv1.GetJournalResponse{Journal: sampleJournal(req.GetId())}, nil
}

func (f *fakeLedger) ListJournals(_ context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error) {
	f.listCalls = append(f.listCalls, req)
	if f.listErr != nil {
		return nil, f.listErr
	}
	if f.listResp != nil {
		return f.listResp, nil
	}
	return &ledgerv1.ListJournalsResponse{}, nil
}

func sampleJournal(id string) *ledgerv1.Journal {
	accountA := uuid.NewString()
	accountB := uuid.NewString()
	return &ledgerv1.Journal{
		Id:               id,
		Number:           42,
		PostingDate:      "2026-03-15",
		Description:      "Opening entry",
		Currency:         "USD",
		TotalDebitMinor:  1500,
		TotalCreditMinor: 1500,
		IdempotencyKey:   "key-1",
		ReversalOfId:     "",
		CreatedAt:        timestamppb.New(fixedJournalTime),
		Lines: []*ledgerv1.JournalLine{
			{
				Id:          "line-1",
				AccountId:   accountA,
				Side:        ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
				AmountMinor: 1000,
				Description: "Cash",
				LineNo:      1,
			},
			{
				Id:          "line-2",
				AccountId:   accountB,
				Side:        ledgerv1.EntrySide_ENTRY_SIDE_CREDIT,
				AmountMinor: 1500,
				Description: "Revenue",
				LineNo:      2,
			},
		},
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

type journalFixture struct {
	handler         http.Handler
	ledger          *fakeLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newJournalFixture(t *testing.T) *journalFixture {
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
	router.With(authMiddleware).Get("/v1/journals", h.List)
	router.With(authMiddleware).Get("/v1/journals/{id}", h.Get)
	router.With(mutators...).Post("/v1/journals", h.Create)
	router.With(mutators...).Post("/v1/journals/{id}/reverse", h.Reverse)

	return &journalFixture{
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

func doJournalRequest(t *testing.T, handler http.Handler, method, reqPath, body, token, idemKey, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, reqPath, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	if reqID != "" {
		req.Header.Set(requestid.Header, reqID)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

type journalJSON struct {
	ID               string            `json:"id"`
	Number           int64             `json:"number"`
	PostingDate      string            `json:"posting_date"`
	Description      string            `json:"description"`
	Currency         string            `json:"currency"`
	TotalDebitMinor  int64             `json:"total_debit_minor"`
	TotalCreditMinor int64             `json:"total_credit_minor"`
	IdempotencyKey   string            `json:"idempotency_key"`
	ReversalOfID     string            `json:"reversal_of_id"`
	CreatedAt        string            `json:"created_at"`
	Lines            []journalLineJSON `json:"lines"`
}

type journalLineJSON struct {
	ID          string `json:"id"`
	AccountID   string `json:"account_id"`
	Side        string `json:"side"`
	AmountMinor int64  `json:"amount_minor"`
	Description string `json:"description"`
	LineNo      int32  `json:"line_no"`
}

type journalEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func decodeJournalError(t *testing.T, rec *httptest.ResponseRecorder) journalEnvelope {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env journalEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (body=%s)", err, rec.Body.String())
	}
	if env.Success {
		t.Fatalf("expected success=false, body=%s", rec.Body.String())
	}
	return env
}

func assertJournalError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) journalEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	env := decodeJournalError(t, rec)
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

func parseJournalJSON(t *testing.T, data []byte, want *ledgerv1.Journal) journalJSON {
	t.Helper()
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode raw journal: %v (body=%s)", err, data)
	}
	wantKeys := []string{
		"id", "number", "posting_date", "description", "currency",
		"total_debit_minor", "total_credit_minor", "idempotency_key",
		"reversal_of_id", "created_at", "lines",
	}
	if len(raw) != len(wantKeys) {
		t.Fatalf("journal JSON has %d fields, want %d: %s", len(raw), len(wantKeys), data)
	}
	for _, key := range wantKeys {
		if _, ok := raw[key]; !ok {
			t.Fatalf("journal JSON missing %q: %s", key, data)
		}
	}

	var got journalJSON
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode journal: %v", err)
	}
	if got.ID != want.GetId() || got.Number != want.GetNumber() ||
		got.PostingDate != want.GetPostingDate() || got.Description != want.GetDescription() ||
		got.Currency != want.GetCurrency() || got.TotalDebitMinor != want.GetTotalDebitMinor() ||
		got.TotalCreditMinor != want.GetTotalCreditMinor() || got.IdempotencyKey != want.GetIdempotencyKey() ||
		got.ReversalOfID != want.GetReversalOfId() {
		t.Fatalf("unexpected journal response: %+v", got)
	}
	createdAt, err := time.Parse(time.RFC3339, got.CreatedAt)
	if err != nil {
		t.Fatalf("created_at %q is not RFC3339: %v", got.CreatedAt, err)
	}
	if !createdAt.Equal(want.GetCreatedAt().AsTime()) {
		t.Fatalf("created_at = %s, want %s", createdAt, want.GetCreatedAt().AsTime())
	}

	wantLines := want.GetLines()
	if len(got.Lines) != len(wantLines) {
		t.Fatalf("lines len = %d, want %d", len(got.Lines), len(wantLines))
	}
	for i, line := range wantLines {
		gotLine := got.Lines[i]
		wantSide := journalSidesFromProto[line.GetSide()]
		if gotLine.ID != line.GetId() || gotLine.AccountID != line.GetAccountId() ||
			gotLine.Side != wantSide || gotLine.AmountMinor != line.GetAmountMinor() ||
			gotLine.Description != line.GetDescription() || gotLine.LineNo != line.GetLineNo() {
			t.Fatalf("line[%d] = %+v, want proto %+v", i, gotLine, line)
		}
	}
	return got
}

func decodeJournalResponse(t *testing.T, rec *httptest.ResponseRecorder, want *ledgerv1.Journal) journalJSON {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	return parseJournalJSON(t, rec.Body.Bytes(), want)
}

func decodePostJournalResponse(t *testing.T, rec *httptest.ResponseRecorder, want *ledgerv1.Journal, wantReplay bool) journalJSON {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode create response: %v (body=%s)", err, rec.Body.String())
	}
	if len(raw) != 2 {
		t.Fatalf("create response keys = %d, want 2: %s", len(raw), rec.Body.String())
	}
	journalRaw, ok := raw["journal"]
	if !ok {
		t.Fatalf("create response missing journal: %s", rec.Body.String())
	}
	replayRaw, ok := raw["idempotent_replay"]
	if !ok {
		t.Fatalf("create response missing idempotent_replay: %s", rec.Body.String())
	}
	var replay bool
	if err := json.Unmarshal(replayRaw, &replay); err != nil {
		t.Fatalf("decode idempotent_replay: %v", err)
	}
	if replay != wantReplay {
		t.Fatalf("idempotent_replay = %v, want %v", replay, wantReplay)
	}
	return parseJournalJSON(t, journalRaw, want)
}

const validJournalPayload = `{
	"posting_date": "2026-03-15",
	"description": "Opening entry",
	"currency": "usd",
	"lines": [
		{"account_id": "11111111-1111-1111-1111-111111111111", "side": "debit", "amount_minor": 1000, "description": "Cash"},
		{"account_id": "22222222-2222-2222-2222-222222222222", "side": "credit", "amount_minor": 1000, "description": "Revenue"}
	]
}`

func TestCreateJournalSuccessTrimsMapsAndSendsActor(t *testing.T) {
	f := newJournalFixture(t)
	journal := sampleJournal(uuid.NewString())
	journal.ReversalOfId = uuid.NewString()
	f.ledger.postResp = &ledgerv1.PostJournalResponse{Journal: journal, IdempotentReplay: false}

	payload := `{
		"posting_date": "  2026-03-15  ",
		"description": "  Opening entry  ",
		"currency": "  usd  ",
		"lines": [
			{"account_id": " 11111111-1111-1111-1111-111111111111 ", "side": " debit ", "amount_minor": 1500, "description": "  Cash  "},
			{"account_id": " 22222222-2222-2222-2222-222222222222 ", "side": " credit ", "amount_minor": 1500, "description": "  Revenue  "}
		]
	}`
	rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", payload, f.accountantToken, "  idem-key-1  ", "journal-create-ok")

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	decodePostJournalResponse(t, rec, journal, false)

	if len(f.ledger.postCalls) != 1 {
		t.Fatalf("post calls = %d, want 1", len(f.ledger.postCalls))
	}
	req := f.ledger.postCalls[0]
	if req.GetPostingDate() != "2026-03-15" || req.GetDescription() != "Opening entry" ||
		req.GetCurrency() != "USD" || req.GetIdempotencyKey() != "idem-key-1" {
		t.Fatalf("unexpected post request header fields: %+v", req)
	}
	if len(req.GetLines()) != 2 {
		t.Fatalf("post lines = %d, want 2", len(req.GetLines()))
	}
	first := req.GetLines()[0]
	if first.GetAccountId() != "11111111-1111-1111-1111-111111111111" ||
		first.GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_DEBIT ||
		first.GetAmountMinor() != 1500 || first.GetDescription() != "Cash" {
		t.Fatalf("unexpected first line: %+v", first)
	}
	second := req.GetLines()[1]
	if second.GetAccountId() != "22222222-2222-2222-2222-222222222222" ||
		second.GetSide() != ledgerv1.EntrySide_ENTRY_SIDE_CREDIT ||
		second.GetAmountMinor() != 1500 || second.GetDescription() != "Revenue" {
		t.Fatalf("unexpected second line: %+v", second)
	}
	if len(f.ledger.postActors) != 1 || f.ledger.postActors[0] != f.accountant.ID.String() {
		t.Fatalf("post actors = %v, want [%s]", f.ledger.postActors, f.accountant.ID)
	}
}

func TestCreateJournalMaxLengthsAndAdminRole(t *testing.T) {
	f := newJournalFixture(t)
	journal := sampleJournal(uuid.NewString())
	f.ledger.postResp = &ledgerv1.PostJournalResponse{Journal: journal}

	desc := strings.Repeat("d", 512)
	lineDesc := strings.Repeat("l", 256)
	idemKey := "  " + strings.Repeat("k", 128) + "  "
	payload := fmt.Sprintf(`{
		"posting_date": "2026-03-15",
		"description": "%s",
		"currency": " eur ",
		"lines": [
			{"account_id": "a", "side": "debit", "amount_minor": 1, "description": "%s"},
			{"account_id": "b", "side": "credit", "amount_minor": 1, "description": "%s"}
		]
	}`, desc, lineDesc, lineDesc)
	rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", payload, f.adminToken, idemKey, "journal-max-len")

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	req := f.ledger.postCalls[0]
	if req.GetDescription() != desc || req.GetCurrency() != "EUR" || req.GetIdempotencyKey() != strings.Repeat("k", 128) {
		t.Fatalf("unexpected normalized request: %+v", req)
	}
	if req.GetLines()[0].GetDescription() != lineDesc || req.GetLines()[1].GetDescription() != lineDesc {
		t.Fatalf("unexpected line descriptions: %+v", req.GetLines())
	}
	if len(f.ledger.postActors) != 1 || f.ledger.postActors[0] != f.admin.ID.String() {
		t.Fatalf("post actors = %v, want [%s]", f.ledger.postActors, f.admin.ID)
	}
}

func TestCreateJournalIdempotentReplay(t *testing.T) {
	f := newJournalFixture(t)
	journal := sampleJournal(uuid.NewString())
	journal.IdempotencyKey = "replay-key"
	f.ledger.postResp = &ledgerv1.PostJournalResponse{Journal: journal, IdempotentReplay: true}

	rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", validJournalPayload, f.adminToken, "  replay-key  ", "journal-replay")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	decodePostJournalResponse(t, rec, journal, true)
	if len(f.ledger.postCalls) != 1 || f.ledger.postCalls[0].GetIdempotencyKey() != "replay-key" {
		t.Fatalf("unexpected idempotency key call: %+v", f.ledger.postCalls)
	}
}

func TestCreateJournalValidation(t *testing.T) {
	longDesc := strings.Repeat("d", 513)
	longLineDesc := strings.Repeat("l", 257)
	line := func(account, side, amount, desc string) string {
		return fmt.Sprintf(`{"account_id":%q,"side":%q,"amount_minor":%s,"description":%q}`, account, side, amount, desc)
	}
	twoLines := func(first string) string {
		return "[ " + first + ", " + line("22222222-2222-4222-8222-222222222222", "credit", "1000", "ok") + " ]"
	}

	cases := []struct {
		name       string
		payload    string
		wantFields []string
	}{
		{"missing all", `{}`, []string{"posting_date", "currency", "lines"}},
		{"whitespace only", `{"posting_date":"   ","currency":"   ","lines":[]}`, []string{"posting_date", "currency", "lines"}},
		{"invalid calendar date", `{"posting_date":"2026-02-30","currency":"USD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"posting_date"}},
		{"invalid month", `{"posting_date":"2026-13-01","currency":"USD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"posting_date"}},
		{"reversed date format", `{"posting_date":"15-03-2026","currency":"USD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"posting_date"}},
		{"unpadded date", `{"posting_date":"2026-3-15","currency":"USD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"posting_date"}},
		{"datetime instead of date", `{"posting_date":"2026-03-15T00:00:00Z","currency":"USD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"posting_date"}},
		{"currency too short", `{"posting_date":"2026-03-15","currency":"US","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"currency"}},
		{"currency too long", `{"posting_date":"2026-03-15","currency":"USDD","lines":[` + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"currency"}},
		{"description too long", fmt.Sprintf(`{"posting_date":"2026-03-15","description":%q,"currency":"USD","lines":[`, longDesc) + line("a", "debit", "1", "") + `,` + line("b", "credit", "1", "") + `]}`, []string{"description"}},
		{"one line", `{"posting_date":"2026-03-15","currency":"USD","lines":[` + line("a", "debit", "1", "") + `]}`, []string{"lines"}},
		{"too many lines", func() string {
			lines := make([]string, 101)
			for i := range lines {
				lines[i] = line(fmt.Sprintf("a%d", i), "debit", "1", "")
			}
			return `{"posting_date":"2026-03-15","currency":"USD","lines":[` + strings.Join(lines, ",") + `]}`
		}(), []string{"lines"}},
		{"line missing account", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("   ", "debit", "1", "")) + `}`, []string{"lines[0].account_id"}},
		{"line invalid side", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("a", "DEBIT", "1", "")) + `}`, []string{"lines[0].side"}},
		{"line unknown side", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("a", "both", "1", "")) + `}`, []string{"lines[0].side"}},
		{"line zero amount", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("a", "debit", "0", "")) + `}`, []string{"lines[0].amount_minor"}},
		{"line negative amount", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("a", "debit", "-5", "")) + `}`, []string{"lines[0].amount_minor"}},
		{"line description too long", `{"posting_date":"2026-03-15","currency":"USD","lines":` + twoLines(line("a", "debit", "1", longLineDesc)) + `}`, []string{"lines[0].description"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newJournalFixture(t)
			reqID := "validation-" + strings.ReplaceAll(tc.name, " ", "-")
			rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", tc.payload, f.adminToken, "", reqID)

			env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeValidation, reqID)
			for _, field := range tc.wantFields {
				if env.Fields[field] == "" {
					t.Fatalf("expected field error for %q, got %v", field, env.Fields)
				}
			}
			if len(f.ledger.postCalls) != 0 || len(f.ledger.postActors) != 0 {
				t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.postCalls), f.ledger.postActors)
			}
		})
	}

	t.Run("malformed JSON", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", `{"posting_date":`, f.adminToken, "", "bad-json")
		env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "bad-json")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.postCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.postCalls))
		}
	})

	t.Run("idempotency key too long", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", validJournalPayload, f.adminToken, strings.Repeat("k", 129), "idem-too-long")
		env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "idem-too-long")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.postCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.postCalls))
		}
	})
}

func TestCreateJournalLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "unbalanced journal maps to 400",
			err:        ledgerDomainError(codes.InvalidArgument, "UNBALANCED_JOURNAL", "raw-unbalanced-secret"),
			wantStatus: http.StatusBadRequest,
			wantCode:   xerror.CodeUnbalancedJournal,
			rawSecret:  "raw-unbalanced-secret",
		},
		{
			name:       "period locked maps to 409",
			err:        ledgerDomainError(codes.FailedPrecondition, "PERIOD_LOCKED", "raw-period-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodePeriodLocked,
			rawSecret:  "raw-period-secret",
		},
		{
			name:       "invalid currency maps to 400",
			err:        ledgerDomainError(codes.InvalidArgument, "INVALID_CURRENCY", "raw-currency-secret"),
			wantStatus: http.StatusBadRequest,
			wantCode:   xerror.CodeInvalidCurrency,
			rawSecret:  "raw-currency-secret",
		},
		{
			name:       "idempotency conflict maps to 409",
			err:        ledgerDomainError(codes.AlreadyExists, "IDEMPOTENCY_KEY_CONFLICT", "raw-idem-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodeIdempotencyKeyConflict,
			rawSecret:  "raw-idem-secret",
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
			f := newJournalFixture(t)
			f.ledger.postErr = tc.err
			rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", validJournalPayload, f.adminToken, "err-key", "create-err")

			assertJournalError(t, rec, tc.wantStatus, tc.wantCode, "create-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func TestGetJournalSuccessAndErrors(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		f := newJournalFixture(t)
		journalID := uuid.NewString()
		journal := sampleJournal(journalID)
		journal.ReversalOfId = uuid.NewString()
		f.ledger.getResp = &ledgerv1.GetJournalResponse{Journal: journal}

		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals/"+journalID, "", f.viewerToken, "", "get-journal-ok")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		decodeJournalResponse(t, rec, journal)
		if len(f.ledger.getCalls) != 1 || f.ledger.getCalls[0].GetId() != journalID {
			t.Fatalf("unexpected get calls: %+v", f.ledger.getCalls)
		}
	})

	invalidIDs := []string{"not-a-uuid", "123", "00000000-0000-0000-0000-000000000000", "550e8400-e29b-41d4-a716-44665544000"}
	for _, id := range invalidIDs {
		t.Run("invalid id "+id, func(t *testing.T) {
			f := newJournalFixture(t)
			rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals/"+id, "", f.viewerToken, "", "get-journal-invalid")
			env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "get-journal-invalid")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.getCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.getCalls))
			}
		})
	}

	t.Run("ledger not found maps to 404", func(t *testing.T) {
		f := newJournalFixture(t)
		f.ledger.getErr = ledgerDomainError(codes.NotFound, "NOT_FOUND", "raw-missing-secret")
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals/"+uuid.NewString(), "", f.viewerToken, "", "get-journal-missing")
		assertJournalError(t, rec, http.StatusNotFound, xerror.CodeNotFound, "get-journal-missing")
		if strings.Contains(rec.Body.String(), "raw-missing-secret") {
			t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
		}
	})

	t.Run("ledger unavailable maps to 503", func(t *testing.T) {
		f := newJournalFixture(t)
		f.ledger.getErr = status.Error(codes.DeadlineExceeded, "raw-timeout-secret")
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals/"+uuid.NewString(), "", f.viewerToken, "", "get-journal-timeout")
		assertJournalError(t, rec, http.StatusServiceUnavailable, xerror.CodeServiceUnavailable, "get-journal-timeout")
		if strings.Contains(rec.Body.String(), "raw-timeout-secret") {
			t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
		}
	})
}

func TestListJournalsSuccessPaginationAndFilters(t *testing.T) {
	t.Run("default pagination and response shape", func(t *testing.T) {
		f := newJournalFixture(t)
		first := sampleJournal(uuid.NewString())
		second := sampleJournal(uuid.NewString())
		second.ReversalOfId = first.GetId()
		f.ledger.listResp = &ledgerv1.ListJournalsResponse{Journals: []*ledgerv1.Journal{first, second}}

		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals", "", f.viewerToken, "", "list-default")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.listCalls) != 1 {
			t.Fatalf("list calls = %d, want 1", len(f.ledger.listCalls))
		}
		req := f.ledger.listCalls[0]
		if req.GetLimit() != 50 || req.GetOffset() != 0 || req.GetFromDate() != "" || req.GetToDate() != "" {
			t.Fatalf("unexpected default list request: %+v", req)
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
		parseJournalJSON(t, items[0], first)
		parseJournalJSON(t, items[1], second)
	})

	t.Run("empty list returns empty array", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals", "", f.viewerToken, "", "list-empty")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != `{"items":[]}` {
			t.Fatalf("body = %s, want {\"items\":[]}", rec.Body.String())
		}
	})

	queryCases := []struct {
		name         string
		query        string
		wantLimit    int32
		wantOffset   int32
		wantFromDate string
		wantToDate   string
	}{
		{"explicit values", "?limit=10&offset=5&from_date=2026-01-01&to_date=2026-01-31", 10, 5, "2026-01-01", "2026-01-31"},
		{"only from date", "?from_date=2026-02-28", 50, 0, "2026-02-28", ""},
		{"only to date", "?to_date=2026-12-31", 50, 0, "", "2026-12-31"},
		{"trimmed dates", "?from_date=%202026-01-01%20&to_date=%202026-01-02%20", 50, 0, "2026-01-01", "2026-01-02"},
		{"blank dates treated as empty", "?from_date=%20&to_date=", 50, 0, "", ""},
		{"limit above max clamps", "?limit=500", 100, 0, "", ""},
		{"limit at max", "?limit=100", 100, 0, "", ""},
		{"non-positive limit defaults", "?limit=0", 50, 0, "", ""},
		{"negative limit defaults", "?limit=-5", 50, 0, "", ""},
		{"negative offset clamps", "?offset=-7", 50, 0, "", ""},
	}
	for _, tc := range queryCases {
		t.Run(tc.name, func(t *testing.T) {
			f := newJournalFixture(t)
			rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals"+tc.query, "", f.viewerToken, "", "list-query")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if len(f.ledger.listCalls) != 1 {
				t.Fatalf("list calls = %d, want 1", len(f.ledger.listCalls))
			}
			req := f.ledger.listCalls[0]
			if req.GetLimit() != tc.wantLimit || req.GetOffset() != tc.wantOffset ||
				req.GetFromDate() != tc.wantFromDate || req.GetToDate() != tc.wantToDate {
				t.Fatalf("request = (limit=%d, offset=%d, from=%q, to=%q), want (%d, %d, %q, %q)",
					req.GetLimit(), req.GetOffset(), req.GetFromDate(), req.GetToDate(),
					tc.wantLimit, tc.wantOffset, tc.wantFromDate, tc.wantToDate)
			}
		})
	}

	invalidQueries := []string{
		"?limit=abc", "?offset=abc", "?limit=1.5",
		"?from_date=bad", "?from_date=2026-02-30", "?to_date=2026-13-01", "?to_date=15-03-2026",
		"?from_date=2026-01-01&to_date=2026-1-5",
	}
	for _, query := range invalidQueries {
		t.Run("invalid query "+query, func(t *testing.T) {
			f := newJournalFixture(t)
			rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals"+query, "", f.viewerToken, "", "list-invalid")
			env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "list-invalid")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.listCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.listCalls))
			}
		})
	}

	t.Run("ledger error maps and does not leak", func(t *testing.T) {
		f := newJournalFixture(t)
		f.ledger.listErr = status.Error(codes.Unavailable, "raw-list-unavailable")
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals", "", f.viewerToken, "", "list-err")
		assertJournalError(t, rec, http.StatusServiceUnavailable, xerror.CodeServiceUnavailable, "list-err")
		if strings.Contains(rec.Body.String(), "raw-list-unavailable") {
			t.Fatalf("response leaked raw gRPC error: %s", rec.Body.String())
		}
	})
}

func TestJournalRBAC(t *testing.T) {
	t.Run("unauthenticated requests return 401", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals", "", "", "", "journal-noauth")
		assertJournalError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "journal-noauth")

		rec = doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", validJournalPayload, "", "", "journal-post-noauth")
		assertJournalError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "journal-post-noauth")
	})

	t.Run("viewer cannot post journal", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals", validJournalPayload, f.viewerToken, "idem", "journal-viewer-post")
		assertJournalError(t, rec, http.StatusForbidden, xerror.CodeForbidden, "journal-viewer-post")
		if len(f.ledger.postCalls) != 0 || len(f.ledger.postActors) != 0 {
			t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.postCalls), f.ledger.postActors)
		}
	})

	t.Run("viewer can get and list", func(t *testing.T) {
		f := newJournalFixture(t)
		journalID := uuid.NewString()
		rec := doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals/"+journalID, "", f.viewerToken, "", "journal-viewer-get")
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer get status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		rec = doJournalRequest(t, f.handler, http.MethodGet, "/v1/journals", "", f.viewerToken, "", "journal-viewer-list")
		if rec.Code != http.StatusOK {
			t.Fatalf("viewer list status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
	})
}

const validReversePayload = `{"posting_date":"2026-03-15","description":"Reversing entry"}`

func TestReverseJournalSuccessMapsRequestAndSendsActor(t *testing.T) {
	f := newJournalFixture(t)
	journalID := uuid.NewString()
	journal := sampleJournal(uuid.NewString())
	journal.ReversalOfId = journalID
	journal.Description = "Reversing entry"
	f.ledger.reverseResp = &ledgerv1.ReverseJournalResponse{Journal: journal, IdempotentReplay: false}

	payload := `{
		"posting_date": "  2026-03-15  ",
		"description": "  Reversing entry  "
	}`
	rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.accountantToken, "  reverse-key-1  ", "journal-reverse-ok")

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	decodePostJournalResponse(t, rec, journal, false)

	if len(f.ledger.reverseCalls) != 1 {
		t.Fatalf("reverse calls = %d, want 1", len(f.ledger.reverseCalls))
	}
	req := f.ledger.reverseCalls[0]
	if req.GetJournalId() != journalID || req.GetPostingDate() != "2026-03-15" ||
		req.GetDescription() != "Reversing entry" || req.GetIdempotencyKey() != "reverse-key-1" {
		t.Fatalf("unexpected reverse request: %+v", req)
	}
	if len(f.ledger.reverseActors) != 1 || f.ledger.reverseActors[0] != f.accountant.ID.String() {
		t.Fatalf("reverse actors = %v, want [%s]", f.ledger.reverseActors, f.accountant.ID)
	}
}

func TestReverseJournalIdempotentReplayAndOptionalDescription(t *testing.T) {
	f := newJournalFixture(t)
	journalID := uuid.NewString()
	journal := sampleJournal(uuid.NewString())
	journal.ReversalOfId = journalID
	journal.IdempotencyKey = "replay-key"
	f.ledger.reverseResp = &ledgerv1.ReverseJournalResponse{Journal: journal, IdempotentReplay: true}

	rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", `{"posting_date":"2026-03-15"}`, f.adminToken, "  replay-key  ", "journal-reverse-replay")
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	decodePostJournalResponse(t, rec, journal, true)
	if len(f.ledger.reverseCalls) != 1 || f.ledger.reverseCalls[0].GetIdempotencyKey() != "replay-key" {
		t.Fatalf("unexpected reverse calls: %+v", f.ledger.reverseCalls)
	}
	if f.ledger.reverseCalls[0].GetDescription() != "" {
		t.Fatalf("description = %q, want empty", f.ledger.reverseCalls[0].GetDescription())
	}
	if len(f.ledger.reverseActors) != 1 || f.ledger.reverseActors[0] != f.admin.ID.String() {
		t.Fatalf("reverse actors = %v, want [%s]", f.ledger.reverseActors, f.admin.ID)
	}
}

func TestReverseJournalValidation(t *testing.T) {
	journalID := uuid.NewString()
	longDesc := strings.Repeat("d", 513)
	cases := []struct {
		name       string
		payload    string
		wantFields []string
	}{
		{"missing posting date", `{}`, []string{"posting_date"}},
		{"whitespace posting date", `{"posting_date":"   "}`, []string{"posting_date"}},
		{"invalid calendar date", `{"posting_date":"2026-02-30"}`, []string{"posting_date"}},
		{"invalid month", `{"posting_date":"2026-13-01"}`, []string{"posting_date"}},
		{"reversed date format", `{"posting_date":"15-03-2026"}`, []string{"posting_date"}},
		{"unpadded date", `{"posting_date":"2026-3-15"}`, []string{"posting_date"}},
		{"datetime instead of date", `{"posting_date":"2026-03-15T00:00:00Z"}`, []string{"posting_date"}},
		{"description too long", fmt.Sprintf(`{"posting_date":"2026-03-15","description":%q}`, longDesc), []string{"description"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newJournalFixture(t)
			reqID := "reverse-validation-" + strings.ReplaceAll(tc.name, " ", "-")
			rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", tc.payload, f.adminToken, "", reqID)

			env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeValidation, reqID)
			for _, field := range tc.wantFields {
				if env.Fields[field] == "" {
					t.Fatalf("expected field error for %q, got %v", field, env.Fields)
				}
			}
			if len(f.ledger.reverseCalls) != 0 || len(f.ledger.reverseActors) != 0 {
				t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.reverseCalls), f.ledger.reverseActors)
			}
		})
	}

	t.Run("description at max length accepted", func(t *testing.T) {
		f := newJournalFixture(t)
		desc := strings.Repeat("d", 512)
		payload := fmt.Sprintf(`{"posting_date":"2026-03-15","description":%q}`, desc)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", payload, f.adminToken, "", "reverse-max-desc")
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.reverseCalls) != 1 || f.ledger.reverseCalls[0].GetDescription() != desc {
			t.Fatalf("unexpected reverse calls: %+v", f.ledger.reverseCalls)
		}
	})

	invalidIDs := []string{"not-a-uuid", "123", "00000000-0000-0000-0000-000000000000", "550e8400-e29b-41d4-a716-44665544000"}
	for _, id := range invalidIDs {
		t.Run("invalid id "+id, func(t *testing.T) {
			f := newJournalFixture(t)
			rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+id+"/reverse", validReversePayload, f.adminToken, "", "reverse-invalid-id")
			env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "reverse-invalid-id")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.reverseCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.reverseCalls))
			}
		})
	}

	t.Run("malformed JSON", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", `{"posting_date":`, f.adminToken, "", "reverse-bad-json")
		env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "reverse-bad-json")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.reverseCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.reverseCalls))
		}
	})

	t.Run("idempotency key at max length accepted", func(t *testing.T) {
		f := newJournalFixture(t)
		key := strings.Repeat("k", 128)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", validReversePayload, f.adminToken, key, "reverse-max-idem")
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201: %s", rec.Code, rec.Body.String())
		}
		if len(f.ledger.reverseCalls) != 1 || f.ledger.reverseCalls[0].GetIdempotencyKey() != key {
			t.Fatalf("unexpected reverse calls: %+v", f.ledger.reverseCalls)
		}
	})

	t.Run("idempotency key too long", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+journalID+"/reverse", validReversePayload, f.adminToken, strings.Repeat("k", 129), "reverse-idem-too-long")
		env := assertJournalError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "reverse-idem-too-long")
		if len(env.Fields) != 0 {
			t.Fatalf("expected no fields, got %v", env.Fields)
		}
		if len(f.ledger.reverseCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.reverseCalls))
		}
	})
}

func TestReverseJournalLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "journal already reversed maps to 409",
			err:        ledgerDomainError(codes.FailedPrecondition, "JOURNAL_ALREADY_REVERSED", "raw-already-reversed-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodeJournalAlreadyReversed,
			rawSecret:  "raw-already-reversed-secret",
		},
		{
			name:       "cannot reverse reversal maps to 409",
			err:        ledgerDomainError(codes.FailedPrecondition, "CANNOT_REVERSE_REVERSAL", "raw-cannot-reverse-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodeCannotReverseReversal,
			rawSecret:  "raw-cannot-reverse-secret",
		},
		{
			name:       "period locked maps to 409",
			err:        ledgerDomainError(codes.FailedPrecondition, "PERIOD_LOCKED", "raw-period-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodePeriodLocked,
			rawSecret:  "raw-period-secret",
		},
		{
			name:       "idempotency conflict maps to 409",
			err:        ledgerDomainError(codes.AlreadyExists, "IDEMPOTENCY_KEY_CONFLICT", "raw-idem-secret"),
			wantStatus: http.StatusConflict,
			wantCode:   xerror.CodeIdempotencyKeyConflict,
			rawSecret:  "raw-idem-secret",
		},
		{
			name:       "not found maps to 404",
			err:        ledgerDomainError(codes.NotFound, "NOT_FOUND", "raw-missing-secret"),
			wantStatus: http.StatusNotFound,
			wantCode:   xerror.CodeNotFound,
			rawSecret:  "raw-missing-secret",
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
			f := newJournalFixture(t)
			f.ledger.reverseErr = tc.err
			rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+uuid.NewString()+"/reverse", validReversePayload, f.adminToken, "err-key", "reverse-err")

			assertJournalError(t, rec, tc.wantStatus, tc.wantCode, "reverse-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func TestReverseJournalRBAC(t *testing.T) {
	t.Run("unauthenticated returns 401", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+uuid.NewString()+"/reverse", validReversePayload, "", "", "reverse-noauth")
		assertJournalError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "reverse-noauth")
		if len(f.ledger.reverseCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.reverseCalls))
		}
	})

	t.Run("viewer cannot reverse journal", func(t *testing.T) {
		f := newJournalFixture(t)
		rec := doJournalRequest(t, f.handler, http.MethodPost, "/v1/journals/"+uuid.NewString()+"/reverse", validReversePayload, f.viewerToken, "idem", "reverse-viewer")
		assertJournalError(t, rec, http.StatusForbidden, xerror.CodeForbidden, "reverse-viewer")
		if len(f.ledger.reverseCalls) != 0 || len(f.ledger.reverseActors) != 0 {
			t.Fatalf("ledger unexpectedly called: calls=%d actors=%v", len(f.ledger.reverseCalls), f.ledger.reverseActors)
		}
	})
}
