package xerror

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
)

func detailedLedgerError(t *testing.T, grpcCode codes.Code, rawMessage, domain, reason string) error {
	t.Helper()
	st := status.New(grpcCode, rawMessage)
	detailed, err := st.WithDetails(&errdetails.ErrorInfo{
		Reason: reason,
		Domain: domain,
	})
	if err != nil {
		t.Fatalf("WithDetails() error = %v", err)
	}
	return detailed.Err()
}

type responseEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

func assertErrorEnvelope(t *testing.T, err error, want *Error, rawSecrets ...string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/ledger/test", nil)
	req = req.WithContext(requestid.WithContext(req.Context(), "req-ledger"))
	rec := httptest.NewRecorder()

	Write(rec, req, err)

	if rec.Code != want.Status {
		t.Fatalf("response status = %d, want %d", rec.Code, want.Status)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var body responseEnvelope
	if decodeErr := json.Unmarshal(rec.Body.Bytes(), &body); decodeErr != nil {
		t.Fatalf("decode response: %v (body=%s)", decodeErr, rec.Body.String())
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != want.Status {
		t.Fatalf("body code = %d, want %d", body.Code, want.Status)
	}
	if body.Message != Message(want.Code) {
		t.Fatalf("body message = %q, want %q", body.Message, Message(want.Code))
	}
	if body.RequestID != "req-ledger" {
		t.Fatalf("body request_id = %q, want req-ledger", body.RequestID)
	}
	if len(body.Fields) != 0 {
		t.Fatalf("expected no fields, got %v", body.Fields)
	}
	rawBody := rec.Body.String()
	for _, secret := range rawSecrets {
		if secret != "" && strings.Contains(rawBody, secret) {
			t.Fatalf("response leaked raw error text %q: %s", secret, rawBody)
		}
	}
}

func TestCatalogLedgerCodes(t *testing.T) {
	cases := []struct {
		code       Code
		wantString string
		wantStatus int
	}{
		{CodeAccountCodeExists, "ACCOUNT_CODE_EXISTS", http.StatusConflict},
		{CodeAccountNotFound, "ACCOUNT_NOT_FOUND", http.StatusNotFound},
		{CodeAccountInactive, "ACCOUNT_INACTIVE", http.StatusConflict},
		{CodePeriodLocked, "PERIOD_LOCKED", http.StatusConflict},
		{CodeUnbalancedJournal, "UNBALANCED_JOURNAL", http.StatusBadRequest},
		{CodeJournalAlreadyReversed, "JOURNAL_ALREADY_REVERSED", http.StatusConflict},
		{CodeCannotReverseReversal, "CANNOT_REVERSE_REVERSAL", http.StatusConflict},
		{CodeInvalidCurrency, "INVALID_CURRENCY", http.StatusBadRequest},
		{CodeIdempotencyKeyConflict, "IDEMPOTENCY_KEY_CONFLICT", http.StatusConflict},
		{CodeServiceUnavailable, "SERVICE_UNAVAILABLE", http.StatusServiceUnavailable},
	}
	for _, tc := range cases {
		if string(tc.code) != tc.wantString {
			t.Errorf("code = %q, want %q", string(tc.code), tc.wantString)
		}
		if got := Status(tc.code); got != tc.wantStatus {
			t.Errorf("Status(%s) = %d, want %d", tc.code, got, tc.wantStatus)
		}
		msg := Message(tc.code)
		if msg == "" || msg == defaultMessage {
			t.Errorf("missing catalog message for %s", tc.code)
		}
		if msg != Message(tc.code) {
			t.Errorf("message for %s is not stable", tc.code)
		}
	}
}

func TestFromLedgerErrorReasons(t *testing.T) {
	cases := []struct {
		name     string
		reason   string
		grpcCode codes.Code
		wantCode Code
		wantHTTP int
	}{
		{"account code exists", "ACCOUNT_CODE_EXISTS", codes.AlreadyExists, CodeAccountCodeExists, http.StatusConflict},
		{"account code exists overrides fallback", "ACCOUNT_CODE_EXISTS", codes.InvalidArgument, CodeAccountCodeExists, http.StatusConflict},
		{"account not found", "ACCOUNT_NOT_FOUND", codes.NotFound, CodeAccountNotFound, http.StatusNotFound},
		{"account inactive", "ACCOUNT_INACTIVE", codes.FailedPrecondition, CodeAccountInactive, http.StatusConflict},
		{"period locked", "PERIOD_LOCKED", codes.FailedPrecondition, CodePeriodLocked, http.StatusConflict},
		{"unbalanced journal", "UNBALANCED_JOURNAL", codes.InvalidArgument, CodeUnbalancedJournal, http.StatusBadRequest},
		{"journal already reversed", "JOURNAL_ALREADY_REVERSED", codes.FailedPrecondition, CodeJournalAlreadyReversed, http.StatusConflict},
		{"cannot reverse reversal", "CANNOT_REVERSE_REVERSAL", codes.FailedPrecondition, CodeCannotReverseReversal, http.StatusConflict},
		{"invalid currency", "INVALID_CURRENCY", codes.InvalidArgument, CodeInvalidCurrency, http.StatusBadRequest},
		{"idempotency key conflict", "IDEMPOTENCY_KEY_CONFLICT", codes.Aborted, CodeIdempotencyKeyConflict, http.StatusConflict},
		{"idempotency conflict with unknown grpc code", "IDEMPOTENCY_KEY_CONFLICT", codes.Internal, CodeIdempotencyKeyConflict, http.StatusConflict},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := "raw-ledger-secret: " + tc.reason
			err := detailedLedgerError(t, tc.grpcCode, raw, "ledger", tc.reason)

			got := FromLedgerError(err)
			if got == nil {
				t.Fatal("FromLedgerError() = nil")
			}
			if got.Code != tc.wantCode {
				t.Fatalf("Code = %q, want %q", got.Code, tc.wantCode)
			}
			if got.Status != tc.wantHTTP || Status(got.Code) != tc.wantHTTP {
				t.Fatalf("Status = %d (catalog %d), want %d", got.Status, Status(got.Code), tc.wantHTTP)
			}
			if got.Message != Message(tc.wantCode) {
				t.Fatalf("Message = %q, want %q", got.Message, Message(tc.wantCode))
			}
			if got.Message == "" || strings.Contains(got.Message, raw) || strings.Contains(got.Message, tc.reason) {
				t.Fatalf("unexpected user message %q", got.Message)
			}
			if len(got.Fields) != 0 {
				t.Fatalf("unexpected fields %v", got.Fields)
			}
			if !errors.Is(got, err) {
				t.Fatal("expected original error to be preserved as cause")
			}
			if errors.Unwrap(got) == nil {
				t.Fatal("expected non-nil unwrap cause")
			}
			assertErrorEnvelope(t, got, got, raw)
		})
	}
}

