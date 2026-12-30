package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	checkServicesTimeout = 10 * time.Second
	// Migrations use NULLS NOT DISTINCT.
	minPostgresVersion = 150000
)

// runCheckServices signs in to DATABASE_URL and REDIS_URL once, without the
// retries of a normal start. The installer uses it before it saves a new
// address. An address that is not set is skipped.
func runCheckServices(out io.Writer) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*checkServicesTimeout)
	defer cancel()
	if url := os.Getenv("DATABASE_URL"); url != "" {
		if err := checkPostgres(ctx, url); err != nil {
			return fmt.Errorf("PostgreSQL: %w", err)
		}
		_, _ = fmt.Fprintln(out, "PostgreSQL can be used")
	}
	if url := os.Getenv("REDIS_URL"); url != "" {
		if err := checkRedis(ctx, url); err != nil {
			return fmt.Errorf("Redis: %w", err) //nolint:staticcheck // product name
		}
		_, _ = fmt.Fprintln(out, "Redis can be used")
	}
	return nil
}

func checkPostgres(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, checkServicesTimeout)
	defer cancel()
	// The panel uses a pool, whose URL can also hold pool_* settings.
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return err
	}
	conn, err := pgx.ConnectConfig(ctx, cfg.ConnConfig)
	if err != nil {
		return errors.New(hidePassword(err.Error(), cfg.ConnConfig.Password))
	}
	defer func() { _ = conn.Close(context.Background()) }()

	var version int
	var canCreate, migrated bool
	err = conn.QueryRow(ctx, `SELECT current_setting('server_version_num')::int,
		coalesce(has_schema_privilege(current_user, current_schema(), 'CREATE'), false),
		to_regclass('goose_db_version') IS NOT NULL`).Scan(&version, &canCreate, &migrated)
	if err != nil {
		return err
	}
	if version < minPostgresVersion {
		return fmt.Errorf("version %d is too old, the panel needs %d or newer", version/10000, minPostgresVersion/10000)
	}
	if !canCreate && !migrated {
		return errors.New("the user may not create tables in this database, make it the owner of the database")
	}
	return nil
}

var passwordSetting = regexp.MustCompile(`password=\S+`)

func hidePassword(message, password string) string {
	if password != "" {
		message = strings.ReplaceAll(message, password, "[hidden]")
	}
	// A malformed key=value address is taken as a host name and repeated.
	return passwordSetting.ReplaceAllString(message, "password=[hidden]")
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
