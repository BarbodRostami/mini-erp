// Package reportcontroller نقاط انتهایی HTTP گزارش‌های مالی gateway را ارائه
// می‌کند.
package reportcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const dateLayout = "2006-01-02"

// Ledger زیرمجموعه‌ای از ledgerclient.API است که کنترلر گزارش‌ها به آن نیاز دارد.
type Ledger interface {
	GetTrialBalance(ctx context.Context, req *ledgerv1.GetTrialBalanceRequest) (*ledgerv1.GetTrialBalanceResponse, error)
	GetAccountLedger(ctx context.Context, req *ledgerv1.GetAccountLedgerRequest) (*ledgerv1.GetAccountLedgerResponse, error)
}

var _ Ledger = (ledgerclient.API)(nil)

// Handler نقاط انتهایی HTTP گزارش‌های مالی را سرو می‌کند.
type Handler struct {
	ledger Ledger
}

// New یک Handler گزارش‌ها با کلاینت ledger داده‌شده می‌سازد.
func New(ledger Ledger) *Handler {
	return &Handler{ledger: ledger}
}

type trialBalanceRowResponse struct {
	AccountID    string `json:"account_id"`
	AccountCode  string `json:"account_code"`
	AccountName  string `json:"account_name"`
	AccountType  string `json:"account_type"`
	DebitMinor   int64  `json:"debit_minor"`
	CreditMinor  int64  `json:"credit_minor"`
	BalanceMinor int64  `json:"balance_minor"`
}

type trialBalanceResponse struct {
	Rows             []trialBalanceRowResponse `json:"rows"`
	TotalDebitMinor  int64                     `json:"total_debit_minor"`
	TotalCreditMinor int64                     `json:"total_credit_minor"`
	Currency         string                    `json:"currency"`
}

type accountLedgerEntryResponse struct {
	JournalID           string `json:"journal_id"`
	JournalNumber       int64  `json:"journal_number"`
	PostingDate         string `json:"posting_date"`
	JournalDescription  string `json:"journal_description"`
	LineDescription     string `json:"line_description"`
	Side                string `json:"side"`
	AmountMinor         int64  `json:"amount_minor"`
	RunningBalanceMinor int64  `json:"running_balance_minor"`
}

type accountLedgerResponse struct {
	Entries             []accountLedgerEntryResponse `json:"entries"`
	OpeningBalanceMinor int64                        `json:"opening_balance_minor"`
	ClosingBalanceMinor int64                        `json:"closing_balance_minor"`
	Currency            string                       `json:"currency"`
}

var accountTypesFromProto = map[ledgerv1.AccountType]string{
	ledgerv1.AccountType_ACCOUNT_TYPE_ASSET:     "asset",
	ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY: "liability",
	ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY:    "equity",
	ledgerv1.AccountType_ACCOUNT_TYPE_INCOME:    "income",
	ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE:   "expense",
}

var entrySidesFromProto = map[ledgerv1.EntrySide]string{
	ledgerv1.EntrySide_ENTRY_SIDE_DEBIT:  "debit",
	ledgerv1.EntrySide_ENTRY_SIDE_CREDIT: "credit",
}

// GetTrialBalance درخواست GET /v1/reports/trial-balance را مدیریت می‌کند و
// گزارش تراز آزمایشی را با فیلتر اختیاری as_of_date برمی‌گرداند.
func (h *Handler) GetTrialBalance(w http.ResponseWriter, r *http.Request) {
	asOfDate := strings.TrimSpace(r.URL.Query().Get("as_of_date"))
	if asOfDate != "" && !isValidDate(asOfDate) {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	resp, err := h.ledger.GetTrialBalance(r.Context(), &ledgerv1.GetTrialBalanceRequest{AsOfDate: asOfDate})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	rows := resp.GetRows()
	items := make([]trialBalanceRowResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, newTrialBalanceRowResponse(row))
	}
	writeJSON(w, r, http.StatusOK, trialBalanceResponse{
		Rows:             items,
		TotalDebitMinor:  resp.GetTotalDebitMinor(),
		TotalCreditMinor: resp.GetTotalCreditMinor(),
		Currency:         resp.GetCurrency(),
	})
}

