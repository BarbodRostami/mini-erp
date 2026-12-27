// Package periodcontroller نقاط انتهایی HTTP مدیریت قفل دوره‌های مالی gateway
// را ارائه می‌کند.
package periodcontroller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
)

const (
	maxBodyBytes        = 1 << 20
	periodLayout        = "2006-01"
	periodValidationTag = "validperiod"
)

// Ledger زیرمجموعه‌ای از ledgerclient.API است که کنترلر قفل دوره به آن نیاز دارد.
type Ledger interface {
	LockPeriod(ctx context.Context, req *ledgerv1.LockPeriodRequest) (*ledgerv1.LockPeriodResponse, error)
	ListPeriodLocks(ctx context.Context, req *ledgerv1.ListPeriodLocksRequest) (*ledgerv1.ListPeriodLocksResponse, error)
}

var _ Ledger = (ledgerclient.API)(nil)

// Handler نقاط انتهایی HTTP قفل دوره‌های مالی را سرو می‌کند.
type Handler struct {
	ledger   Ledger
	validate *validator.Validate
}

// New یک Handler قفل دوره با کلاینت ledger داده‌شده می‌سازد.
func New(ledger Ledger) *Handler {
	validate := xerror.NewValidator()
	if err := validate.RegisterValidation(periodValidationTag, validatePeriod); err != nil {
		panic(fmt.Sprintf("periodcontroller: register %s validation: %v", periodValidationTag, err))
	}
	return &Handler{
		ledger:   ledger,
		validate: validate,
	}
}

type lockPeriodRequest struct {
	Period string `json:"period" validate:"required,validperiod"`
}

type periodLockResponse struct {
	Period   string `json:"period"`
	LockedAt string `json:"locked_at"`
}

type listPeriodLocksResponse struct {
	Items []periodLockResponse `json:"items"`
}

// Lock درخواست POST /v1/period-locks را مدیریت می‌کند، دوره ماهانه را trim و
// اعتبارسنجی می‌کند و قفل ایجادشده را با وضعیت 200 برمی‌گرداند. شناسه کاربر
// احراز هویت‌شده به‌عنوان actor در metadata به ledger ارسال می‌شود.
func (h *Handler) Lock(w http.ResponseWriter, r *http.Request) {
	var req lockPeriodRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	req.Period = strings.TrimSpace(req.Period)
	if err := h.validate.Struct(req); err != nil {
		xerror.Write(w, r, xerror.FromValidation(err))
		return
	}

	actorCtx, ok := actorContext(r)
	if !ok {
		xerror.Write(w, r, xerror.Unauthorized())
		return
	}

	resp, err := h.ledger.LockPeriod(actorCtx, &ledgerv1.LockPeriodRequest{Period: req.Period})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	writeJSON(w, r, http.StatusOK, newPeriodLockResponse(resp.GetLock()))
}

// List درخواست GET /v1/period-locks را مدیریت می‌کند و دوره‌های قفل‌شده را
// برمی‌گرداند.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	resp, err := h.ledger.ListPeriodLocks(r.Context(), &ledgerv1.ListPeriodLocksRequest{})
	if err != nil {
		xerror.Write(w, r, xerror.FromLedgerError(err))
		return
	}

	locks := resp.GetLocks()
	items := make([]periodLockResponse, 0, len(locks))
	for _, lock := range locks {
		items = append(items, newPeriodLockResponse(lock))
	}
	writeJSON(w, r, http.StatusOK, listPeriodLocksResponse{Items: items})
}

func validatePeriod(fl validator.FieldLevel) bool {
	return isValidPeriod(fl.Field().String())
}

func isValidPeriod(value string) bool {
	if len(value) != len(periodLayout) {
		return false
	}
	parsed, err := time.Parse(periodLayout, value)
	if err != nil {
		return false
	}
	return parsed.Format(periodLayout) == value
}

func actorContext(r *http.Request) (context.Context, bool) {
	user, ok := middlewares.UserFromContext(r.Context())
	if !ok || user.ID == uuid.Nil {
		return nil, false
	}
	return ledgerclient.WithActor(r.Context(), user.ID.String()), true
}

func newPeriodLockResponse(lock *ledgerv1.PeriodLock) periodLockResponse {
	if lock == nil {
		return periodLockResponse{}
	}
	return periodLockResponse{
		Period:   lock.GetPeriod(),
		LockedAt: formatTimestamp(lock.GetLockedAt()),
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
