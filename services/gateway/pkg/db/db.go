// Package db ابزارهای اتصال PostgreSQL را برای gateway فراهم می‌کند.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PingTimeout حداکثر زمان مجاز برای بررسی اتصال دیتابیس است.
const PingTimeout = 5 * time.Second

// Open یک استخر اتصال pgx برای databaseURL می‌سازد و اتصال را با یک ping محدود
// به PingTimeout بررسی می‌کند. اگر ping شکست بخورد استخر بسته می‌شود.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is empty")
	}

	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, PingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}
