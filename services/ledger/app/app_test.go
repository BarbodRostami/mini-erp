package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestLoadConfig(t *testing.T) {
	t.Setenv(GRPCAddrEnv, "")
	t.Setenv(DatabaseURLEnv, "")
	t.Setenv(BaseCurrencyEnv, "")
	cfg := LoadConfig()
	if cfg.GRPCAddr != DefaultGRPCAddr {
		t.Fatalf("expected default addr %q, got %q", DefaultGRPCAddr, cfg.GRPCAddr)
	}
	if cfg.DatabaseURL != "" {
		t.Fatalf("expected empty default database URL, got %q", cfg.DatabaseURL)
	}
	if cfg.BaseCurrency != DefaultBaseCurrency {
		t.Fatalf("expected default base currency %q, got %q", DefaultBaseCurrency, cfg.BaseCurrency)
	}

	t.Setenv(GRPCAddrEnv, "127.0.0.1:19091")
	t.Setenv(DatabaseURLEnv, "postgres://user:pass@localhost:5432/ledger?sslmode=disable")
	t.Setenv(BaseCurrencyEnv, "usd")
	cfg = LoadConfig()
	if cfg.GRPCAddr != "127.0.0.1:19091" {
		t.Fatalf("expected env addr, got %q", cfg.GRPCAddr)
	}
	if cfg.DatabaseURL != "postgres://user:pass@localhost:5432/ledger?sslmode=disable" {
		t.Fatalf("expected env database URL, got %q", cfg.DatabaseURL)
	}
	if cfg.BaseCurrency != "USD" {
		t.Fatalf("expected env base currency USD, got %q", cfg.BaseCurrency)
	}
}

func TestHealthAndGracefulShutdown(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := New(Config{}, logger)

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- a.serve(ctx, lis)
	}()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		cancel()
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	checkCtx, checkCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer checkCancel()
	resp, err := healthpb.NewHealthClient(conn).Check(
		checkCtx,
		&healthpb.HealthCheckRequest{},
		grpc.WaitForReady(true),
	)
	if err != nil {
		cancel()
		t.Fatalf("health check: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		cancel()
		t.Fatalf("expected SERVING, got %s", resp.GetStatus())
	}

	cancel()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("serve returned error: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down gracefully")
	}
}
