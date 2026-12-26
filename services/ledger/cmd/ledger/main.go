package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/BarbodRostami/minierp/services/ledger/app"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/db"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledger"
	"github.com/BarbodRostami/minierp/services/ledger/pkg/ledgerstore"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := app.LoadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("ledger failed to connect to database; check DATABASE_URL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store, err := ledgerstore.New(pool)
	if err != nil {
		logger.Error("ledger failed to initialize store", "error", err)
		os.Exit(1)
	}
	service, err := ledger.NewService(store, cfg.BaseCurrency)
	if err != nil {
		logger.Error("ledger failed to initialize service", "error", err)
		os.Exit(1)
	}
	server, err := app.New(cfg, service, logger)
	if err != nil {
		logger.Error("ledger failed to initialize app", "error", err)
		os.Exit(1)
	}
	if err := server.Run(ctx); err != nil {
		logger.Error("ledger stopped with error", "error", err)
		os.Exit(1)
	}
}
