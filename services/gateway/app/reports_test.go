package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authtoken"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

type fakeAppReportsLedger struct {
	ledgerclient.API
	trialResp   *ledgerv1.GetTrialBalanceResponse
	trialErr    error
	trialCalls  []*ledgerv1.GetTrialBalanceRequest
	ledgerResp  *ledgerv1.GetAccountLedgerResponse
	ledgerErr   error
	ledgerCalls []*ledgerv1.GetAccountLedgerRequest
}

var _ ledgerclient.API = (*fakeAppReportsLedger)(nil)

func (f *fakeAppReportsLedger) GetTrialBalance(_ context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error) {
	f.trialCalls = append(f.trialCalls, req)
	if f.trialErr != nil {
		return nil, f.trialErr
	}
	if f.trialResp != nil {
		return f.trialResp, nil
	}
	return &ledgerv1.GetTrialBalanceResponse{}, nil
}

func (f *fakeAppReportsLedger) GetAccountLedger(_ context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error) {
	f.ledgerCalls = append(f.ledgerCalls, req)
	if f.ledgerErr != nil {
		return nil, f.ledgerErr
	}
	if f.ledgerResp != nil {
		return f.ledgerResp, nil
	}
	return &ledgerv1.GetAccountLedgerResponse{}, nil
}

type reportsAppFixture struct {
	app             *App
	ledger          *fakeAppReportsLedger
	admin           authstore.User
	accountant      authstore.User
	viewer          authstore.User
	adminToken      string
	accountantToken string
	viewerToken     string
}

