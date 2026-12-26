package requestid

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var uuidV4Pattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func TestMiddlewarePropagatesValidHeader(t *testing.T) {
	const incoming = "client-req_123.abc"
	var gotCtx string
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCtx = FromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(Header, incoming)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if got := rec.Header().Get(Header); got != incoming {
		t.Fatalf("expected response header %q, got %q", incoming, got)
	}
	if gotCtx != incoming {
		t.Fatalf("expected context id %q, got %q", incoming, gotCtx)
	}
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected status %d, got %d", http.StatusNoContent, rec.Code)
	}
}

func TestMiddlewareGeneratesIDForMissingOrInvalidHeader(t *testing.T) {
	cases := []struct {
		name   string
		header string
	}{
		{name: "missing", header: ""},
		{name: "spaces", header: "not valid"},
		{name: "newline", header: "abc\nxyz"},
		{name: "too long", header: strings.Repeat("a", MaxLength+1)},
	}

	seen := make(map[string]bool, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotCtx string
			h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotCtx = FromContext(r.Context())
			}))

			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tc.header != "" {
				req.Header.Set(Header, tc.header)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			id := rec.Header().Get(Header)
			if !uuidV4Pattern.MatchString(id) {
				t.Fatalf("expected generated UUID v4, got %q", id)
			}
			if gotCtx != id {
				t.Fatalf("expected context id %q, got %q", id, gotCtx)
			}
			if tc.header != "" && id == tc.header {
				t.Fatalf("expected invalid header %q to be replaced", tc.header)
			}
			if seen[id] {
				t.Fatalf("generated duplicate id %q", id)
			}
			seen[id] = true
		})
	}
}

func TestValid(t *testing.T) {
	valid := []string{"a", "req-123", "ABC_xyz.09", strings.Repeat("a", MaxLength)}
	for _, id := range valid {
		if !Valid(id) {
			t.Errorf("expected %q to be valid", id)
		}
	}

	invalid := []string{"", "has space", "a/b", "a\tb", "سلام", strings.Repeat("a", MaxLength+1)}
	for _, id := range invalid {
		if Valid(id) {
			t.Errorf("expected %q to be invalid", id)
		}
	}
}

func TestNewIsUUIDv4(t *testing.T) {
	first := New()
	second := New()
	if !uuidV4Pattern.MatchString(first) {
		t.Fatalf("expected UUID v4, got %q", first)
	}
	if first == second {
		t.Fatalf("expected unique IDs, got duplicate %q", first)
	}
}

func TestContextHelpers(t *testing.T) {
	if got := FromContext(context.Background()); got != "" {
		t.Fatalf("expected empty id, got %q", got)
	}
	var nilCtx context.Context
	if got := FromContext(nilCtx); got != "" {
		t.Fatalf("expected empty id for nil context, got %q", got)
	}
	ctx := WithContext(context.Background(), "req-42")
	if got := FromContext(ctx); got != "req-42" {
		t.Fatalf("expected req-42, got %q", got)
	}
}