func TestFromLedgerErrorFallbacks(t *testing.T) {
	cases := []struct {
		name     string
		grpcCode codes.Code
		wantCode Code
		wantHTTP int
	}{
		{"invalid argument", codes.InvalidArgument, CodeBadRequest, http.StatusBadRequest},
		{"not found", codes.NotFound, CodeNotFound, http.StatusNotFound},
		{"already exists", codes.AlreadyExists, CodeConflict, http.StatusConflict},
		{"failed precondition", codes.FailedPrecondition, CodeConflict, http.StatusConflict},
		{"aborted", codes.Aborted, CodeConflict, http.StatusConflict},
		{"unavailable", codes.Unavailable, CodeServiceUnavailable, http.StatusServiceUnavailable},
		{"deadline exceeded", codes.DeadlineExceeded, CodeServiceUnavailable, http.StatusServiceUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := "raw-grpc-secret-" + tc.name
			err := status.Error(tc.grpcCode, raw)

			got := FromLedgerError(err)
			if got == nil {
				t.Fatal("FromLedgerError() = nil")
			}
			if got.Code != tc.wantCode {
				t.Fatalf("Code = %q, want %q", got.Code, tc.wantCode)
			}
			if got.Status != tc.wantHTTP {
				t.Fatalf("Status = %d, want %d", got.Status, tc.wantHTTP)
			}
			if got.Message != Message(tc.wantCode) {
				t.Fatalf("Message = %q, want %q", got.Message, Message(tc.wantCode))
			}
			if strings.Contains(got.Message, raw) {
				t.Fatalf("message leaked raw gRPC error: %q", got.Message)
			}
			if !errors.Is(got, err) {
				t.Fatal("expected original error to be preserved as cause")
			}
			assertErrorEnvelope(t, got, got, raw)
		})
	}
}

