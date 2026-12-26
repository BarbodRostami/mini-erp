package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/BarbodRostami/minierp/services/gateway/app"
	"github.com/BarbodRostami/minierp/services/gateway/pkg/db"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := app.LoadConfig()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("gateway failed to connect to database; check DATABASE_URL", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := app.New(cfg, logger).Run(ctx); err != nil {
		logger.Error("gateway stopped with error", "error", err)
		os.Exit(1)
	}
}
