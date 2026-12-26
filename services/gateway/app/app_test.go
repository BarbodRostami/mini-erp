package app

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

func TestLoadConfig(t *testing.T) {
	t.Setenv(HTTPAddrEnv, "")
	t.Setenv(DatabaseURLEnv, "")
	cfg := LoadConfig()
	if cfg.HTTPAddr != DefaultHTTPAddr {
		t.Fatalf("expected default addr %q, got %q", DefaultHTTPAddr, cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "" {
		t.Fatalf("expected empty database URL, got %q", cfg.DatabaseURL)
	}

	const dsn = "postgres://minierp:minierp_dev_password@localhost:5432/minierp?sslmode=disable"
	t.Setenv(HTTPAddrEnv, "127.0.0.1:19090")
	t.Setenv(DatabaseURLEnv, dsn)
	cfg = LoadConfig()
	if cfg.HTTPAddr != "127.0.0.1:19090" {
		t.Fatalf("expected env addr, got %q", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != dsn {
		t.Fatalf("expected env database URL %q, got %q", dsn, cfg.DatabaseURL)
	}
}

func TestHealthz(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", got)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("expected status ok, got %q", body.Status)
	}
}

type testEnvelope struct {
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Code      int               `json:"code"`
	Fields    map[string]string `json:"fields"`
	RequestID string            `json:"request_id"`
}

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestNotFoundEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	req.Header.Set(requestid.Header, "req-404")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}
	if got := rec.Header().Get(requestid.Header); got != "req-404" {
		t.Fatalf("expected response header %q, got %q", "req-404", got)
	}

	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusNotFound {
		t.Fatalf("expected body code 404, got %d", body.Code)
	}
	if body.Message != xerror.Message(xerror.CodeNotFound) {
		t.Fatalf("expected message %q, got %q", xerror.Message(xerror.CodeNotFound), body.Message)
	}
	if body.RequestID != "req-404" {
		t.Fatalf("expected request_id req-404, got %q", body.RequestID)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatalf("decode raw response: %v", err)
	}
	if _, ok := raw["fields"]; ok {
		t.Fatalf("expected fields to be omitted, body: %s", rec.Body.String())
	}
}

func TestMethodNotAllowedEnvelope(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected status 405, got %d", rec.Code)
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Success {
		t.Fatal("expected success=false")
	}
	if body.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected body code 405, got %d", body.Code)
	}
	if body.Message != xerror.Message(xerror.CodeMethodNotAllowed) {
		t.Fatalf("expected message %q, got %q", xerror.Message(xerror.CodeMethodNotAllowed), body.Message)
	}
	headerID := rec.Header().Get(requestid.Header)
	if !uuidV4Pattern.MatchString(headerID) {
		t.Fatalf("expected generated UUID request id, got %q", headerID)
	}
	if body.RequestID != headerID {
		t.Fatalf("expected body request_id %q, got %q", headerID, body.RequestID)
	}
}

func TestInvalidRequestIDIsReplaced(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist", nil)
	req.Header.Set(requestid.Header, "bad id!")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	headerID := rec.Header().Get(requestid.Header)
	if !uuidV4Pattern.MatchString(headerID) {
		t.Fatalf("expected generated UUID request id, got %q", headerID)
	}
	if headerID == "bad id!" {
		t.Fatal("expected invalid incoming request id to be replaced")
	}
	var body testEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.RequestID != headerID {
		t.Fatalf("expected body request_id %q, got %q", headerID, body.RequestID)
	}
}

func TestHealthzPropagatesRequestID(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(requestid.Header, "health-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	if got := rec.Header().Get(requestid.Header); got != "health-req-1" {
		t.Fatalf("expected response header %q, got %q", "health-req-1", got)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != "ok" {
		t.Fatalf("expected status ok, got %q", body.Status)
	}
}

func TestRequestLogIncludesRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	a := New(Config{}, logger)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.Header.Set(requestid.Header, "log-req-1")
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	logs := buf.String()
	if !strings.Contains(logs, `"request_id":"log-req-1"`) {
		t.Fatalf("expected logs to include request_id, got %s", logs)
	}
	if !strings.Contains(logs, `"path":"/healthz"`) {
		t.Fatalf("expected logs to include request path, got %s", logs)
	}
}
