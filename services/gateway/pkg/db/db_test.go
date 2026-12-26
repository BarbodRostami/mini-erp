package db

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestOpenEmptyURL(t *testing.T) {
	pool, err := Open(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty DATABASE_URL")
	}
	if pool != nil {
		t.Fatal("expected nil pool on error")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected error to mention DATABASE_URL, got %v", err)
	}
}

func TestOpenInvalidURL(t *testing.T) {
	pool, err := Open(context.Background(), "postgres://user:pass@:notaport/db")
	if err == nil {
		t.Fatal("expected error for invalid DATABASE_URL")
	}
	if pool != nil {
		t.Fatal("expected nil pool on error")
	}
}

func TestOpenCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	pool, err := Open(ctx, "postgres://user:pass@127.0.0.1:1/db?sslmode=disable&connect_timeout=1")
	if err == nil {
		t.Fatal("expected error for canceled context")
	}
	if pool != nil {
		t.Fatal("expected nil pool on error")
	}
}

func TestPingTimeoutIsReasonable(t *testing.T) {
	if PingTimeout <= 0 || PingTimeout > 30*time.Second {
		t.Fatalf("unexpected PingTimeout: %s", PingTimeout)
	}
}
