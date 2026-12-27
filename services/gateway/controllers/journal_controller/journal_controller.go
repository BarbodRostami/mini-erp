// Package journalcontroller نقاط انتهایی HTTP اسناد حسابداری gateway را ارائه
// می‌کند.
package journalcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const (
	maxBodyBytes            = 1 << 20
	defaultListLimit        = 50
	maxListLimit            = 100
	maxIdempotencyKeyLength = 128
	dateLayout              = "2006-01-02"
	dateValidationTag       = "validdate"
)

// Ledger زیرمجموعه‌ای از ledgerclient.API است که کنترلر اسناد به آن نیاز دارد.
type Ledger interface {
	PostJournal(ctx context.Context, req *ledgerv1.PostJournalRequest) (*ledgerv1.PostJournalResponse, error)
	ReverseJournal(ctx context.Context, req *ledgerv1.ReverseJournalRequest) (*ledgerv1.ReverseJournalResponse, error)
	GetJournal(ctx context.Context, req *ledgerv1.GetJournalRequest) (*ledgerv1.GetJournalResponse, error)
	ListJournals(ctx context.Context, req *ledgerv1.ListJournalsRequest) (*ledgerv1.ListJournalsResponse, error)
}

var _ Ledger = (ledgerclient.API)(nil)

// Handler نقاط انتهایی HTTP اسناد حسابداری را سرو می‌کند.
type Handler struct {
	ledger   Ledger
	validate *validator.Validate
}

// New یک Handler اسناد با کلاینت ledger داده‌شده می‌سازد.
func New(ledger Ledger) *Handler {
	validate := xerror.NewValidator()
	if err := validate.RegisterValidation(dateValidationTag, validateDate); err != nil {
		panic(fmt.Sprintf("journalcontroller: register %s validation: %v", dateValidationTag, err))
	}
	return &Handler{
		ledger:   ledger,
		validate: validate,
	}
}

type postJournalRequest struct {
	PostingDate string               `json:"posting_date" validate:"required,validdate"`
	Description string               `json:"description" validate:"max=512"`
	Currency    string               `json:"currency" validate:"required,len=3"`
	Lines       []postJournalLineReq `json:"lines" validate:"required,min=2,max=100,dive"`
}

type postJournalLineReq struct {
	AccountID   string `json:"account_id" validate:"required"`
	Side        string `json:"side" validate:"required,oneof=debit credit"`
	AmountMinor int64  `json:"amount_minor" validate:"required,gt=0"`
	Description string `json:"description" validate:"max=256"`
}

type reverseJournalRequest struct {
	PostingDate string `json:"posting_date" validate:"required,validdate"`
	Description string `json:"description" validate:"max=512"`
}

type journalResponse struct {
	ID               string                `json:"id"`
	Number           int64                 `json:"number"`
	PostingDate      string                `json:"posting_date"`
	Description      string                `json:"description"`
	Currency         string                `json:"currency"`
	TotalDebitMinor  int64                 `json:"total_debit_minor"`
	TotalCreditMinor int64                 `json:"total_credit_minor"`
	IdempotencyKey   string                `json:"idempotency_key"`
	ReversalOfID     string                `json:"reversal_of_id"`
	CreatedAt        string                `json:"created_at"`
	Lines            []journalLineResponse `json:"lines"`
}

type journalLineResponse struct {
	ID          string `json:"id"`
	AccountID   string `json:"account_id"`
	Side        string `json:"side"`
	AmountMinor int64  `json:"amount_minor"`
	Description string `json:"description"`
	LineNo      int32  `json:"line_no"`
}

type postJournalResponse struct {
	Journal          journalResponse `json:"journal"`
	IdempotentReplay bool            `json:"idempotent_replay"`
}

type listJournalsResponse struct {
	Items []journalResponse `json:"items"`
}