func TestFromLedgerErrorIgnoresUnrelatedOrUnknownDetails(t *testing.T) {
	cases := []struct {
		name     string
		err      error
		wantCode Code
		wantHTTP int
	}{
		{
			name: "other domain with known reason falls back to grpc code",
			err: func() error {
				st := status.New(codes.FailedPrecondition, "raw-other-domain")
				detailed, detailsErr := st.WithDetails(&errdetails.ErrorInfo{
					Reason: "ACCOUNT_CODE_EXISTS",
					Domain: "other",
				})
				if detailsErr != nil {
					t.Fatalf("WithDetails() error = %v", detailsErr)
				}
				return detailed.Err()
			}(),
			wantCode: CodeConflict,
			wantHTTP: http.StatusConflict,
		},
		{
			name:     "known domain unknown reason falls back to invalid argument",
			err:      detailedLedgerError(t, codes.InvalidArgument, "raw-unknown-reason", "ledger", "FUTURE_REASON"),
			wantCode: CodeBadRequest,
			wantHTTP: http.StatusBadRequest,
		},
		{
			name:     "known domain lowercase reason is not matched",
			err:      detailedLedgerError(t, codes.Unavailable, "raw-lowercase", "ledger", "account_code_exists"),
			wantCode: CodeServiceUnavailable,
			wantHTTP: http.StatusServiceUnavailable,
		},
		{
			name:     "known domain empty reason falls back to failed precondition",
			err:      detailedLedgerError(t, codes.FailedPrecondition, "raw-empty-reason", "ledger", ""),
			wantCode: CodeConflict,
			wantHTTP: http.StatusConflict,
		},
		{
			name:     "ledger NOT_FOUND reason falls back to grpc not found",
			err:      detailedLedgerError(t, codes.NotFound, "raw-not-found-reason", "ledger", "NOT_FOUND"),
			wantCode: CodeNotFound,
			wantHTTP: http.StatusNotFound,
		},
		{
			name:     "ledger INVALID_ARGUMENT reason falls back to grpc invalid argument",
			err:      detailedLedgerError(t, codes.InvalidArgument, "raw-invalid-reason", "ledger", "INVALID_ARGUMENT"),
			wantCode: CodeBadRequest,
			wantHTTP: http.StatusBadRequest,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := FromLedgerError(tc.err)
			if got == nil {
				t.Fatal("FromLedgerError() = nil")
			}
			if got.Code != tc.wantCode || got.Status != tc.wantHTTP {
				t.Fatalf("got code=%q status=%d, want code=%q status=%d", got.Code, got.Status, tc.wantCode, tc.wantHTTP)
			}
			if got.Message != Message(tc.wantCode) {
				t.Fatalf("Message = %q, want %q", got.Message, Message(tc.wantCode))
			}
			assertErrorEnvelope(t, got, got, "raw-")
		})
	}
}

func TestFromLedgerErrorSkipsNonErrorInfoDetails(t *testing.T) {
	raw := "raw-debug-secret"
	st := status.New(codes.InvalidArgument, raw)
	detailed, err := st.WithDetails(
		&errdetails.DebugInfo{Detail: raw},
		&errdetails.ErrorInfo{Domain: "other", Reason: "PERIOD_LOCKED"},
		&errdetails.ErrorInfo{Domain: "ledger", Reason: "UNBALANCED_JOURNAL"},
	)
	if err != nil {
		t.Fatalf("WithDetails() error = %v", err)
	}

	got := FromLedgerError(detailed.Err())
	if got.Code != CodeUnbalancedJournal || got.Status != http.StatusBadRequest {
		t.Fatalf("got code=%q status=%d, want %q/%d", got.Code, got.Status, CodeUnbalancedJournal, http.StatusBadRequest)
	}
	if got.Message != Message(CodeUnbalancedJournal) || strings.Contains(got.Message, raw) {
		t.Fatalf("unexpected message %q", got.Message)
	}
	assertErrorEnvelope(t, got, got, raw)
}

