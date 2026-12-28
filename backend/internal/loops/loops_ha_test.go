package loops

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestStartNeverOverlapsInitialAndPeriodicTicks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		active     atomic.Int32
		maxActive  atomic.Int32
		executions atomic.Int32
	)
	Start(ctx, 15*time.Millisecond, func(context.Context) {
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		// Deliberately sleep longer than the 15ms interval.
		time.Sleep(45 * time.Millisecond)
		active.Add(-1)
		if executions.Add(1) >= 2 {
			cancel()
		}
	})

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	if err := Wait(waitCtx); err != nil {
		t.Fatalf("loops.Wait: %v", err)
	}
	if maxActive.Load() != 1 {
		t.Fatalf("expected zero overlap (maxActive=1), got %d", maxActive.Load())
	}
	if executions.Load() < 2 {
		t.Fatalf("expected >= 2 executions, got %d", executions.Load())
	}
}

type reconTestDB struct {
	listActiveErr     error
	offlineQueryCalls atomic.Int32
}

func (d *reconTestDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK"), nil
}

func (d *reconTestDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListRecentlyActiveNodeIDs") && d.listActiveErr != nil {
		return nil, d.listActiveErr
	}
	if strings.Contains(sql, "ListDistinctOfflineGroupNodeIDs") {
		d.offlineQueryCalls.Add(1)
	}
	return nil, errors.New("unexpected query")
}

func (d *reconTestDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return nil
}

func TestReconciliationTickFailsClosedOnClusterLivenessError(t *testing.T) {
	applog.InitTest()
	stub := &reconTestDB{listActiveErr: errors.New("postgres down")}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	grpSvc := groups.NewService(q, mgr, nil, nil, nil, nil, nil, nil, nil, nil)
	rec := NewReconciliation(mgr, nil, grpSvc, groups.NewNodeLifecycle(grpSvc))
	rec.SetStartupGrace(0)

	rec.tick(context.Background())

	if got := stub.offlineQueryCalls.Load(); got != 0 {
		t.Fatalf("reconciliation must fail closed and skip offline purge on DB error, got %d offline queries", got)
	}
}
