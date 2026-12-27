package reportcontroller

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
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const largeInt int64 = 9007199254740993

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

type fakeReportLedger struct {
	trialResp  *ledgerv1.GetTrialBalanceResponse
	trialErr   error
	trialCalls []*ledgerv1.GetTrialBalanceRequest

	ledgerResp  *ledgerv1.GetAccountLedgerResponse
	ledgerErr   error
	ledgerCalls []*ledgerv1.GetAccountLedgerRequest
}

func (f *fakeReportLedger) GetTrialBalance(_ context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error) {
	f.trialCalls = append(f.trialCalls, req)
	if f.trialErr != nil {
		return nil, f.trialErr
	}
	if f.trialResp != nil {
		return f.trialResp, nil
	}
	return &ledgerv1.GetTrialBalanceResponse{}, nil
}

func (f *fakeReportLedger) GetAccountLedger(_ context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error) {
	f.ledgerCalls = append(f.ledgerCalls, req)
	if f.ledgerErr != nil {
		return nil, f.ledgerErr
	}
	if f.ledgerResp != nil {
		return f.ledgerResp, nil
	}
	return &ledgerv1.GetAccountLedgerResponse{}, nil
}

func ledgerDomainError(code codes.Code, reason, raw string) error {
	st := status.New(code, raw)
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{Domain: "ledger", Reason: reason})
	if err != nil {
		return st.Err()
	}
	return detailed.Err()
}

