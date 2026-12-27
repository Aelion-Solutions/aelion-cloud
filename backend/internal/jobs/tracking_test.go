package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river/rivertype"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestTrackingIDFromArgs(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal(ServerStartArgs{
		ServerActionArgs: ServerActionArgs{
			Tracked:  Tracked{TrackingID: "abc-123"},
			ServerID: "srv-1",
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := trackingIDFromArgs(raw); got != "abc-123" {
		t.Fatalf("trackingIDFromArgs = %q, want abc-123", got)
	}
	if got := trackingIDFromArgs([]byte(`{"serverId":"x"}`)); got != "" {
		t.Fatalf("expected empty tracking id for legacy payload, got %q", got)
	}
}

func TestUnwrapTypedNil(t *testing.T) {
	t.Parallel()

	if got := unwrapTypedNil(nil); got != nil {
		t.Fatalf("nil interface: got %v", got)
	}

	var typedNil *common.ServiceError
	if got := unwrapTypedNil(typedNil); got != nil {
		t.Fatalf("typed-nil *ServiceError: got %v", got)
	}

	realErr := common.Err("prefetch failed", "PLUGIN_PREFETCH_FAILED")
	if got := unwrapTypedNil(realErr); !errors.Is(got, realErr) {
		t.Fatalf("real ServiceError: got %v, want %v", got, realErr)
	}

	plain := errors.New("disk full")
	if got := unwrapTypedNil(plain); !errors.Is(got, plain) {
		t.Fatalf("plain error: got %v, want %v", got, plain)
	}
}

func TestTrackingWillRetry(t *testing.T) {
	t.Parallel()

	if trackingWillRetry(1, 3) != true {
		t.Fatal("attempt 1 of 3 should retry")
	}
	if trackingWillRetry(3, 3) != false {
		t.Fatal("attempt 3 of 3 should not retry")
	}
	if trackingWillRetry(2, 2) != false {
		t.Fatal("attempt 2 of 2 should not retry")
	}
}

type trackingCtxCheckDB struct {
	mu      sync.Mutex
	execSQL []string
}

func (d *trackingCtxCheckDB) Exec(ctx context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if err := ctx.Err(); err != nil {
		return pgconn.CommandTag{}, err
	}
	d.mu.Lock()
	d.execSQL = append(d.execSQL, sql)
	d.mu.Unlock()
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *trackingCtxCheckDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (d *trackingCtxCheckDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func TestResolveTrackingRowSucceedsOnTimedOutWorkContext(t *testing.T) {
	t.Parallel()
	applog.InitTest()

	stub := &trackingCtxCheckDB{}
	q := db.New(stub)
	expiredCtx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	if expiredCtx.Err() == nil {
		t.Fatal("expected expired parent context")
	}

	jobRow := &rivertype.JobRow{ID: 42, Kind: "template_sync", Attempt: 1, MaxAttempts: 3}
	resolveTrackingRow(expiredCtx, q, applog.With("jobs"), "trk-timeout-1", jobRow, context.DeadlineExceeded)

	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.execSQL) != 1 || !strings.Contains(stub.execSQL[0], "RetryJobRow") {
		t.Fatalf("expected RetryJobRow to succeed on detached context, got %v", stub.execSQL)
	}
}