// GetAccountLedger درخواست GET /v1/accounts/{id}/ledger را مدیریت می‌کند و دفتر
// کل حساب را با فیلترهای اختیاری from_date/to_date برمی‌گرداند.
func (h *Handler) GetAccountLedger(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAccountID(w, r)
	if !ok {
		return
	}

	fromDate, toDate, ok := parseLedgerQuery(r)
	if !ok {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	resp, err := h.ledger.GetAccountLedger(r.Context(), &ledgerv1.GetAccountLedgerRequest{
		AccountId: id.String(),
		FromDate:  fromDate,
		ToDate:    toDate,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	entries := resp.GetEntries()
	items := make([]accountLedgerEntryResponse, 0, len(entries))
	for _, entry := range entries {
		items = append(items, newAccountLedgerEntryResponse(entry))
	}
	writeJSON(w, r, http.StatusOK, accountLedgerResponse{
		Entries:             items,
		OpeningBalanceMinor: resp.GetOpeningBalanceMinor(),
		ClosingBalanceMinor: resp.GetClosingBalanceMinor(),
		Currency:            resp.GetCurrency(),
	})
}

func parseAccountID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	rawID := chi.URLParam(r, "id")
	if rawID == "" {
		rawID = r.PathValue("id")
	}
	id, err := uuid.Parse(rawID)
	if err != nil || id == uuid.Nil {
		xerror.Write(w, r, xerror.BadRequest())
		return uuid.Nil, false
	}
	return id, true
}

func parseLedgerQuery(r *http.Request) (fromDate, toDate string, ok bool) {
	query := r.URL.Query()
	fromDate = strings.TrimSpace(query.Get("from_date"))
	toDate = strings.TrimSpace(query.Get("to_date"))
	if fromDate != "" && !isValidDate(fromDate) {
		return "", "", false
	}
	if toDate != "" && !isValidDate(toDate) {
		return "", "", false
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		return "", "", false
	}
	return fromDate, toDate, true
}

func isValidDate(value string) bool {
	if len(value) != len(dateLayout) {
		return false
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil {
		return false
	}
	return parsed.Format(dateLayout) == value
}

func newTrialBalanceRowResponse(row *ledgerv1.TrialBalanceRow) trialBalanceRowResponse {
	if row == nil {
		return trialBalanceRowResponse{}
	}
	return trialBalanceRowResponse{
		AccountID:    row.GetAccountId(),
		AccountCode:  row.GetAccountCode(),
		AccountName:  row.GetAccountName(),
		AccountType:  accountTypesFromProto[row.GetAccountType()],
		DebitMinor:   row.GetDebitMinor(),
		CreditMinor:  row.GetCreditMinor(),
		BalanceMinor: row.GetBalanceMinor(),
	}
}

func newAccountLedgerEntryResponse(entry *ledgerv1.AccountLedgerEntry) accountLedgerEntryResponse {
	if entry == nil {
		return accountLedgerEntryResponse{}
	}
	return accountLedgerEntryResponse{
		JournalID:           entry.GetJournalId(),
		JournalNumber:       entry.GetJournalNumber(),
		PostingDate:         entry.GetPostingDate(),
		JournalDescription:  entry.GetJournalDescription(),
		LineDescription:     entry.GetLineDescription(),
		Side:                entrySidesFromProto[entry.GetSide()],
		AmountMinor:         entry.GetAmountMinor(),
		RunningBalanceMinor: entry.GetRunningBalanceMinor(),
	}
}

func writeJSON(w http.ResponseWriter, r *http.Request, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		xerror.Write(w, r, xerror.Internal(err))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
