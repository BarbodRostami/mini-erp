// Package accountcontroller نقاط انتهایی HTTP مدیریت حساب‌های حسابداری gateway
// را ارائه می‌کند.
package accountcontroller

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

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
	maxBodyBytes     = 1 << 20
	defaultListLimit = 50
	maxListLimit     = 100
)

// Ledger زیرمجموعه‌ای از ledgerclient.API است که کنترلر حساب‌ها به آن نیاز دارد.
type Ledger interface {
	CreateAccount(ctx context.Context, req *ledgerv1.CreateAccountRequest) (*ledgerv1.CreateAccountResponse, error)
	GetAccount(ctx context.Context, req *ledgerv1.GetAccountRequest) (*ledgerv1.GetAccountResponse, error)
	ListAccounts(ctx context.Context, req *ledgerv1.ListAccountsRequest) (*ledgerv1.ListAccountsResponse, error)
	DeactivateAccount(ctx context.Context, req *ledgerv1.DeactivateAccountRequest) (*ledgerv1.DeactivateAccountResponse, error)
}

var _ Ledger = (ledgerclient.API)(nil)

// Handler نقاط انتهایی HTTP حساب‌ها را سرو می‌کند.
type Handler struct {
	ledger   Ledger
	validate *validator.Validate
}

// New یک Handler حساب‌ها با کلاینت ledger داده‌شده می‌سازد.
func New(ledger Ledger) *Handler {
	return &Handler{
		ledger:   ledger,
		validate: xerror.NewValidator(),
	}
}

type createAccountRequest struct {
	Code string `json:"code" validate:"required,max=32"`
	Name string `json:"name" validate:"required,max=128"`
	Type string `json:"type" validate:"required,oneof=asset liability equity income expense"`
}

type accountResponse struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	IsActive  bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type listAccountsResponse struct {
	Items []accountResponse `json:"items"`
}

var accountTypesToProto = map[string]ledgerv1.AccountType{
	"asset":     ledgerv1.AccountType_ACCOUNT_TYPE_ASSET,
	"liability": ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY,
	"equity":    ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY,
	"income":    ledgerv1.AccountType_ACCOUNT_TYPE_INCOME,
	"expense":   ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE,
}

var accountTypesFromProto = map[ledgerv1.AccountType]string{
	ledgerv1.AccountType_ACCOUNT_TYPE_ASSET:     "asset",
	ledgerv1.AccountType_ACCOUNT_TYPE_LIABILITY: "liability",
	ledgerv1.AccountType_ACCOUNT_TYPE_EQUITY:    "equity",
	ledgerv1.AccountType_ACCOUNT_TYPE_INCOME:    "income",
	ledgerv1.AccountType_ACCOUNT_TYPE_EXPENSE:   "expense",
}

// List درخواست GET /v1/accounts را مدیریت می‌کند و حساب‌ها را با صفحه‌بندی
// limit/offset و فیلتر include_inactive برمی‌گرداند.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	limit, offset, includeInactive, ok := parseListQuery(r)
	if !ok {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	resp, err := h.ledger.ListAccounts(r.Context(), &ledgerv1.ListAccountsRequest{
		Limit:           int32(limit),
		Offset:          int32(offset),
		IncludeInactive: includeInactive,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	accounts := resp.GetAccounts()
	items := make([]accountResponse, 0, len(accounts))
	for _, account := range accounts {
		items = append(items, newAccountResponse(account))
	}
	writeJSON(w, r, http.StatusOK, listAccountsResponse{Items: items})
}

// Get درخواست GET /v1/accounts/{id} را مدیریت می‌کند و حساب را با شناسه
// معتبر UUID برمی‌گرداند.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAccountID(w, r)
	if !ok {
		return
	}

	resp, err := h.ledger.GetAccount(r.Context(), &ledgerv1.GetAccountRequest{Id: id.String()})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusOK, newAccountResponse(resp.GetAccount()))
}

// Create درخواست POST /v1/accounts را مدیریت می‌کند، فیلدهای ورودی را trim و
// اعتبارسنجی می‌کند و حساب جدید را با وضعیت 201 برمی‌گرداند. شناسه کاربر
// احراز هویت‌شده به‌عنوان actor در metadata به ledger ارسال می‌شود.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req createAccountRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	req.Type = strings.TrimSpace(req.Type)
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	accountType, ok := accountTypesToProto[req.Type]
	if !ok {
		xerror.Write(w, r, xerror.BadRequest())
		return
	}

	actorCtx, ok := actorContext(r)
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	resp, err := h.ledger.CreateAccount(actorCtx, &ledgerv1.CreateAccountRequest{
		Code: req.Code,
		Name: req.Name,
		Type: accountType,
	})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusCreated, newAccountResponse(resp.GetAccount()))
}

// Deactivate درخواست POST /v1/accounts/{id}/deactivate را مدیریت می‌کند و حساب
// را غیرفعال می‌کند. شناسه کاربر احراز هویت‌شده به‌عنوان actor در metadata به
// ledger ارسال می‌شود.
func (h *Handler) Deactivate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAccountID(w, r)
	if !ok {
		return
	}

	actorCtx, ok := actorContext(r)
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	resp, err := h.ledger.DeactivateAccount(actorCtx, &ledgerv1.DeactivateAccountRequest{Id: id.String()})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusOK, newAccountResponse(resp.GetAccount()))
}

func actorContext(r *http.Request) (context.Context, bool) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok || user.ID == uuid.Nil {
		return nil, false
	}
	return ledgerclient.WithActor(r.Context(), user.ID.String()), true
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

func parseListQuery(r *http.Request) (limit, offset int, includeInactive, ok bool) {
	limit = defaultListLimit
	offset = 0

	query := r.URL.Query()
	if raw := query.Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, false, false
		}
		limit = value
	}
	if raw := query.Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return 0, 0, false, false
		}
		offset = value
	}
	if raw := query.Get("include_inactive"); raw != "" {
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return 0, 0, false, false
		}
		includeInactive = value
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
	return limit, offset, includeInactive, true
}

func newAccountResponse(account *ledgerv1.Account) accountResponse {
	if account == nil {
		return accountResponse{}
	}
	return accountResponse{
		ID:        account.GetId(),
		Code:      account.GetCode(),
		Name:      account.GetName(),
		Type:      accountTypesFromProto[account.GetType()],
		IsActive:  account.GetIsActive(),
		CreatedAt: formatTimestamp(account.GetCreatedAt()),
		UpdatedAt: formatTimestamp(account.GetUpdatedAt()),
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
