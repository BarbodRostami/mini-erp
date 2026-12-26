package xerror

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
)

// Error یک خطای کاتالوگ با وضعیت HTTP و خطاهای اختیاری هر فیلد است.
type Error struct {
	Code    Code
	Status  int
	Message string
	Fields  map[string]string
	cause   error
}

// Error رابط error را پیاده‌سازی می‌کند. علت پوشانده‌شده فقط برای لاگ است و
// هرگز در پاسخ HTTP قرار نمی‌گیرد.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.cause != nil {
		return fmt.Sprintf("xerror: %s (%d): %v", e.Code, e.Status, e.cause)
	}
	return fmt.Sprintf("xerror: %s (%d)", e.Code, e.Status)
}

// Unwrap علت پوشانده‌شده را در صورت وجود برمی‌گرداند.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// New یک خطا از کاتالوگ برای کد می‌سازد.
func New(code Code) *Error {
	return &Error{
		Code:    code,
		Status:  Status(code),
		Message: Message(code),
	}
}

// BadRequest یک خطای 400 Bad Request برمی‌گرداند.
func BadRequest() *Error { return New(CodeBadRequest) }

// Validation یک خطای اعتبارسنجی 400 با پیام‌های فارسی هر فیلد برمی‌گرداند.
func Validation(fields map[string]string) *Error {
	e := New(CodeValidation)
	e.Fields = fields
	return e
}

// InvalidCurrentPassword یک خطای 400 برای رمز عبور فعلی نادرست برمی‌گرداند.
func InvalidCurrentPassword() *Error { return New(CodeInvalidCurrentPassword) }

// Unauthorized یک خطای 401 Unauthorized برمی‌گرداند.
func Unauthorized() *Error { return New(CodeUnauthorized) }

// Forbidden یک خطای 403 Forbidden برمی‌گرداند.
func Forbidden() *Error { return New(CodeForbidden) }

// NotFound یک خطای 404 Not Found برمی‌گرداند.
func NotFound() *Error { return New(CodeNotFound) }

// MethodNotAllowed یک خطای 405 Method Not Allowed برمی‌گرداند.
func MethodNotAllowed() *Error { return New(CodeMethodNotAllowed) }

// Conflict یک خطای 409 Conflict برمی‌گرداند.
func Conflict() *Error { return New(CodeConflict) }

// Internal یک خطای 500 Internal Server Error با علت پوشانده‌شده برای لاگ برمی‌گرداند.
func Internal(cause error) *Error {
	e := New(CodeInternal)
	e.cause = cause
	return e
}

type response struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields,omitempty"`
	RequestID string            `json:"request_id"`
}

// Write پاکت یکپارچه خطای JSON را برای err ارسال می‌کند. هر چیزی که *Error نباشد
// خطای داخلی محسوب می‌شود تا متن خام خطای Go/SQL هرگز به کلاینت نشت نکند.
// وضعیت و پیام همیشه از کاتالوگ xerror می‌آیند.
func Write(w http.ResponseWriter, r *http.Request, err error) {
	var xe *Error
	if !errors.As(err, &xe) || xe == nil {
		xe = Internal(err)
	}

	payload := response{
		Success:   false,
		Message:   Message(xe.Code),
		Code:      Status(xe.Code),
		Fields:    xe.Fields,
		RequestID: requestid.FromContext(r.Context()),
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(payload.Code)
	_ = json.NewEncoder(w).Encode(payload)
}
