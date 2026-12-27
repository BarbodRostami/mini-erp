package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	accountcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/account_controller"
	authcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/auth_controller"
	journalcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/journal_controller"
	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	periodcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/period_controller"
	reportcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/report_controller"
	usercontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/user_controller"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const (
	// DefaultHTTPAddr وقتی GATEWAY_HTTP_ADDR خالی یا تنظیم‌نشده باشد استفاده می‌شود.
	DefaultHTTPAddr = ":18080"
	// HTTPAddrEnv آدرس شنود HTTP سرویس gateway را بازنویسی می‌کند.
	HTTPAddrEnv = "GATEWAY_HTTP_ADDR"
	// DatabaseURLEnv آدرس اتصال PostgreSQL سرویس gateway را نگه می‌دارد.
	DatabaseURLEnv = "DATABASE_URL"
	// LedgerGRPCAddrEnv آدرس اتصال gRPC به سرویس ledger را بازنویسی می‌کند.
	LedgerGRPCAddrEnv = "LEDGER_GRPC_ADDR"
	// LedgerRPCTimeoutEnv مهلت هر فراخوانی gRPC به سرویس ledger را بازنویسی می‌کند.
	LedgerRPCTimeoutEnv = "LEDGER_RPC_TIMEOUT"
	// JWTPrivateKeyEnv یک seed اختیاری ۳۲ بایتی Ed25519 با کدگذاری base64 را نگه می‌دارد.
	JWTPrivateKeyEnv = "GATEWAY_JWT_PRIVATE_KEY"
	// AccessTokenTTLEnv عمر توکن دسترسی را بازنویسی می‌کند.
	AccessTokenTTLEnv = "GATEWAY_ACCESS_TOKEN_TTL"
	// RefreshTokenTTLEnv عمر توکن تازه‌سازی را بازنویسی می‌کند.
	RefreshTokenTTLEnv = "GATEWAY_REFRESH_TOKEN_TTL"
	// AdminUsernameEnv نام کاربری مدیر اولیه را مقداردهی می‌کند.
	AdminUsernameEnv = "GATEWAY_ADMIN_USERNAME"
	// AdminPasswordEnv رمز عبور مدیر اولیه را مقداردهی می‌کند.
	AdminPasswordEnv = "GATEWAY_ADMIN_PASSWORD"
	// AdminDisplayNameEnv نام نمایشی مدیر اولیه را مقداردهی می‌کند.
	AdminDisplayNameEnv = "GATEWAY_ADMIN_DISPLAY_NAME"

	// DefaultAccessTokenTTL وقتی GATEWAY_ACCESS_TOKEN_TTL تنظیم نشده باشد استفاده می‌شود.
	DefaultAccessTokenTTL = auth.DefaultAccessTokenTTL
	// DefaultRefreshTokenTTL وقتی GATEWAY_REFRESH_TOKEN_TTL تنظیم نشده باشد استفاده می‌شود.
	DefaultRefreshTokenTTL = auth.DefaultRefreshTokenTTL
	// DefaultAdminUsername وقتی GATEWAY_ADMIN_USERNAME تنظیم نشده باشد استفاده می‌شود.
	DefaultAdminUsername = "admin"
	// DefaultAdminPassword وقتی GATEWAY_ADMIN_PASSWORD تنظیم نشده باشد استفاده می‌شود.
	DefaultAdminPassword = "admin123"
	// DefaultAdminDisplayName وقتی GATEWAY_ADMIN_DISPLAY_NAME تنظیم نشده باشد استفاده می‌شود.
	DefaultAdminDisplayName = "Administrator"
	// DefaultLedgerGRPCAddr وقتی LEDGER_GRPC_ADDR تنظیم نشده یا خالی باشد استفاده می‌شود.
	DefaultLedgerGRPCAddr = "localhost:18081"
	// DefaultLedgerRPCTimeout وقتی LEDGER_RPC_TIMEOUT تنظیم نشده یا خالی باشد استفاده می‌شود.
	DefaultLedgerRPCTimeout = 5 * time.Second

	shutdownTimeout   = 5 * time.Second
	readHeaderTimeout = 5 * time.Second
)

// Config پیکربندی زمان اجرای gateway را نگه می‌دارد.
type Config struct {
	HTTPAddr         string
	DatabaseURL      string
	JWTPrivateKey    string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	AdminUsername    string
	AdminPassword    string
	AdminDisplayName string
	LedgerGRPCAddr   string
	LedgerRPCTimeout time.Duration
}

// LoadConfig پیکربندی gateway را از متغیرهای محیطی می‌خواند.
func LoadConfig() (Config, error) {
	addr := os.Getenv(HTTPAddrEnv)
	if addr == "" {
		addr = DefaultHTTPAddr
	}

	accessTTL, err := durationEnv(AccessTokenTTLEnv, DefaultAccessTokenTTL)
	if err != nil {
		return Config{}, err
	}
	refreshTTL, err := durationEnv(RefreshTokenTTLEnv, DefaultRefreshTokenTTL)
	if err != nil {
		return Config{}, err
	}
	ledgerRPCTimeout, err := durationEnv(LedgerRPCTimeoutEnv, DefaultLedgerRPCTimeout)
	if err != nil {
		return Config{}, err
	}

	ledgerAddr := os.Getenv(LedgerGRPCAddrEnv)
	if ledgerAddr == "" {
		ledgerAddr = DefaultLedgerGRPCAddr
	}

	adminUsername := os.Getenv(AdminUsernameEnv)
	if adminUsername == "" {
		adminUsername = DefaultAdminUsername
	}
	adminPassword := os.Getenv(AdminPasswordEnv)
	if adminPassword == "" {
		adminPassword = DefaultAdminPassword
	}
	adminDisplayName := os.Getenv(AdminDisplayNameEnv)
	if adminDisplayName == "" {
		adminDisplayName = DefaultAdminDisplayName
	}

	return Config{
		HTTPAddr:         addr,
		DatabaseURL:      os.Getenv(DatabaseURLEnv),
		JWTPrivateKey:    os.Getenv(JWTPrivateKeyEnv),
		AccessTokenTTL:   accessTTL,
		RefreshTokenTTL:  refreshTTL,
		AdminUsername:    adminUsername,
		AdminPassword:    adminPassword,
		AdminDisplayName: adminDisplayName,
		LedgerGRPCAddr:   ledgerAddr,
		LedgerRPCTimeout: ledgerRPCTimeout,
	}, nil
}

