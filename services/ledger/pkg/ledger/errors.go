package ledger

import (
	"errors"
	"fmt"
)

// Reason کد پایدار خطاهای دامنه است که در ErrorInfo.Reason به کلاینت‌ها
// برگردانده می‌شود.
type Reason string

const (
	// ReasonInvalidArgument برای ورودی نامعتبر است.
	ReasonInvalidArgument Reason = "INVALID_ARGUMENT"
	// ReasonAccountCodeExists وقتی کد حساب تکراری باشد استفاده می‌شود.
	ReasonAccountCodeExists Reason = "ACCOUNT_CODE_EXISTS"
	// ReasonAccountNotFound وقتی حساب درخواستی وجود نداشته باشد استفاده می‌شود.
	ReasonAccountNotFound Reason = "ACCOUNT_NOT_FOUND"
	// ReasonAccountInactive وقتی حساب غیرفعال در عملیات مالی استفاده شود.
	ReasonAccountInactive Reason = "ACCOUNT_INACTIVE"
	// ReasonNotFound وقتی منبع درخواستی (مثل سند) وجود نداشته باشد.
	ReasonNotFound Reason = "NOT_FOUND"
	// ReasonPeriodLocked وقتی دوره مالی قفل شده باشد.
	ReasonPeriodLocked Reason = "PERIOD_LOCKED"
	// ReasonUnbalancedJournal وقتی جمع بدهکار و بستانکار سند برابر نباشد.
	ReasonUnbalancedJournal Reason = "UNBALANCED_JOURNAL"
	// ReasonJournalAlreadyReversed وقتی سند قبلاً برگشت خورده باشد.
	ReasonJournalAlreadyReversed Reason = "JOURNAL_ALREADY_REVERSED"
	// ReasonCannotReverseReversal وقتی برگشت سند برگشتی درخواست شود.
	ReasonCannotReverseReversal Reason = "CANNOT_REVERSE_REVERSAL"
	// ReasonInvalidCurrency وقتی ارز سند با ارز پایه هم‌خوان نباشد.
	ReasonInvalidCurrency Reason = "INVALID_CURRENCY"
	// ReasonIdempotencyKeyConflict وقتی کلید idempotency برای سند دیگری استفاده شده باشد.
	ReasonIdempotencyKeyConflict Reason = "IDEMPOTENCY_KEY_CONFLICT"
)

// ErrorKind دسته خطای دامنه است و نگاشت به کد وضعیت gRPC را مشخص می‌کند.
type ErrorKind int

const (
	// KindInvalidArgument ورودی نامعتبر است.
	KindInvalidArgument ErrorKind = iota + 1
	// KindNotFound منبع درخواستی پیدا نشد.
	KindNotFound
	// KindAlreadyExists منبع تکراری است.
	KindAlreadyExists
	// KindFailedPrecondition پیش‌شرط عملیات برقرار نیست.
	KindFailedPrecondition
	// KindConflict تعارض وضعیت رخ داده است.
	KindConflict
)

// Error خطای دامنه ledger با Reason پایدار است.
type Error struct {
	Kind    ErrorKind
	Reason  Reason
	Message string
}

// Error رابط error را پیاده‌سازی می‌کند.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Reason != "" {
		return fmt.Sprintf("ledger: %s: %s", e.Reason, e.Message)
	}
	return fmt.Sprintf("ledger: %s", e.Message)
}

// Is مقایسه خطاهای دامنه را بر اساس Kind و در صورت مشخص بودن Reason ممکن
// می‌کند.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	if !ok || t == nil || e == nil {
		return false
	}
	if e.Kind != t.Kind {
		return false
	}
	return t.Reason == "" || e.Reason == t.Reason
}

// AsError خطای دامنه را از زنجیره خطا استخراج می‌کند.
func AsError(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

// IsKind بررسی می‌کند که آیا خطا از نوع مشخص‌شده است.
func IsKind(err error, kind ErrorKind) bool {
	e, ok := AsError(err)
	return ok && e.Kind == kind
}

// InvalidArgument یک خطای ورودی نامعتبر می‌سازد.
func InvalidArgument(message string) *Error {
	return InvalidArgumentWithReason(ReasonInvalidArgument, message)
}

// InvalidArgumentWithReason یک خطای ورودی نامعتبر با Reason مشخص می‌سازد.
func InvalidArgumentWithReason(reason Reason, message string) *Error {
	return &Error{Kind: KindInvalidArgument, Reason: reason, Message: message}
}

// NotFound یک خطای پیدا نشدن منبع می‌سازد.
func NotFound(reason Reason, message string) *Error {
	return &Error{Kind: KindNotFound, Reason: reason, Message: message}
}

// AlreadyExists یک خطای منبع تکراری می‌سازد.
func AlreadyExists(reason Reason, message string) *Error {
	return &Error{Kind: KindAlreadyExists, Reason: reason, Message: message}
}

// FailedPrecondition یک خطای نقض پیش‌شرط می‌سازد.
func FailedPrecondition(reason Reason, message string) *Error {
	return &Error{Kind: KindFailedPrecondition, Reason: reason, Message: message}
}

// Conflict یک خطای تعارض می‌سازد.
func Conflict(reason Reason, message string) *Error {
	return &Error{Kind: KindConflict, Reason: reason, Message: message}
}