type reportFixture struct {
	handler         http.Handler
	ledger          *fakeReportLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newReportFixture(t *testing.T) *reportFixture {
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

	ledger := &fakeReportLedger{}
	h := New(ledger)
	router := chi.NewRouter()
	router.Use(requestid.Middleware)
	authMiddleware := middlewares.AuthMiddleware(store, signer.PublicKey())
	router.With(authMiddleware).Get("/v1/reports/trial-balance", h.GetTrialBalance)
	router.With(authMiddleware).Get("/v1/accounts/{id}/ledger", h.GetAccountLedger)

	return &reportFixture{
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

func doReportRequest(t *testing.T, handler http.Handler, method, reqPath, token, reqID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, reqPath, nil)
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

type reportEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func assertReportError(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode xerror.Code, reqID string) reportEnvelope {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d: %s", rec.Code, wantStatus, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var env reportEnvelope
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

func assertJSONKeys(t *testing.T, raw map[string]json.RawMessage, wantKeys []string) {
	t.Helper()
	if len(raw) != len(wantKeys) {
		t.Fatalf("JSON has %d fields, want %d", len(raw), len(wantKeys))
	}
	for _, key := range wantKeys {
		if _, ok := raw[key]; !ok {
			t.Fatalf("JSON missing %q", key)
		}
	}
}

func sampleTrialBalance() (*ledgerv1.GetTrialBalanceResponse, string) {
	currency := "USD"
	return &ledgerv1.GetTrialBalanceResponse{
		Rows: []*ledgerv1.TrialBalanceRow{
			{AccountId: uuid.NewString(), AccountCode: "1000", AccountName: "Cash", AccountType: ledgerv1.AccountType_ACCOUNT_TYPE_ASSET, DebitMinor: largeInt, CreditMinor: 0, BalanceMinor: largeInt},
			{AccountId: uuid.NewString(), AccountCode: "2000", AccountName: "Payable", AccountType: ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY, DebitMinor: 100, CreditMinor: 250, BalanceMinor: -150},
			{AccountId: uuid.NewString(), AccountCode: "3000", AccountName: "Capital", AccountType: ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY, DebitMinor: 0, CreditMinor: 500, BalanceMinor: -500},
			{AccountId: uuid.NewString(), AccountCode: "4000", AccountName: "Revenue", AccountType: ledgerv1.AccountType_ACCOUNT_TYPE_INCOME, DebitMinor: 10, CreditMinor: 750, BalanceMinor: -740},
			{AccountId: uuid.NewString(), AccountCode: "5000", AccountName: "Rent", AccountType: ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE, DebitMinor: 300, CreditMinor: 20, BalanceMinor: 280},
		},
		TotalDebitMinor:  largeInt,
		TotalCreditMinor: 1520,
		Currency:         currency,
	}, currency
}

func TestTrialBalanceSuccessMapsAllFields(t *testing.T) {
	f := newReportFixture(t)
	resp, currency := sampleTrialBalance()
	f.ledger.trialResp = resp

	rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/reports/trial-balance?as_of_date=%202026-03-15%20", f.viewerToken, "trial-balance-ok")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	if len(f.ledger.trialCalls) != 1 || f.ledger.trialCalls[0].GetAsOfDate() != "2026-03-15" {
		t.Fatalf("unexpected trial balance calls: %+v", f.ledger.trialCalls)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw trial balance: %v", err)
	}
	assertJSONKeys(t, raw, []string{"rows", "total_debit_minor", "total_credit_minor", "currency"})

	var got struct {
		Rows []struct {
			AccountID    string `json:"account_id"`
			AccountCode  string `json:"account_code"`
			AccountName  string `json:"account_name"`
			AccountType  string `json:"account_type"`
			DebitMinor   int64  `json:"debit_minor"`
			CreditMinor  int64  `json:"credit_minor"`
			BalanceMinor int64  `json:"balance_minor"`
		} `json:"rows"`
		TotalDebitMinor  int64  `json:"total_debit_minor"`
		TotalCreditMinor int64  `json:"total_credit_minor"`
		Currency         string `json:"currency"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode trial balance: %v", err)
	}
	if got.TotalDebitMinor != resp.GetTotalDebitMinor() || got.TotalCreditMinor != resp.GetTotalCreditMinor() || got.Currency != currency {
		t.Fatalf("unexpected trial balance totals: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), "9007199254740993") {
		t.Fatalf("large int64 was not encoded exactly: %s", rec.Body.String())
	}

	wantTypes := []string{"asset", "liability", "equity", "income", "expense"}
	wantRows := resp.GetRows()
	if len(got.Rows) != len(wantRows) {
		t.Fatalf("rows len = %d, want %d", len(got.Rows), len(wantRows))
	}
	var rowsRaw []json.RawMessage
	if err := json.Unmarshal(raw["rows"], &rowsRaw); err != nil {
		t.Fatalf("decode raw rows: %v", err)
	}
	for i, want := range wantRows {
		var rowRaw map[string]json.RawMessage
		if err := json.Unmarshal(rowsRaw[i], &rowRaw); err != nil {
			t.Fatalf("decode raw row %d: %v", i, err)
		}
		assertJSONKeys(t, rowRaw, []string{"account_id", "account_code", "account_name", "account_type", "debit_minor", "credit_minor", "balance_minor"})

		row := got.Rows[i]
		if row.AccountID != want.GetAccountId() || row.AccountCode != want.GetAccountCode() ||
			row.AccountName != want.GetAccountName() || row.AccountType != wantTypes[i] ||
			row.DebitMinor != want.GetDebitMinor() || row.CreditMinor != want.GetCreditMinor() ||
			row.BalanceMinor != want.GetBalanceMinor() {
			t.Fatalf("row[%d] = %+v, want proto %+v", i, row, want)
		}
	}
}

func TestTrialBalanceEmptyDateAnyRoleAndEmptyRows(t *testing.T) {
	t.Run("blank date passes empty filter for every role", func(t *testing.T) {
		f := newReportFixture(t)
		f.ledger.trialResp = &ledgerv1.GetTrialBalanceResponse{Currency: "USD"}

		for _, tc := range []struct {
			name  string
			token string
			query string
		}{
			{"admin", f.adminToken, ""},
			{"accountant", f.accountantToken, "?as_of_date="},
			{"viewer", f.viewerToken, "?as_of_date=%20%20"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/reports/trial-balance"+tc.query, tc.token, "trial-balance-empty")
				if rec.Code != http.StatusOK {
					t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
				}
				if strings.TrimSpace(rec.Body.String()) != `{"rows":[],"total_debit_minor":0,"total_credit_minor":0,"currency":"USD"}` {
					t.Fatalf("unexpected body: %s", rec.Body.String())
				}
			})
		}
		if len(f.ledger.trialCalls) != 3 {
			t.Fatalf("trial calls = %d, want 3", len(f.ledger.trialCalls))
		}
		for i, req := range f.ledger.trialCalls {
			if req.GetAsOfDate() != "" {
				t.Fatalf("call[%d] as_of_date = %q, want empty", i, req.GetAsOfDate())
			}
		}
	})
}

func TestTrialBalanceInvalidQueryAndUnauthenticated(t *testing.T) {
	t.Run("invalid as_of_date returns 400 without calling ledger", func(t *testing.T) {
		queries := []string{
			"?as_of_date=bad",
			"?as_of_date=2026-02-30",
			"?as_of_date=2026-13-01",
			"?as_of_date=15-03-2026",
			"?as_of_date=2026-3-15",
			"?as_of_date=2026-03-15T00:00:00Z",
			"?as_of_date=2026/03/15",
		}
		for _, query := range queries {
			t.Run(query, func(t *testing.T) {
				f := newReportFixture(t)
				rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/reports/trial-balance"+query, f.viewerToken, "trial-balance-invalid")
				env := assertReportError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "trial-balance-invalid")
				if len(env.Fields) != 0 {
					t.Fatalf("expected no fields, got %v", env.Fields)
				}
				if len(f.ledger.trialCalls) != 0 {
					t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.trialCalls))
				}
			})
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		f := newReportFixture(t)
		rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/reports/trial-balance", "", "trial-balance-noauth")
		assertReportError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "trial-balance-noauth")
		if len(f.ledger.trialCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.trialCalls))
		}
	})
}

func TestTrialBalanceLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "invalid argument maps to 400",
			err:        ledgerDomainError(codes.InvalidArgument, "INVALID_ARGUMENT", "raw-invalid-secret"),
			wantStatus: http.StatusBadRequest,
			wantCode:   xerror.CodeBadRequest,
			rawSecret:  "raw-invalid-secret",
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
			f := newReportFixture(t)
			f.ledger.trialErr = tc.err
			rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/reports/trial-balance", f.adminToken, "trial-balance-err")
			assertReportError(t, rec, tc.wantStatus, tc.wantCode, "trial-balance-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func sampleAccountLedger() *ledgerv1.GetAccountLedgerResponse {
	return &ledgerv1.GetAccountLedgerResponse{
		Entries: []*ledgerv1.AccountLedgerEntry{
			{
				JournalId:           uuid.NewString(),
				JournalNumber:       42,
				PostingDate:         "2026-03-15",
				JournalDescription:  "Opening entry",
				LineDescription:     "Cash",
				Side:                ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
				AmountMinor:         largeInt,
				RunningBalanceMinor: largeInt,
			},
			{
				JournalId:           uuid.NewString(),
				JournalNumber:       43,
				PostingDate:         "2026-03-16",
				JournalDescription:  "Expense payment",
				LineDescription:     "Rent",
				Side:                ledgerv1.EntrySide_ENTRY_SIDE_CREDIT,
				AmountMinor:         250,
				RunningBalanceMinor: largeInt - 250,
			},
		},
		OpeningBalanceMinor: 500,
		ClosingBalanceMinor: largeInt - 250,
		Currency:            "USD",
	}
}

func TestAccountLedgerSuccessMapsAllFieldsAndTrimsDates(t *testing.T) {
	f := newReportFixture(t)
	accountID := uuid.NewString()
	resp := sampleAccountLedger()
	f.ledger.ledgerResp = resp

	rec := doReportRequest(t, f.handler, http.MethodGet,
		"/v1/accounts/"+accountID+"/ledger?from_date=%202026-01-01%20&to_date=%202026-01-31%20",
		f.viewerToken, "account-ledger-ok")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}

	if len(f.ledger.ledgerCalls) != 1 {
		t.Fatalf("ledger calls = %d, want 1", len(f.ledger.ledgerCalls))
	}
	req := f.ledger.ledgerCalls[0]
	if req.GetAccountId() != accountID || req.GetFromDate() != "2026-01-01" || req.GetToDate() != "2026-01-31" {
		t.Fatalf("unexpected ledger request: %+v", req)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw account ledger: %v", err)
	}
	assertJSONKeys(t, raw, []string{"entries", "opening_balance_minor", "closing_balance_minor", "currency"})

	var got struct {
		Entries []struct {
			JournalID           string `json:"journal_id"`
			JournalNumber       int64  `json:"journal_number"`
			PostingDate         string `json:"posting_date"`
			JournalDescription  string `json:"journal_description"`
			LineDescription     string `json:"line_description"`
			Side                string `json:"side"`
			AmountMinor         int64  `json:"amount_minor"`
			RunningBalanceMinor int64  `json:"running_balance_minor"`
		} `json:"entries"`
		OpeningBalanceMinor int64  `json:"opening_balance_minor"`
		ClosingBalanceMinor int64  `json:"closing_balance_minor"`
		Currency            string `json:"currency"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode account ledger: %v", err)
	}
	if got.OpeningBalanceMinor != resp.GetOpeningBalanceMinor() ||
		got.ClosingBalanceMinor != resp.GetClosingBalanceMinor() ||
		got.Currency != resp.GetCurrency() {
		t.Fatalf("unexpected account ledger totals: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), "9007199254740993") {
		t.Fatalf("large int64 was not encoded exactly: %s", rec.Body.String())
	}

	wantEntries := resp.GetEntries()
	if len(got.Entries) != len(wantEntries) {
		t.Fatalf("entries len = %d, want %d", len(got.Entries), len(wantEntries))
	}
	var entriesRaw []json.RawMessage
	if err := json.Unmarshal(raw["entries"], &entriesRaw); err != nil {
		t.Fatalf("decode raw entries: %v", err)
	}
	wantSides := []string{"debit", "credit"}
	for i, want := range wantEntries {
		var entryRaw map[string]json.RawMessage
		if err := json.Unmarshal(entriesRaw[i], &entryRaw); err != nil {
			t.Fatalf("decode raw entry %d: %v", i, err)
		}
		assertJSONKeys(t, entryRaw, []string{
			"journal_id", "journal_number", "posting_date", "journal_description",
			"line_description", "side", "amount_minor", "running_balance_minor",
		})

		entry := got.Entries[i]
		if entry.JournalID != want.GetJournalId() || entry.JournalNumber != want.GetJournalNumber() ||
			entry.PostingDate != want.GetPostingDate() || entry.JournalDescription != want.GetJournalDescription() ||
			entry.LineDescription != want.GetLineDescription() || entry.Side != wantSides[i] ||
			entry.AmountMinor != want.GetAmountMinor() || entry.RunningBalanceMinor != want.GetRunningBalanceMinor() {
			t.Fatalf("entry[%d] = %+v, want proto %+v", i, entry, want)
		}
	}
}

func TestAccountLedgerQueryCases(t *testing.T) {
	cases := []struct {
		name         string
		query        string
		wantFromDate string
		wantToDate   string
	}{
		{"no query", "", "", ""},
		{"blank values", "?from_date=%20&to_date=", "", ""},
		{"only from date", "?from_date=2026-01-01", "2026-01-01", ""},
		{"only to date", "?to_date=2026-12-31", "", "2026-12-31"},
		{"both dates", "?from_date=2026-01-01&to_date=2026-01-31", "2026-01-01", "2026-01-31"},
		{"equal dates", "?from_date=2026-01-15&to_date=2026-01-15", "2026-01-15", "2026-01-15"},
		{"trimmed dates", "?from_date=%202026-02-28%20&to_date=%202026-03-01%20", "2026-02-28", "2026-03-01"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newReportFixture(t)
			accountID := uuid.NewString()
			rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+accountID+"/ledger"+tc.query, f.accountantToken, "account-ledger-query")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			if len(f.ledger.ledgerCalls) != 1 {
				t.Fatalf("ledger calls = %d, want 1", len(f.ledger.ledgerCalls))
			}
			req := f.ledger.ledgerCalls[0]
			if req.GetAccountId() != accountID || req.GetFromDate() != tc.wantFromDate || req.GetToDate() != tc.wantToDate {
				t.Fatalf("request = (%q, %q, %q), want (%q, %q, %q)",
					req.GetAccountId(), req.GetFromDate(), req.GetToDate(),
					accountID, tc.wantFromDate, tc.wantToDate)
			}
		})
	}
}

func TestAccountLedgerInvalidQueriesAndIDs(t *testing.T) {
	accountID := uuid.NewString()
	invalidQueries := []string{
		"?from_date=bad",
		"?to_date=bad",
		"?from_date=2026-02-30",
		"?to_date=2026-13-01",
		"?from_date=15-03-2026",
		"?to_date=2026-3-1",
		"?from_date=2026-03-15T00:00:00Z&to_date=2026-03-15",
		"?from_date=2026-02-01&to_date=2026-01-31",
		"?from_date=2026-01-01&to_date=bad",
	}
	for _, query := range invalidQueries {
		t.Run("invalid query "+query, func(t *testing.T) {
			f := newReportFixture(t)
			rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+accountID+"/ledger"+query, f.viewerToken, "account-ledger-invalid-query")
			env := assertReportError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "account-ledger-invalid-query")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.ledgerCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.ledgerCalls))
			}
		})
	}

	invalidIDs := []string{"not-a-uuid", "123", "00000000-0000-0000-0000-000000000000", "550e8400-e29b-41d4-a716-44665544000"}
	for _, id := range invalidIDs {
		t.Run("invalid id "+id, func(t *testing.T) {
			f := newReportFixture(t)
			rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+id+"/ledger", f.viewerToken, "account-ledger-invalid-id")
			env := assertReportError(t, rec, http.StatusBadRequest, xerror.CodeBadRequest, "account-ledger-invalid-id")
			if len(env.Fields) != 0 {
				t.Fatalf("expected no fields, got %v", env.Fields)
			}
			if len(f.ledger.ledgerCalls) != 0 {
				t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.ledgerCalls))
			}
		})
	}
}

