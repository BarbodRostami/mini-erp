package xerror

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
)

// Error is a catalog error with its HTTP status and optional per-field errors.
type Error struct {
	Code    Code
	Status  int
	Message string
	Fields  map[string]string
	cause   error
}

// Error implements the error interface. The wrapped cause is only for logs and
// is never included in HTTP responses.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.cause != nil {
		return fmt.Sprintf("xerror: %s (%d): %v", e.Code, e.Status, e.cause)
	}
	return fmt.Sprintf("xerror: %s (%d)", e.Code, e.Status)
}

// Unwrap returns the wrapped cause, if any.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}

// New builds an error from the catalog for code.
func New(code Code) *Error {
	return &Error{
		Code:    code,
		Status:  Status(code),
		Message: Message(code),
	}
}

// BadRequest returns a 400 Bad Request error.
func BadRequest() *Error { return New(CodeBadRequest) }

// Validation returns a 400 validation error with per-field Persian messages.
func Validation(fields map[string]string) *Error {
	e := New(CodeValidation)
	e.Fields = fields
	return e
}

// InvalidCurrentPassword یک خطای 400 برای رمز عبور فعلی نادرست برمی‌گرداند.
func InvalidCurrentPassword() *Error { return New(CodeInvalidCurrentPassword) }

// Unauthorized returns a 401 Unauthorized error.
func Unauthorized() *Error { return New(CodeUnauthorized) }

// Forbidden returns a 403 Forbidden error.
func Forbidden() *Error { return New(CodeForbidden) }

// NotFound returns a 404 Not Found error.
func NotFound() *Error { return New(CodeNotFound) }

// MethodNotAllowed returns a 405 Method Not Allowed error.
func MethodNotAllowed() *Error { return New(CodeMethodNotAllowed) }

// Conflict returns a 409 Conflict error.
func Conflict() *Error { return New(CodeConflict) }

// Internal returns a 500 Internal Server Error wrapping cause for logs.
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

// Write sends the unified JSON error envelope for err. Anything that is not an
// *Error is treated as an internal error, so raw Go/SQL error text never leaks
// to clients. Status and message always come from the xerror catalog.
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
