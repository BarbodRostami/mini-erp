package app

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

type stubService struct{}

func (stubService) CreateAccount(_ context.Context, input ledger.CreateAccountInput, _ string) (ledger.Account, error) {
	return ledger.Account{
		ID:        uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Code:      input.Code,
		Name:      input.Name,
		Type:      input.Type,
		IsActive:  true,
		CreatedAt: time.Unix(1700000000, 0).UTC(),
		UpdatedAt: time.Unix(1700000000, 0).UTC(),
	}, nil
}

func (stubService) GetAccount(_ context.Context, id string) (ledger.Account, error) {
	return ledger.Account{ID: uuid.MustParse(id), Code: "1000", Name: "Cash", Type: ledger.AccountTypeAsset, IsActive: true}, nil
}

func (stubService) ListAccounts(context.Context, ledger.ListAccountsInput) ([]ledger.Account, error) {
	return []ledger.Account{{
		ID:       uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		Code:     "1000",
		Name:     "Cash",
		Type:     ledger.AccountTypeAsset,
		IsActive: true,
	}}, nil
}

func (stubService) DeactivateAccount(_ context.Context, id, _ string) (ledger.Account, error) {
	return ledger.Account{ID: uuid.MustParse(id), Code: "1000", Name: "Cash", Type: ledger.AccountTypeAsset, IsActive: false}, nil
}

func (stubService) PostJournal(_ context.Context, input ledger.PostJournalInput, _ string) (ledger.Journal, bool, error) {
	return ledger.Journal{
		ID:          uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		Number:      1,
		Description: input.Description,
		Currency:    input.Currency,
	}, false, nil
}

func (stubService) ReverseJournal(_ context.Context, input ledger.ReverseJournalInput, _ string) (ledger.Journal, bool, error) {
	return ledger.Journal{
		ID:          uuid.MustParse("33333333-3333-3333-3333-333333333333"),
		Number:      2,
		Description: input.Description,
	}, false, nil
}

func (stubService) GetJournal(_ context.Context, id string) (ledger.Journal, error) {
	return ledger.Journal{ID: uuid.MustParse(id), Number: 1}, nil
}

func (stubService) ListJournals(context.Context, ledger.ListJournalsInput) ([]ledger.Journal, error) {
	return []ledger.Journal{{
		ID:     uuid.MustParse("22222222-2222-2222-2222-222222222222"),
		Number: 1,
	}}, nil
}

func (stubService) LockPeriod(_ context.Context, period, _ string) (ledger.PeriodLock, error) {
	return ledger.PeriodLock{Period: period, LockedAt: time.Unix(1700000000, 0).UTC()}, nil
}

func (stubService) ListPeriodLocks(context.Context) ([]ledger.PeriodLock, error) {
	return []ledger.PeriodLock{{Period: "2026-03", LockedAt: time.Unix(1700000000, 0).UTC()}}, nil
}

func (stubService) GetTrialBalance(context.Context, ledger.GetTrialBalanceInput) (ledger.TrialBalance, error) {
	return ledger.TrialBalance{
		Rows: []ledger.TrialBalanceRow{{
			AccountID:    uuid.MustParse("11111111-1111-1111-1111-111111111111"),
			AccountCode:  "1000",
			AccountName:  "Cash",
			AccountType:  ledger.AccountTypeAsset,
			DebitMinor:   100,
			CreditMinor:  40,
			BalanceMinor: 60,
		}},
		TotalDebitMinor:  100,
		TotalCreditMinor: 40,
		Currency:         "IRR",
	}, nil
}

func (stubService) GetAccountLedger(_ context.Context, input ledger.GetAccountLedgerInput) (ledger.AccountLedger, error) {
	return ledger.AccountLedger{
		Entries: []ledger.AccountLedgerEntry{{
			JournalID:           uuid.MustParse("22222222-2222-2222-2222-222222222222"),
			JournalNumber:       1,
			PostingDate:         time.Unix(1700000000, 0).UTC(),
			JournalDescription:  "opening",
			LineDescription:     "cash",
			Side:                ledger.EntrySideDebit,
			AmountMinor:         100,
			RunningBalanceMinor: 100,
		}},
		OpeningBalanceMinor: 0,
		ClosingBalanceMinor: 100,
		Currency:            "IRR",
	}, nil
}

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

func TestNewNilService(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if app, err := New(Config{}, nil, logger); err == nil || app != nil {
		t.Fatalf("New(nil service) = %v, %v; want nil, error", app, err)
	}
}

func TestHealthAndGracefulShutdown(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a, err := New(Config{}, stubService{}, logger)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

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

	accounts, err := ledgerv1.NewLedgerServiceClient(conn).ListAccounts(checkCtx, &ledgerv1.ListAccountsRequest{})
	if err != nil {
		cancel()
		t.Fatalf("ListAccounts over gRPC: %v", err)
	}
	if len(accounts.GetAccounts()) != 1 || accounts.GetAccounts()[0].GetCode() != "1000" {
		cancel()
		t.Fatalf("unexpected ListAccounts response: %+v", accounts.GetAccounts())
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