func TestAccountLedgerErrors(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   xerror.Code
		rawSecret  string
	}{
		{
			name:       "account not found maps to 404",
			err:        ledgerDomainError(codes.NotFound, "ACCOUNT_NOT_FOUND", "raw-account-secret"),
			wantStatus: http.StatusNotFound,
			wantCode:   xerror.CodeAccountNotFound,
			rawSecret:  "raw-account-secret",
		},
		{
			name:       "generic not found maps to 404",
			err:        ledgerDomainError(codes.NotFound, "NOT_FOUND", "raw-missing-secret"),
			wantStatus: http.StatusNotFound,
			wantCode:   xerror.CodeNotFound,
			rawSecret:  "raw-missing-secret",
		},
		{
			name:       "invalid argument maps to 400",
			err:        ledgerDomainError(codes.InvalidArgument, "INVALID_ARGUMENT", "raw-invalid-secret"),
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
			f := newReportFixture(t)
			f.ledger.ledgerErr = tc.err
			rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+uuid.NewString()+"/ledger", f.adminToken, "account-ledger-err")
			assertReportError(t, rec, tc.wantStatus, tc.wantCode, "account-ledger-err")
			if strings.Contains(rec.Body.String(), tc.rawSecret) || strings.Contains(rec.Body.String(), "raw-") {
				t.Fatalf("response leaked raw gRPC message: %s", rec.Body.String())
			}
		})
	}
}

func TestAccountLedgerEmptyEntriesAndUnauthenticated(t *testing.T) {
	t.Run("empty entries returns empty array", func(t *testing.T) {
		f := newReportFixture(t)
		f.ledger.ledgerResp = &ledgerv1.GetAccountLedgerResponse{Currency: "USD"}
		rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+uuid.NewString()+"/ledger", f.viewerToken, "account-ledger-empty")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		if strings.TrimSpace(rec.Body.String()) != `{"entries":[],"opening_balance_minor":0,"closing_balance_minor":0,"currency":"USD"}` {
			t.Fatalf("unexpected body: %s", rec.Body.String())
		}
	})

	t.Run("unauthenticated returns 401", func(t *testing.T) {
		f := newReportFixture(t)
		rec := doReportRequest(t, f.handler, http.MethodGet, "/v1/accounts/"+uuid.NewString()+"/ledger", "", "account-ledger-noauth")
		assertReportError(t, rec, http.StatusUnauthorized, xerror.CodeUnauthorized, "account-ledger-noauth")
		if len(f.ledger.ledgerCalls) != 0 {
			t.Fatalf("ledger unexpectedly called %d times", len(f.ledger.ledgerCalls))
		}
	})
}
