package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"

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

	shutdownTimeout   = 5 * time.Second
	readHeaderTimeout = 5 * time.Second
)

// Config holds the gateway runtime configuration.
type Config struct {
	HTTPAddr    string
	DatabaseURL string
}

// LoadConfig reads gateway configuration from the environment.
func LoadConfig() Config {
	addr := os.Getenv(HTTPAddrEnv)
	if addr == "" {
		addr = DefaultHTTPAddr
	}
	return Config{
		HTTPAddr:    addr,
		DatabaseURL: os.Getenv(DatabaseURLEnv),
	}
}

// App wraps the gateway HTTP handler and server lifecycle.
type App struct {
	router http.Handler
	server *http.Server
	logger *slog.Logger
}

// New creates a gateway App with the given config and logger.
func New(cfg Config, logger *slog.Logger) *App {
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = DefaultHTTPAddr
	}
	if logger == nil {
		logger = slog.Default()
	}

	r := chi.NewRouter()
	r.Use(requestid.Middleware)
	r.Use(requestLogger(logger))

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		xerror.Write(w, r, xerror.NotFound())
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		xerror.Write(w, r, xerror.MethodNotAllowed())
	})

	r.Get("/healthz", healthz)

	return &App{
		router: r,
		server: &http.Server{
			Addr:              cfg.HTTPAddr,
			Handler:           r,
			ReadHeaderTimeout: readHeaderTimeout,
		},
		logger: logger,
	}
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
