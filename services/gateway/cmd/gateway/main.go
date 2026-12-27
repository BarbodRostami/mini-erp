package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/BarbodRostami/minierp/services/gateway/app"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/auth"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/authstore"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/db"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/ledgerclient"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := app.LoadConfig()
	if err != nil {
		logger.Error("gateway configuration error", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("gateway failed to connect to database; check DATABASE_URL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store, err := authstore.New(pool)
	if err != nil {
		logger.Error("gateway failed to initialize auth store", "error", err)
		os.Exit(1)
	}

	if err := auth.EnsureAdmin(ctx, store, cfg.AdminUsername, cfg.AdminPassword, cfg.AdminDisplayName); err != nil {
		logger.Error("gateway failed to ensure admin user", "error", err)
		os.Exit(1)
	}
	if cfg.AdminPassword == app.DefaultAdminPassword {
		logger.Warn("default admin password is in use; change GATEWAY_ADMIN_PASSWORD in production")
	}

	signer, err := auth.LoadSigner(cfg.JWTPrivateKey, cfg.AccessTokenTTL, logger)
	if err != nil {
		logger.Error("gateway failed to configure JWT signer", "error", err)
		os.Exit(1)
	}

	ledgerClient, err := ledgerclient.New(cfg.LedgerGRPCAddr, cfg.LedgerRPCTimeout, logger)
	if err != nil {
		logger.Error("gateway failed to configure ledger client", "error", err)
		os.Exit(1)
	}

	gateway, err := app.New(cfg, store, signer, ledgerClient, logger)
	if err != nil {
		if closeErr := ledgerClient.Close(); closeErr != nil {
			logger.Error("gateway failed to close ledger client", "error", closeErr)
		}
		logger.Error("gateway failed to initialize", "error", err)
		os.Exit(1)
	}

	runErr := gateway.Run(ctx)
	if closeErr := ledgerClient.Close(); closeErr != nil {
		logger.Error("gateway failed to close ledger client", "error", closeErr)
		if runErr == nil {
			runErr = closeErr
		}
	}
	if runErr != nil {
		logger.Error("gateway stopped with error", "error", runErr)
		os.Exit(1)
	}
}