func durationEnv(name string, fallback time.Duration) (time.Duration, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", name, err)
	}
	if value <= 0 {
		return 0, fmt.Errorf("invalid %s: duration must be positive", name)
	}
	return value, nil
}

// App هندلر HTTP و چرخه عمر سرور gateway را در بر می‌گیرد.
type App struct {
	router http.Handler
	server *http.Server
	logger *slog.Logger
}

// New یک App برای gateway با پیکربندی، وابستگی‌ها و logger داده‌شده می‌سازد.
func New(cfg Config, store authstore.Store, signer *auth.Signer, ledger ledgerclient.API, logger *slog.Logger) (*App, error) {
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = DefaultHTTPAddr
	}
	if cfg.RefreshTokenTTL <= 0 {
		cfg.RefreshTokenTTL = DefaultRefreshTokenTTL
	}
	if logger == nil {
		logger = slog.Default()
	}
	if store == nil {
		return nil, errors.New("app: nil auth store")
	}
	if signer == nil {
		return nil, errors.New("app: nil auth signer")
	}
	if ledger == nil {
		return nil, errors.New("app: nil ledger client")
	}

	authService, err := auth.NewService(store, signer, cfg.RefreshTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("app: create auth service: %w", err)
	}
	authHandler := authcontroller.New(authService)
	userHandler := usercontroller.New(store)
	accountHandler := accountcontroller.New(ledger)
	journalHandler := journalcontroller.New(ledger)
	periodHandler := periodcontroller.New(ledger)
	reportHandler := reportcontroller.New(ledger)

	r := chi.NewRouter()
	r.Use(requestid.Middleware)
	r.Use(requestLogger(logger))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		xerror.Write(w, r, xerror.NotFound())
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		xerror.Write(w, r, xerror.MethodNotAllowed())
	})

	authMiddleware := middlewares.AuthMiddleware(store, signer.PublicKey())

	r.Get("/healthz", healthz)
	r.Post("/v1/auth/login", authHandler.Login)
	r.Post("/v1/auth/refresh", authHandler.Refresh)
	r.With(authMiddleware).Get("/v1/me", authHandler.Me)
	r.With(authMiddleware).Post("/v1/auth/logout", authHandler.Logout)
	r.With(authMiddleware).Put("/v1/me/password", authHandler.ChangePassword)

	adminOnly := []func(http.Handler) http.Handler{
		authMiddleware,
		middlewares.RequireRole(authstore.RoleAdmin),
	}
	r.With(adminOnly...).Get("/v1/users", userHandler.List)
	r.With(adminOnly...).Post("/v1/users", userHandler.Create)
	r.With(adminOnly...).Patch("/v1/users/{id}", userHandler.Update)

	ledgerMutators := []func(http.Handler) http.Handler{
		authMiddleware,
		middlewares.RequireRole(authstore.RoleAdmin, authstore.RoleAccountant),
	}
	r.With(authMiddleware).Get("/v1/accounts", accountHandler.List)
	r.With(authMiddleware).Get("/v1/accounts/{id}", accountHandler.Get)
	r.With(ledgerMutators...).Post("/v1/accounts", accountHandler.Create)
	r.With(ledgerMutators...).Post("/v1/accounts/{id}/deactivate", accountHandler.Deactivate)

	r.With(authMiddleware).Get("/v1/journals", journalHandler.List)
	r.With(authMiddleware).Get("/v1/journals/{id}", journalHandler.Get)
	r.With(ledgerMutators...).Post("/v1/journals", journalHandler.Create)
	r.With(ledgerMutators...).Post("/v1/journals/{id}/reverse", journalHandler.Reverse)

	r.With(adminOnly...).Post("/v1/period-locks", periodHandler.Lock)
	r.With(authMiddleware).Get("/v1/period-locks", periodHandler.List)

	r.With(authMiddleware).Get("/v1/reports/trial-balance", reportHandler.GetTrialBalance)
	r.With(authMiddleware).Get("/v1/accounts/{id}/ledger", reportHandler.GetAccountLedger)

	return &App{
		router: r,
		server: &http.Server{
			Addr:              cfg.HTTPAddr,
			Handler:           r,
			ReadHeaderTimeout: readHeaderTimeout,
		},
		logger: logger,
	}, nil
}

// Handler هندلر HTTP سرویس gateway را برمی‌گرداند.
func (a *App) Handler() http.Handler {
	return a.router
}

// Run تا زمان لغو ctx به HTTP سرویس می‌دهد و سپس به‌صورت graceful خاموش می‌شود.
func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		a.logger.Info("gateway listening", "addr", a.server.Addr)
		errCh <- a.server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		a.logger.Info("gateway shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := a.server.Shutdown(shutdownCtx); err != nil {
			_ = a.server.Close()
			return err
		}
		err := <-errCh
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
