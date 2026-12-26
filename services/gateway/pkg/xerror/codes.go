// Package xerror پاکت خطای یکپارچه و کاتالوگ خطاهای gateway را تعریف می‌کند.
package xerror

import "net/http"

// Code یک نام کد خطای پایدار از کاتالوگ است.
type Code string

// کدهای خطا در کاتالوگ.
const (
	CodeBadRequest             Code = "BAD_REQUEST"
	CodeValidation             Code = "VALIDATION_ERROR"
	CodeInvalidCurrentPassword Code = "INVALID_CURRENT_PASSWORD"
	CodeUnauthorized           Code = "UNAUTHORIZED"
	CodeForbidden              Code = "FORBIDDEN"
	CodeNotFound               Code = "NOT_FOUND"
	CodeMethodNotAllowed       Code = "METHOD_NOT_ALLOWED"
	CodeConflict               Code = "CONFLICT"
	CodeInternal               Code = "INTERNAL_ERROR"
)

var statusByCode = map[Code]int{
	CodeBadRequest:             http.StatusBadRequest,
	CodeValidation:             http.StatusBadRequest,
	CodeInvalidCurrentPassword: http.StatusBadRequest,
	CodeUnauthorized:           http.StatusUnauthorized,
	CodeForbidden:              http.StatusForbidden,
	CodeNotFound:               http.StatusNotFound,
	CodeMethodNotAllowed:       http.StatusMethodNotAllowed,
	CodeConflict:               http.StatusConflict,
	CodeInternal:               http.StatusInternalServerError,
}

// Status وضعیت HTTP مرتبط با کد را برمی‌گرداند. کدهای ناشناخته به
// 500 Internal Server Error نگاشت می‌شوند.
func Status(code Code) int {
	if status, ok := statusByCode[code]; ok {
		return status
	}
	return http.StatusInternalServerError
}
