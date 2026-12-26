// Package xerror defines the gateway's unified error envelope and error catalog.
package xerror

import "net/http"

// Code is a stable error code name from the catalog.
type Code string

// Error codes in the catalog.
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

// Status returns the HTTP status associated with code. Unknown codes map to
// 500 Internal Server Error.
func Status(code Code) int {
	if status, ok := statusByCode[code]; ok {
		return status
	}
	return http.StatusInternalServerError
}