var journalSidesToProto = map[string]ledgerv1.EntrySide{
	"debit":  ledgerv1.EntrySide_ENTRY_SIDE_DEBIT,
	"credit": ledgerv1.EntrySide_ENTRY_SIDE_CREDIT,
}

var journalSidesFromProto = map[ledgerv1.EntrySide]string{
	ledgerv1.EntrySide_ENTRY_SIDE_DEBIT:  "debit",
	ledgerv1.EntrySide_ENTRY_SIDE_CREDIT: "credit",
}

// Create درخواست POST /v1/journals را مدیریت می‌کند، ورودی را trim و
// اعتبارسنجی می‌کند، هدر Idempotency-Key را به فیلد idempotency_key درخواست
// gRPC نگاشت می‌کند و سند ثبت‌شده را با وضعیت 201 برمی‌گرداند. شناسه کاربر
// احراز هویت‌شده به‌عنوان actor در metadata به ledger ارسال می‌شود.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req postJournalRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	normalizePostJournalRequest(&req)
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if utf8.RuneCountInString(idempotencyKey) > maxIdempotencyKeyLength {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	actorCtx, ok := actorContext(r)
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	lines := make([]*ledgerv1.PostJournalLineInput, 0, len(req.Lines))
	for _, line := range req.Lines {
		lines = append(lines, &ledgerv1.PostJournalLineInput{
			AccountId:   line.AccountID,
			Side:        journalSidesToProto[line.Side],
			AmountMinor: line.AmountMinor,
			Description: line.Description,
		})
	}

	resp, err := h.ledger.PostJournal(actorCtx, &ledgerv1.PostJournalRequest{
		PostingDate:    req.PostingDate,
		Description:    req.Description,
		Currency:       req.Currency,
		Lines:          lines,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusCreated, postJournalResponse{
		Journal:          newJournalResponse(resp.GetJournal()),
		IdempotentReplay: resp.GetIdempotentReplay(),
	})
}

// Reverse درخواست POST /v1/journals/{id}/reverse را مدیریت می‌کند، شناسه سند و
// ورودی را اعتبارسنجی می‌کند، هدر Idempotency-Key را به فیلد idempotency_key
// درخواست gRPC نگاشت می‌کند و سند برگشتی را با وضعیت 201 برمی‌گرداند. شناسه
// کاربر احراز هویت‌شده به‌عنوان actor در metadata به ledger ارسال می‌شود.
func (h *Handler) Reverse(w http.ResponseWriter, r *http.Request) {
	id, ok := parseJournalID(w, r)
	if !ok {
		return
	}

	var req reverseJournalRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	normalizeReverseJournalRequest(&req)
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if utf8.RuneCountInString(idempotencyKey) > maxIdempotencyKeyLength {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	actorCtx, ok := actorContext(r)
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	resp, err := h.ledger.ReverseJournal(actorCtx, &ledgerv1.ReverseJournalRequest{
		JournalId:      id.String(),
		PostingDate:    req.PostingDate,
		Description:    req.Description,
		IdempotencyKey: idempotencyKey,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusCreated, postJournalResponse{
		Journal:          newJournalResponse(resp.GetJournal()),
		IdempotentReplay: resp.GetIdempotentReplay(),
	})
}

// Get درخواست GET /v1/journals/{id} را مدیریت می‌کند و سند را با شناسه معتبر
// UUID برمی‌گرداند.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseJournalID(w, r)
	if !ok {
		return
	}

	resp, err := h.ledger.GetJournal(r.Context(), &ledgerv1.GetJournalRequest{Id: id.String()})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusOK, newJournalResponse(resp.GetJournal()))
}

// List درخواست GET /v1/journals را مدیریت می‌کند و اسناد را با صفحه‌بندی
// limit/offset و فیلتر بازه تاریخ برمی‌گرداند.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset, fromDate, toDate, ok := parseListQuery(r)
	if !ok {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	resp, err := h.ledger.ListJournals(r.Context(), &ledgerv1.ListJournalsRequest{
		Limit:    int32(limit),
		Offset:   int32(offset),
		FromDate: fromDate,
		ToDate:   toDate,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	journals := resp.GetJournals()
	items := make([]journalResponse, 0, len(journals))
	for _, journal := range journals {
		items = append(items, newJournalResponse(journal))
	}
	writeJSON(w, r, http.StatusOK, listJournalsResponse{Items: items})
}

func normalizePostJournalRequest(req *postJournalRequest) {
	req.PostingDate = strings.TrimSpace(req.PostingDate)
	req.Description = strings.TrimSpace(req.Description)
	req.Currency = strings.ToUpper(strings.TrimSpace(req.Currency))
	for i := range req.Lines {
		req.Lines[i].AccountID = strings.TrimSpace(req.Lines[i].AccountID)
		req.Lines[i].Side = strings.TrimSpace(req.Lines[i].Side)
		req.Lines[i].Description = strings.TrimSpace(req.Lines[i].Description)
	}
}

func normalizeReverseJournalRequest(req *reverseJournalRequest) {
	req.PostingDate = strings.TrimSpace(req.PostingDate)
	req.Description = strings.TrimSpace(req.Description)
}

func validateDate(fl validator.FieldLevel) bool {
	return isValidDate(fl.Field().String())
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

func actorContext(r *http.Request) (context.Context, bool) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok || user.ID == uuid.Nil {
		return nil, false
	}
	return ledgerclient.WithActor(r.Context(), user.ID.String()), true
}

func parseJournalID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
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

func parseListQuery(r *http.Request) (limit, offset int, fromDate, toDate string, ok bool) {
	limit = defaultListLimit
	offset = 0

	query := r.URL.Query()
	if raw := query.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, "", "", false
		}
		limit = value
	}
	if raw := query.Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, "", "", false
		}
		offset = value
	}
	fromDate = strings.TrimSpace(query.Get("from_date"))
	if fromDate != "" && !isValidDate(fromDate) {
		return 0, 0, "", "", false
	}
	toDate = strings.TrimSpace(query.Get("to_date"))
	if toDate != "" && !isValidDate(toDate) {
		return 0, 0, "", "", false
	}

	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset, fromDate, toDate, true
}

