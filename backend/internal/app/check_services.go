package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

const (
	checkServicesTimeout = 10 * time.Second
	// Migrations use NULLS NOT DISTINCT.
	minPostgresVersion = 150000
)

// runCheckServices signs in to DATABASE_URL and REDIS_URL once, without the
// retries of a normal start. The installer uses it before it saves them.
func runCheckServices(out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*checkServicesTimeout)
	defer cancel()
	if err := checkPostgres(ctx, os.Getenv("DATABASE_URL")); err != nil {
		return fmt.Errorf("PostgreSQL: %w", err)
	}
	if err := checkRedis(ctx, os.Getenv("REDIS_URL")); err != nil {
		return fmt.Errorf("Redis: %w", err) //nolint:staticcheck // product name
	}
	_, _ = fmt.Fprintln(out, "PostgreSQL and Redis can be used")
	return nil
}

func checkPostgres(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, checkServicesTimeout)
	defer cancel()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()

	var version int
	var canCreate bool
	err = conn.QueryRow(ctx, `SELECT current_setting('server_version_num')::int,
		coalesce(has_schema_privilege(current_user, current_schema(), 'CREATE'), false)`).Scan(&version, &canCreate)
	if err != nil {
		return err
	}
	if version < minPostgresVersion {
		return fmt.Errorf("version %d is too old, the panel needs %d or newer", version/10000, minPostgresVersion/10000)
	}
	if !canCreate {
		return errors.New("the user may not create tables in this database, make it the owner of the database")
	}
	return nil
}

func checkRedis(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, checkServicesTimeout)
	defer cancel()
	opts, err := redis.ParseURL(url)
	if err != nil {
		// The parser's message can repeat the password.
		return errors.New("the address is not a valid Redis URL")
	}
	opts.MaxRetries = -1
	client := redis.NewClient(opts)
	defer func() { _ = client.Close() }()
	return client.Ping(ctx).Err()
}
