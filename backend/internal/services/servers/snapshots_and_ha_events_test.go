package servers

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type stubOffsiteUploader struct {
	res OffsiteUploadResult
}

func (u stubOffsiteUploader) Upload(context.Context, OffsiteUploadRequest) OffsiteUploadResult {
	return u.res
}

func TestSyncOffsiteForSnapshotPropagatesUploadFailure(t *testing.T) {
	t.Parallel()
	q := db.New(&countingEventsDB{})
	target := "s3"
	errMsg := "S3 access denied"
	err := SyncOffsiteForSnapshot(context.Background(), q, stubOffsiteUploader{
		res: OffsiteUploadResult{
			Success: false,
			Status:  "FAILED",
			Error:   &errMsg,
		},
	}, SyncOffsiteInput{
		ServerID:       "srv-1",
		SnapshotID:     "snap-1",
		OffsiteEnabled: true,
		OffsiteTarget:  &target,
	})
	if err == nil || !strings.Contains(err.Error(), "S3 access denied") {
		t.Fatalf("SyncOffsiteForSnapshot error = %v, want S3 access denied", err)
	}

	okErr := SyncOffsiteForSnapshot(context.Background(), q, stubOffsiteUploader{
		res: OffsiteUploadResult{
			Success: true,
			Status:  "SYNCED",
		},
	}, SyncOffsiteInput{
		ServerID:       "srv-1",
		SnapshotID:     "snap-1",
		OffsiteEnabled: true,
		OffsiteTarget:  &target,
	})
	if okErr != nil {
		t.Fatalf("expected nil on successful offsite upload, got %v", okErr)
	}
}

type nonLeaderBackend struct{}

func (nonLeaderBackend) SetNX(context.Context, string, string, time.Duration) (bool, error) {
	return false, nil
}
func (nonLeaderBackend) Eval(context.Context, string, []string, ...any) (any, error) {
	return int64(0), nil
}

func TestOnNodeConnectSyncSkipsPurgeOnNonLeaderHAReplica(t *testing.T) {
	applog.InitTest()
	q := db.New(&countingEventsDB{})
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, nil, events.NopPublisher{})
	ev.SetStartupGrace(0)

	purger := &spyOfflinePurger{}
	ev.SetGroupHooks(nil, nil, purger)

	leader := ha.NewManagerWithBackend(nonLeaderBackend{}, ha.Options{InstanceID: "standby-replica"})
	defer func() { _ = leader.ReleaseAll(context.Background()) }()
	ev.SetLeader(leader)

	if err := ev.OnNodeConnectSync(context.Background(), "node-a", nil); err != nil {
		t.Fatalf("OnNodeConnectSync: %v", err)
	}
	if got := purger.calls.Load(); got != 0 {
		t.Fatalf("non-leader HA replica must skip PurgeOfflineEphemeral, got %d calls", got)
	}
}

type orderedPlayerPersistDB struct {
	mu          sync.Mutex
	persisted   []int32
	firstBlock  chan struct{}
	firstHit    atomic.Bool
	inFlight    atomic.Int32
	maxInFlight atomic.Int32
}

func (d *orderedPlayerPersistDB) Exec(_ context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "PersistPlayerCountIfChanged") || strings.Contains(sql, "current_players") {
		cur := d.inFlight.Add(1)
		for {
			prev := d.maxInFlight.Load()
			if cur <= prev || d.maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer d.inFlight.Add(-1)

		if d.firstHit.CompareAndSwap(false, true) {
			<-d.firstBlock
		}
		count, _ := args[1].(int32)
		d.mu.Lock()
		d.persisted = append(d.persisted, count)
		d.mu.Unlock()
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *orderedPlayerPersistDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &srvRows{}, nil
}

func (d *orderedPlayerPersistDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	if strings.Contains(sql, "FindServerIDOnNode") {
		return srvRow{scan: func(dest ...any) error { *dest[0].(*string) = args[0].(string); return nil }}
	}
	return srvRow{scan: func(...any) error { return errors.New("unexpected") }}
}

func TestOnServerStatsCoalescesPlayerCountWritesInOrder(t *testing.T) {
	applog.InitTest()
	stub := &orderedPlayerPersistDB{firstBlock: make(chan struct{})}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, nil, events.NopPublisher{})

	ctx := context.Background()
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 1})
	// Wait until first persist starts and blocks.
	deadline := time.Now().Add(time.Second)
	for !stub.firstHit.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	// Rapidly emit intermediate and final 0 counts while first write is in flight.
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 5})
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 0})
	close(stub.firstBlock)

	// Wait until worker drains to final 0.
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		stub.mu.Lock()
		done := len(stub.persisted) >= 2 && stub.persisted[len(stub.persisted)-1] == 0
		stub.mu.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if got := stub.maxInFlight.Load(); got != 1 {
		t.Fatalf("expected strictly serialized per-server writes (maxInFlight=1), got %d", got)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if len(stub.persisted) == 0 || stub.persisted[len(stub.persisted)-1] != 0 {
		t.Fatalf("expected final persisted player count = 0, got sequence %v", stub.persisted)
	}
}
