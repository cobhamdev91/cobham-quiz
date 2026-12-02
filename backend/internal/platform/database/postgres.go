// Package database manages PostgreSQL connection pooling and schema migrations.
package database

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/config"
	"github.com/cobhamdev91/cobham-quiz/backend/internal/platform/database/sqlcgen"
)

// NewPool creates and verifies a PostgreSQL pgxpool connection pool using default sizing.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return NewPoolWithConfig(ctx, databaseURL, config.DefaultDatabaseConfig())
}

// NewPoolWithConfig creates and verifies a PostgreSQL pgxpool connection pool tuned by poolCfg.
func NewPoolWithConfig(ctx context.Context, databaseURL string, poolCfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	defaults := config.DefaultDatabaseConfig()
	if poolCfg.MaxConns > 0 {
		defaults.MaxConns = poolCfg.MaxConns
	}
	if poolCfg.MinConns > 0 {
		defaults.MinConns = poolCfg.MinConns
	}
	if poolCfg.MaxConnLifetime > 0 {
		defaults.MaxConnLifetime = poolCfg.MaxConnLifetime
	}
	if poolCfg.MaxConnIdleTime > 0 {
		defaults.MaxConnIdleTime = poolCfg.MaxConnIdleTime
	}
	cfg.MaxConns = defaults.MaxConns
	cfg.MinConns = defaults.MinConns
	cfg.MaxConnLifetime = defaults.MaxConnLifetime
	cfg.MaxConnIdleTime = defaults.MaxConnIdleTime

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

// NewQueries constructs a sqlcgen.Queries bound to a pool or transaction.
func NewQueries(db sqlcgen.DBTX) *sqlcgen.Queries {
	return sqlcgen.New(db)
}