func newReportsAppFixture(t *testing.T) *reportsAppFixture {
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

	ledger := &fakeAppReportsLedger{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(Config{}, store, signer, ledger, logger)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return &reportsAppFixture{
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

func TestTrialBalanceRouteWiringAndRBAC(t *testing.T) {
	f := newReportsAppFixture(t)
	handler := f.app.Handler()
	accountID := uuid.NewString()
	f.ledger.trialResp = &ledgerv1.GetTrialBalanceResponse{
		Rows: []*ledgerv1.TrialBalanceRow{
			{
				AccountId:    accountID,
				AccountCode:  "1000",
				AccountName:  "Cash",
				AccountType:  ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
				DebitMinor:   9007199254740993,
				CreditMinor:  0,
				BalanceMinor: 9007199254740993,
			},
		},
		TotalDebitMinor:  9007199254740993,
		TotalCreditMinor: 0,
		Currency:         "USD",
	}

	rec := doJSONRequest(t, handler, http.MethodGet, "/v1/reports/trial-balance", "", "", "trial-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("trial balance without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "trial-noauth" {
		t.Fatalf("unexpected unauthenticated envelope: %+v", body)
	}

	for _, tc := range []struct {
		name  string
		token string
	}{
		{"admin", f.adminToken},
		{"accountant", f.accountantToken},
		{"viewer", f.viewerToken},
	} {
		t.Run("allowed for "+tc.name, func(t *testing.T) {
			rec := doJSONRequest(t, handler, http.MethodGet, "/v1/reports/trial-balance?as_of_date=2026-03-15", "", tc.token, "trial-"+tc.name)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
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
			if len(got.Rows) != 1 || got.Rows[0].AccountID != accountID ||
				got.Rows[0].AccountType != "asset" || got.Rows[0].DebitMinor != 9007199254740993 ||
				got.TotalDebitMinor != 9007199254740993 || got.Currency != "USD" {
				t.Fatalf("unexpected trial balance response: %+v", got)
			}
			if !strings.Contains(rec.Body.String(), "9007199254740993") {
				t.Fatalf("large int64 was not encoded exactly: %s", rec.Body.String())
			}
		})
	}
	if len(f.ledger.trialCalls) != 3 {
		t.Fatalf("trial calls = %d, want 3", len(f.ledger.trialCalls))
	}
	for i, req := range f.ledger.trialCalls {
		if req.GetAsOfDate() != "2026-03-15" {
			t.Fatalf("call[%d] as_of_date = %q, want 2026-03-15", i, req.GetAsOfDate())
		}
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/reports/trial-balance?as_of_date=bad", "", f.viewerToken, "trial-bad-date")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("trial balance invalid date status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
}

func TestAccountLedgerRouteWiringAndRBAC(t *testing.T) {
	f := newReportsAppFixture(t)
	handler := f.app.Handler()
	accountID := uuid.NewString()
	journalID := uuid.NewString()
	f.ledger.ledgerResp = &ledgerv1.GetAccountLedgerResponse{
		Entries: []*ledgerv1.AccountLedgerEntry{
			{
				JournalId:           journalID,
				JournalNumber:       42,
				PostingDate:         "2026-03-15",
				JournalDescription:  "Opening entry",
				LineDescription:     "Cash",
				Side:                ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
				AmountMinor:         9007199254740993,
				RunningBalanceMinor: 9007199254740993,
			},
		},
		OpeningBalanceMinor: 0,
		ClosingBalanceMinor: 9007199254740993,
		Currency:            "USD",
	}

	rec := doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/"+accountID+"/ledger", "", "", "ledger-noauth")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("account ledger without token status = %d, want 401: %s", rec.Code, rec.Body.String())
	}
	body := decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusUnauthorized || body.RequestID != "ledger-noauth" {
		t.Fatalf("unexpected unauthenticated envelope: %+v", body)
	}

	for _, tc := range []struct {
		name  string
		token string
	}{
		{"admin", f.adminToken},
		{"accountant", f.accountantToken},
		{"viewer", f.viewerToken},
	} {
		t.Run("allowed for "+tc.name, func(t *testing.T) {
			rec := doJSONRequest(t, handler, http.MethodGet,
				"/v1/accounts/"+accountID+"/ledger?from_date=2026-01-01&to_date=2026-01-31",
				"", tc.token, "ledger-"+tc.name)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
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
			if len(got.Entries) != 1 || got.Entries[0].JournalID != journalID ||
				got.Entries[0].Side != "debit" || got.Entries[0].AmountMinor != 9007199254740993 ||
				got.ClosingBalanceMinor != 9007199254740993 || got.Currency != "USD" {
				t.Fatalf("unexpected account ledger response: %+v", got)
			}
		})
	}
	if len(f.ledger.ledgerCalls) != 3 {
		t.Fatalf("ledger calls = %d, want 3", len(f.ledger.ledgerCalls))
	}
	for i, req := range f.ledger.ledgerCalls {
		if req.GetAccountId() != accountID || req.GetFromDate() != "2026-01-01" || req.GetToDate() != "2026-01-31" {
			t.Fatalf("call[%d] unexpected request: %+v", i, req)
		}
	}

	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/not-a-uuid/ledger", "", f.viewerToken, "ledger-bad-id")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("account ledger invalid id status = %d, want 400: %s", rec.Code, rec.Body.String())
	}
	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/"+accountID+"/ledger?from_date=2026-02-01&to_date=2026-01-31", "", f.viewerToken, "ledger-bad-range")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("account ledger invalid range status = %d, want 400: %s", rec.Code, rec.Body.String())
	}

	f.ledger.ledgerErr = ledgerDetailError(codes.NotFound, "ACCOUNT_NOT_FOUND")
	rec = doJSONRequest(t, handler, http.MethodGet, "/v1/accounts/"+accountID+"/ledger", "", f.viewerToken, "ledger-missing")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("account ledger missing status = %d, want 404: %s", rec.Code, rec.Body.String())
	}
	body = decodeEnvelope(t, rec)
	if body.Success || body.Code != http.StatusNotFound ||
		body.Message != xerror.Message(xerror.CodeAccountNotFound) ||
		strings.Contains(rec.Body.String(), "raw-ledger-internal-detail") {
		t.Fatalf("unexpected account not found envelope: %+v body=%s", body, rec.Body.String())
	}
}