func TestFromLedgerErrorUnknownCodesBecomeInternal(t *testing.T) {
	codesToCheck := []codes.Code{
		codes.Canceled,
		codes.Unknown,
		codes.PermissionDenied,
		codes.ResourceExhausted,
		codes.Internal,
		codes.Unimplemented,
		codes.OutOfRange,
		codes.DataLoss,
		codes.Unauthenticated,
	}
	for _, grpcCode := range codesToCheck {
		t.Run(grpcCode.String(), func(t *testing.T) {
			raw := "raw-internal-secret-" + grpcCode.String()
			err := status.Error(grpcCode, raw)
			got := FromLedgerError(err)
			if got == nil {
				t.Fatal("FromLedgerError() = nil")
			}
			if got.Code != CodeInternal || got.Status != http.StatusInternalServerError {
				t.Fatalf("got code=%q status=%d, want %q/500", got.Code, got.Status, CodeInternal)
			}
			if got.Message != Message(CodeInternal) {
				t.Fatalf("Message = %q, want %q", got.Message, Message(CodeInternal))
			}
			if !errors.Is(got, err) {
				t.Fatal("expected original error as cause")
			}
			assertErrorEnvelope(t, got, got, raw)
		})
	}
}

func TestFromLedgerErrorPlainAndWrappedErrors(t *testing.T) {
	t.Run("nil returns nil", func(t *testing.T) {
		if got := FromLedgerError(nil); got != nil {
			t.Fatalf("FromLedgerError(nil) = %#v, want nil", got)
		}
	})

	t.Run("plain error becomes internal with cause", func(t *testing.T) {
		raw := "pq: relation \"ledger_accounts\" does not exist"
		err := errors.New(raw)
		got := FromLedgerError(err)
		if got == nil {
			t.Fatal("FromLedgerError() = nil")
		}
		if got.Code != CodeInternal || got.Status != http.StatusInternalServerError {
			t.Fatalf("got code=%q status=%d, want %q/500", got.Code, got.Status, CodeInternal)
		}
		if got.Message != Message(CodeInternal) {
			t.Fatalf("Message = %q, want %q", got.Message, Message(CodeInternal))
		}
		if !errors.Is(got, err) {
			t.Fatal("expected original error as cause")
		}
		assertErrorEnvelope(t, got, got, raw, "pq:")
	})

	t.Run("wrapped reason error keeps mapping", func(t *testing.T) {
		raw := "raw-wrapped-secret"
		cause := detailedLedgerError(t, codes.FailedPrecondition, raw, "ledger", "PERIOD_LOCKED")
		wrapped := fmt.Errorf("ledger call failed: %w", cause)

		got := FromLedgerError(wrapped)
		if got.Code != CodePeriodLocked || got.Status != http.StatusConflict {
			t.Fatalf("got code=%q status=%d, want %q/409", got.Code, got.Status, CodePeriodLocked)
		}
		if got.Message != Message(CodePeriodLocked) {
			t.Fatalf("Message = %q, want %q", got.Message, Message(CodePeriodLocked))
		}
		if !errors.Is(got, wrapped) {
			t.Fatal("expected wrapped error as cause")
		}
		assertErrorEnvelope(t, got, got, raw, "ledger call failed")
	})

	t.Run("wrapped plain error becomes internal", func(t *testing.T) {
		raw := "connection refused to ledger:18081"
		wrapped := fmt.Errorf("dial: %w", errors.New(raw))
		got := FromLedgerError(wrapped)
		if got.Code != CodeInternal {
			t.Fatalf("Code = %q, want %q", got.Code, CodeInternal)
		}
		if !errors.Is(got, wrapped) {
			t.Fatal("expected wrapped error as cause")
		}
		assertErrorEnvelope(t, got, got, raw, "connection refused")
	})
}
