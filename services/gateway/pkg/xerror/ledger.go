package xerror

import (
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// ledgerErrorDomain مقدار Domain در ErrorInfo خطاهای سرویس ledger است.
const ledgerErrorDomain = "ledger"

// ledgerReasonCodes نگاشت Reasonهای پایدار دامنه ledger به کدهای کاتالوگ را
// نگه می‌دارد.
var ledgerReasonCodes = map[string]Code{
	"ACCOUNT_CODE_EXISTS":      CodeAccountCodeExists,
	"ACCOUNT_NOT_FOUND":        CodeAccountNotFound,
	"ACCOUNT_INACTIVE":         CodeAccountInactive,
	"PERIOD_LOCKED":            CodePeriodLocked,
	"UNBALANCED_JOURNAL":       CodeUnbalancedJournal,
	"JOURNAL_ALREADY_REVERSED": CodeJournalAlreadyReversed,
	"CANNOT_REVERSE_REVERSAL":  CodeCannotReverseReversal,
	"INVALID_CURRENCY":         CodeInvalidCurrency,
	"IDEMPOTENCY_KEY_CONFLICT": CodeIdempotencyKeyConflict,
}

// FromLedgerError خطای gRPC سرویس ledger را به یک *Error از کاتالوگ xerror
// نگاشت می‌کند. اگر خطا ErrorInfo با Domain "ledger" و Reason شناخته‌شده داشته
// باشد، کد متناظر Reason برگردانده می‌شود؛ در غیر این صورت کد gRPC مبنای نگاشت
// است. برای err برابر nil مقدار nil برمی‌گردد. پیام خام gRPC هرگز در پیام
// کاربر قرار نمی‌گیرد و علت اصلی فقط برای لاگ در cause نگه داشته می‌شود.
func FromLedgerError(err error) *Error {
	if err == nil {
		return nil
	}

	st, _ := status.FromError(err)
	if code, ok := ledgerReasonCode(st); ok {
		return withCause(code, err)
	}
	if code, ok := ledgerFallbackCode(st.Code()); ok {
		return withCause(code, err)
	}
	return Internal(err)
}

func withCause(code Code, cause error) *Error {
	e := New(code)
	e.cause = cause
	return e
}

func ledgerReasonCode(st *status.Status) (Code, bool) {
	if st == nil {
		return "", false
	}
	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok || info == nil || info.GetDomain() != ledgerErrorDomain {
			continue
		}
		if code, ok := ledgerReasonCodes[info.GetReason()]; ok {
			return code, true
		}
	}
	return "", false
}

func ledgerFallbackCode(code codes.Code) (Code, bool) {
	switch code {
	case codes.InvalidArgument:
		return CodeBadRequest, true
	case codes.NotFound:
		return CodeNotFound, true
	case codes.AlreadyExists, codes.FailedPrecondition, codes.Aborted:
		return CodeConflict, true
	case codes.Unavailable, codes.DeadlineExceeded:
		return CodeServiceUnavailable, true
	default:
		return "", false
	}
}
