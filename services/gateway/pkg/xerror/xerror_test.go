package xerror

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
)

type envelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func TestWriteEnvelope(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantMsg    string
	}{
		{name: "not found", err: NotFound(), wantStatus: http.StatusNotFound, wantMsg: Message(CodeNotFound)},
		{name: "method not allowed", err: MethodNotAllowed(), wantStatus: http.StatusMethodNotAllowed, wantMsg: Message(CodeMethodNotAllowed)},
		{name: "bad request", err: BadRequest(), wantStatus: http.StatusBadRequest, wantMsg: Message(CodeBadRequest)},
		{name: "invalid current password", err: InvalidCurrentPassword(), wantStatus: http.StatusBadRequest, wantMsg: Message(CodeInvalidCurrentPassword)},
		{name: "unauthorized", err: Unauthorized(), wantStatus: http.StatusUnauthorized, wantMsg: Message(CodeUnauthorized)},
		{name: "forbidden", err: Forbidden(), wantStatus: http.StatusForbidden, wantMsg: Message(CodeForbidden)},
		{name: "conflict", err: Conflict(), wantStatus: http.StatusConflict, wantMsg: Message(CodeConflict)},
		{name: "raw error becomes internal", err: errors.New("pq: relation \"users\" does not exist"), wantStatus: http.StatusInternalServerError, wantMsg: Message(CodeInternal)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = req.WithContext(requestid.WithContext(req.Context(), "req-1"))
			rec := httptest.NewRecorder()

			Write(rec, req, tc.err)

			if rec.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Fatalf("expected Content-Type application/json, got %q", ct)
			}

			var body envelope
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Success {
				t.Fatal("expected success=false")
			}
			if body.Message != tc.wantMsg {
				t.Fatalf("expected message %q, got %q", tc.wantMsg, body.Message)
			}
			if body.Code != tc.wantStatus {
				t.Fatalf("expected body code %d, got %d", tc.wantStatus, body.Code)
			}
			if body.RequestID != "req-1" {
				t.Fatalf("expected request_id req-1, got %q", body.RequestID)
			}

			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatalf("decode raw response: %v", err)
			}
			if _, ok := raw["fields"]; ok {
				t.Fatalf("expected fields to be omitted, body: %s", rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "pq:") || strings.Contains(rec.Body.String(), "users") {
				t.Fatalf("raw error text leaked in response: %s", rec.Body.String())
			}
		})
	}
}

func TestWriteValidationIncludesFields(t *testing.T) {
	fields := map[string]string{
		"username": "این فیلد الزامی است.",
		"password": "طول این فیلد نباید کمتر از 6 کاراکتر باشد.",
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", nil)
	req = req.WithContext(requestid.WithContext(req.Context(), "req-val"))
	rec := httptest.NewRecorder()

	Write(rec, req, Validation(fields))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rec.Code)
	}
	var body envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusBadRequest {
		t.Fatalf("expected body code 400, got %d", body.Code)
	}
	if body.Message != Message(CodeValidation) {
		t.Fatalf("expected validation catalog message, got %q", body.Message)
	}
	if body.RequestID != "req-val" {
		t.Fatalf("expected request_id req-val, got %q", body.RequestID)
	}
	if len(body.Fields) != len(fields) {
		t.Fatalf("expected %d fields, got %d", len(fields), len(body.Fields))
	}
	for key, want := range fields {
		if got := body.Fields[key]; got != want {
			t.Fatalf("expected field %q message %q, got %q", key, want, got)
		}
	}
}

func TestWriteNilError(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	Write(rec, req, nil)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected status 500, got %d", rec.Code)
	}
	var body envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Message != Message(CodeInternal) {
		t.Fatalf("expected internal catalog message, got %q", body.Message)
	}
}

func TestCatalogBasics(t *testing.T) {
	codes := []Code{
		CodeBadRequest, CodeValidation, CodeInvalidCurrentPassword, CodeUnauthorized, CodeForbidden,
		CodeNotFound, CodeMethodNotAllowed, CodeConflict, CodeInternal,
		CodeAccountCodeExists, CodeAccountNotFound, CodeAccountInactive, CodePeriodLocked,
		CodeUnbalancedJournal, CodeJournalAlreadyReversed, CodeCannotReverseReversal,
		CodeInvalidCurrency, CodeIdempotencyKeyConflict, CodeServiceUnavailable,
	}
	for _, code := range codes {
		if Message(code) == "" || Message(code) == defaultMessage {
			t.Errorf("missing catalog message for %q", code)
		}
		if Status(code) < 400 || Status(code) > 599 {
			t.Errorf("unexpected status %d for %q", Status(code), code)
		}
	}
	if got := Status(Code("UNKNOWN")); got != http.StatusInternalServerError {
		t.Fatalf("expected unknown code to map to 500, got %d", got)
	}
	if got := Message(Code("UNKNOWN")); got != defaultMessage {
		t.Fatalf("expected unknown code to get default message, got %q", got)
	}
}