func newJournalResponse(journal *ledgerv1.Journal) journalResponse {
	if journal == nil {
		return journalResponse{Lines: []journalLineResponse{}}
	}
	lines := journal.GetLines()
	items := make([]journalLineResponse, 0, len(lines))
	for _, line := range lines {
		items = append(items, newJournalLineResponse(line))
	}
	return journalResponse{
		ID:               journal.GetId(),
		Number:           journal.GetNumber(),
		PostingDate:      journal.GetPostingDate(),
		Description:      journal.GetDescription(),
		Currency:         journal.GetCurrency(),
		TotalDebitMinor:  journal.GetTotalDebitMinor(),
		TotalCreditMinor: journal.GetTotalCreditMinor(),
		IdempotencyKey:   journal.GetIdempotencyKey(),
		ReversalOfID:     journal.GetReversalOfId(),
		CreatedAt:        formatTimestamp(journal.GetCreatedAt()),
		Lines:            items,
	}
}

func newJournalLineResponse(line *ledgerv1.JournalLine) journalLineResponse {
	if line == nil {
		return journalLineResponse{}
	}
	return journalLineResponse{
		ID:          line.GetId(),
		AccountID:   line.GetAccountId(),
		Side:        journalSidesFromProto[line.GetSide()],
		AmountMinor: line.GetAmountMinor(),
		Description: line.GetDescription(),
		LineNo:      line.GetLineNo(),
	}
}

func formatTimestamp(ts *timestamppb.Timestamp) string {
	var t time.Time
	if ts != nil {
		t = ts.AsTime()
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(dst); err != nil {
		xerror.Write(w, r, xerror.BadRequest())
		return false
	}
	return true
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
