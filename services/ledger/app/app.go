package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	ledgerv1 "github.com/BarbodRostami/minierp/gen/go/ledger/v1"
	"github.com/BarbodRostami/minierp/services/ledger/api/ledgerapi"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
)

const (
	// DefaultGRPCAddr وقتی LEDGER_GRPC_ADDR تنظیم‌نشده یا خالی باشد استفاده می‌شود.
	DefaultGRPCAddr = ":18081"
	// GRPCAddrEnv آدرس شنود gRPC سرویس ledger را بازنویسی می‌کند.
	GRPCAddrEnv = "LEDGER_GRPC_ADDR"
	// DatabaseURLEnv آدرس اتصال PostgreSQL سرویس ledger را نگه می‌دارد.
	DatabaseURLEnv = "DATABASE_URL"
	// BaseCurrencyEnv ارز پایه سرویس ledger را بازنویسی می‌کند.
	BaseCurrencyEnv = "LEDGER_BASE_CURRENCY"
	// DefaultBaseCurrency وقتی LEDGER_BASE_CURRENCY تنظیم‌نشده یا خالی باشد استفاده می‌شود.
	DefaultBaseCurrency = "IRR"

	shutdownTimeout = 5 * time.Second
)

// Config پیکربندی زمان اجرای ledger را نگه می‌دارد.
type Config struct {
	GRPCAddr     string
	DatabaseURL  string
	BaseCurrency string
}

// LoadConfig پیکربندی ledger را از متغیرهای محیطی می‌خواند.
func LoadConfig() Config {
	addr := os.Getenv(GRPCAddrEnv)
	if addr == "" {
		addr = DefaultGRPCAddr
	}

	baseCurrency := strings.ToUpper(strings.TrimSpace(os.Getenv(BaseCurrencyEnv)))
	if baseCurrency == "" {
		baseCurrency = DefaultBaseCurrency
	}

	return Config{
		GRPCAddr:     addr,
		DatabaseURL:  os.Getenv(DatabaseURLEnv),
		BaseCurrency: baseCurrency,
	}
}

// App سرور gRPC و چرخه عمر ledger را در بر می‌گیرد.
type App struct {
	addr   string
	server *grpc.Server
	logger *slog.Logger
}

// New یک App برای ledger با پیکربندی، سرویس دامنه و logger داده‌شده می‌سازد.
func New(cfg Config, service ledger.Service, logger *slog.Logger) (*App, error) {
	if cfg.GRPCAddr == "" {
		cfg.GRPCAddr = DefaultGRPCAddr
	}
	if logger == nil {
		logger = slog.Default()
	}
	if service == nil {
		return nil, errors.New("app: nil ledger service")
	}

	srv := grpc.NewServer()

	healthSrv := health.NewServer()
	healthSrv.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, healthSrv)
	reflection.Register(srv)
	ledgerv1.RegisterLedgerServiceServer(srv, ledgerapi.New(service))

	return &App{
		addr:   cfg.GRPCAddr,
		server: srv,
		logger: logger,
	}, nil
}

// Run تا زمان لغو ctx به gRPC سرویس می‌دهد و سپس به‌صورت graceful خاموش می‌شود.
func (a *App) Run(ctx context.Context) error {
	lis, err := net.Listen("tcp", a.addr)
	if err != nil {
		return err
	}
	return a.serve(ctx, lis)
}

func (a *App) serve(ctx context.Context, lis net.Listener) error {
	errCh := make(chan error, 1)
	go func() {
		a.logger.Info("ledger gRPC server listening", "addr", lis.Addr().String())
		errCh <- a.server.Serve(lis)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, grpc.ErrServerStopped) {
			return nil
		}
		return err
	case <-ctx.Done():
		a.logger.Info("ledger shutting down")
		done := make(chan struct{})
		go func() {
			a.server.GracefulStop()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(shutdownTimeout):
			a.logger.Warn("graceful shutdown timed out; forcing stop")
			a.server.Stop()
		}
		err := <-errCh
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			return err
		}
		return nil
	}
}
