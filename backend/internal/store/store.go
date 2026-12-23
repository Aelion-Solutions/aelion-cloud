// Package store owns the Postgres connection pool, schema migrations (goose)
// and the sqlc-generated query layer (subpackage db).
package store

import (
	"context"
	"embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store bundles the pgx pool and the generated query API.
type Store struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
}

// Connect opens the pool and pings the database.
func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{Pool: pool, Queries: db.New(pool)}, nil
}

// Migrate applies pending goose migrations (replaces `prisma migrate deploy`).
func (s *Store) Migrate(ctx context.Context) error {
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	sqlDB := stdlib.OpenDBFromPool(s.Pool)
	defer func() { _ = sqlDB.Close() }()
	return goose.UpContext(ctx, sqlDB, "migrations")
}

// MigrateDown rolls back the latest goose migration (used by integration tests).
func (s *Store) MigrateDown(ctx context.Context) error {
	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	sqlDB := stdlib.OpenDBFromPool(s.Pool)
	defer func() { _ = sqlDB.Close() }()
	return goose.DownContext(ctx, sqlDB, "migrations")
}

// Close releases the pool.
func (s *Store) Close() {
	s.Pool.Close()
}
