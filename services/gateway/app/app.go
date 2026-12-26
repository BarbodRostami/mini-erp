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

	authcontroller "github.com/BarbodRostami/minierp/services/gateway/controllers/auth_controller"
	"github.com/BarbodRostami/minierp/services/gateway/controllers/middlewares"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/requestid"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/xerror"
)

const (
	// DefaultHTTPAddr is used when GATEWAY_HTTP_ADDR is unset or empty.
	DefaultHTTPAddr = ":18080"
	// HTTPAddrEnv overrides the gateway HTTP listen address.
	HTTPAddrEnv = "GATEWAY_HTTP_ADDR"
	// DatabaseURLEnv holds the PostgreSQL connection URL for the gateway.
	DatabaseURLEnv = "DATABASE_URL"
	// JWTPrivateKeyEnv holds an optional base64-encoded 32-byte Ed25519 seed.
	JWTPrivateKeyEnv = "GATEWAY_JWT_PRIVATE_KEY"
	// AccessTokenTTLEnv overrides the access token lifetime.
	AccessTokenTTLEnv = "GATEWAY_ACCESS_TOKEN_TTL"
	// RefreshTokenTTLEnv overrides the refresh token lifetime.
	RefreshTokenTTLEnv = "GATEWAY_REFRESH_TOKEN_TTL"
	// AdminUsernameEnv seeds the initial admin username.
	AdminUsernameEnv = "GATEWAY_ADMIN_USERNAME"
	// AdminPasswordEnv seeds the initial admin password.
	AdminPasswordEnv = "GATEWAY_ADMIN_PASSWORD"
	// AdminDisplayNameEnv seeds the initial admin display name.
	AdminDisplayNameEnv = "GATEWAY_ADMIN_DISPLAY_NAME"

	// DefaultAccessTokenTTL is used when GATEWAY_ACCESS_TOKEN_TTL is unset.
	DefaultAccessTokenTTL = auth.DefaultAccessTokenTTL
	// DefaultRefreshTokenTTL is used when GATEWAY_REFRESH_TOKEN_TTL is unset.
	DefaultRefreshTokenTTL = auth.DefaultRefreshTokenTTL
	// DefaultAdminUsername is used when GATEWAY_ADMIN_USERNAME is unset.
	DefaultAdminUsername = "admin"
	// DefaultAdminPassword is used when GATEWAY_ADMIN_PASSWORD is unset.
	DefaultAdminPassword = "admin123"
	// DefaultAdminDisplayName is used when GATEWAY_ADMIN_DISPLAY_NAME is unset.
	DefaultAdminDisplayName = "Administrator"

	shutdownTimeout   = 5 * time.Second
	readHeaderTimeout = 5 * time.Second
)

// Config holds the gateway runtime configuration.
type Config struct {
	HTTPAddr         string
	DatabaseURL      string
	JWTPrivateKey    string
	AccessTokenTTL   time.Duration
	RefreshTokenTTL  time.Duration
	AdminUsername    string
	AdminPassword    string
	AdminDisplayName string
}

// LoadConfig reads gateway configuration from the environment.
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

// App wraps the gateway HTTP handler and server lifecycle.
type App struct {
	router http.Handler
	server *http.Server
	logger *slog.Logger
}

// New creates a gateway App with the given config, dependencies and logger.
func New(cfg Config, store authstore.Store, signer *auth.Signer, logger *slog.Logger) (*App, error) {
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

	authService, err := auth.NewService(store, signer, cfg.RefreshTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("app: create auth service: %w", err)
	}
	authHandler := authcontroller.New(authService)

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

// Handler returns the gateway HTTP handler.
func (a *App) Handler() http.Handler {
	return a.router
}

// Run serves HTTP until ctx is canceled, then shuts down gracefully.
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
