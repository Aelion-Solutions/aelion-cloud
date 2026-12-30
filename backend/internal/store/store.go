// Package store owns the Postgres connection pool, schema migrations (goose)
// and the sqlc-generated query layer (subpackage db).
package store

import (
	"context"
	"embed"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	defaultMinPoolConns       int32 = 4
	defaultMinMaxPoolConns          = 32
	maxPoolConnsLimit               = 1024
	defaultConnectRetryBudget       = 15 * time.Second
	connectRetryInitialDelay        = 250 * time.Millisecond
	connectRetryMaxDelay            = 2 * time.Second
	pingAttemptTimeout              = 5 * time.Second
)

func resolveMaxPoolConns() int32 {
	fallback := min(max(defaultMinMaxPoolConns, runtime.NumCPU()*4), maxPoolConnsLimit)
	if raw := strings.TrimSpace(os.Getenv("DB_MAX_CONNS")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 32); err == nil && n > 0 && n <= maxPoolConnsLimit {
			return int32(n)
		}
	}
	return int32(fallback)
}

func resolveConnectRetryBudget(connTimeout time.Duration) time.Duration {
	budget := defaultConnectRetryBudget
	if raw := strings.TrimSpace(os.Getenv("DB_CONNECT_RETRY_TIMEOUT")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			budget = d
		} else if secs, err := strconv.Atoi(raw); err == nil && secs > 0 {
			budget = time.Duration(secs) * time.Second
		}
	}
	if connTimeout > 0 && connTimeout <= 2*time.Second && connTimeout*2 < budget {
		budget = connTimeout * 2
	}
	return budget
}

const listSchemaEnumTypesSQL = `
SELECT t.typname, t.oid, t.typarray
FROM pg_type t
JOIN pg_namespace n ON n.oid = t.typnamespace
WHERE n.nspname = ANY(current_schemas(false))
  AND t.typtype = 'e'
ORDER BY t.typname`

// registerPostgresEnumTypes discovers every custom PostgreSQL enum in the active
// schema search path and registers both the scalar enum and its "_<enum>" array
// type on the connection's TypeMap. Without this, pgx/v5 fails to encode typed
// enum slices such as []db.ServerAccessLevel, []db.JobType, and []db.JobStatus.
//
// It runs for every new connection. pgx's LoadTypes gives the same result, but
// its catalog query takes about a second of database CPU each time.
func registerPostgresEnumTypes(ctx context.Context, conn *pgx.Conn) error {
	rows, err := conn.Query(ctx, listSchemaEnumTypesSQL, pgx.QueryExecModeSimpleProtocol)
	if err != nil {
		return fmt.Errorf("discover postgres enum types: %w", err)
	}
	defer rows.Close()
	typeMap := conn.TypeMap()
	for rows.Next() {
		var name string
		var oid, arrayOID uint32
		if err := rows.Scan(&name, &oid, &arrayOID); err != nil {
			return fmt.Errorf("scan postgres enum type: %w", err)
		}
		enum := &pgtype.Type{Name: name, OID: oid, Codec: &pgtype.EnumCodec{}}
		typeMap.RegisterType(enum)
		typeMap.RegisterType(&pgtype.Type{Name: "_" + name, OID: arrayOID, Codec: &pgtype.ArrayCodec{ElementType: enum}})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate postgres enum types: %w", err)
	}
	return nil
}

func applyPoolDefaults(cfg *pgxpool.Config, databaseURL string) {
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.AfterConnect = registerPostgresEnumTypes
	if !strings.Contains(databaseURL, "pool_max_conns") {
		cfg.MaxConns = resolveMaxPoolConns()
	}
	if !strings.Contains(databaseURL, "pool_min_conns") {
		minConns := defaultMinPoolConns
		if cfg.MaxConns > 0 && minConns > cfg.MaxConns {
			minConns = cfg.MaxConns
		}
		cfg.MinConns = minConns
	}
}

func waitRetryDelay(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Store bundles the pgx pool and the generated query API.
type Store struct {
	Pool    *pgxpool.Pool
	Queries *db.Queries
}

// Connect opens the pool and pings the database with bounded startup retry.
func Connect(ctx context.Context, databaseURL string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	applyPoolDefaults(cfg, databaseURL)

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}

	budget := resolveConnectRetryBudget(cfg.ConnConfig.ConnectTimeout)
	retryCtx, retryCancel := context.WithTimeout(ctx, budget)
	defer retryCancel()

	delay := connectRetryInitialDelay
	var lastErr error
	for {
		attemptCtx, attemptCancel := context.WithTimeout(retryCtx, pingAttemptTimeout)
		lastErr = pool.Ping(attemptCtx)
		attemptCancel()
		if lastErr == nil {
			return &Store{Pool: pool, Queries: db.New(pool)}, nil
		}
		if retryCtx.Err() != nil {
			break
		}
		if !waitRetryDelay(retryCtx, delay) {
			break
		}
		delay = min(delay*2, connectRetryMaxDelay)
	}
	pool.Close()
	return nil, fmt.Errorf("ping database: %w", lastErr)
}

const migrationAdvisoryLockKey int64 = 0x61656c696f6e6d67 // "aelionmg"

// Migrate applies pending goose migrations (replaces `prisma migrate deploy`)
// serialized by a Postgres session advisory lock so concurrent multi-panel
// startups never race on DDL statements.
func (s *Store) Migrate(ctx context.Context) error {
	lockConn, err := s.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire migration lock connection: %w", err)
	}
	defer lockConn.Release()
	if _, err := lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockKey); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_, _ = lockConn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockKey)
	}()

	goose.SetBaseFS(migrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	sqlDB := stdlib.OpenDBFromPool(s.Pool)
	defer func() { _ = sqlDB.Close() }()
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		return err
	}
	// Reset pooled connections created before migrations ran so newly acquired
	// connections execute AfterConnect and register any custom enum types.
	s.Pool.Reset()
	return nil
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
