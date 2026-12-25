package groups

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type slowScalerStubDB struct {
	delay     time.Duration
	onQueryMu sync.Mutex
	onQuery   func()
}

func (s *slowScalerStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (s *slowScalerStubDB) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	s.onQueryMu.Lock()
	cb := s.onQuery
	s.onQueryMu.Unlock()
	if cb != nil {
		cb()
	}
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return &grpRows{}, nil
}

func (s *slowScalerStubDB) QueryRow(context.Context, string, ...any) pgx.Row {
	return roRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

// TestAutoScalerStartStopRaceAndNoNilPanic reproduces Reliability P0-6:
// stopping AutoScaler while evaluateAllGroups is actively running previously
// raced on unlocked a.timer.C / a.stop and panicked with a nil-pointer deref.
func TestAutoScalerStartStopRaceAndNoNilPanic(t *testing.T) {
	applog.InitTest()
	evalEntered := make(chan struct{}, 1)
	stub := &slowScalerStubDB{
		delay: 15 * time.Millisecond,
		onQuery: func() {
			select {
			case evalEntered <- struct{}{}:
			default:
			}
		},
	}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, nil, 0)
	svc := NewService(q, mgr, nil, nil, nil, nil, nil, nil, nil, nil)
	scaler := svc.Scaler()

	// 1. Deterministic repro: Start -> wait until inside evaluateAllGroups -> Stop immediately.
	ctx := context.Background()
	scaler.Start(ctx, 2*time.Millisecond)
	select {
	case <-evalEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for evaluateAllGroups to enter")
	}
	scaler.Stop()
	// Calling Stop twice is a safe no-op.
	scaler.Stop()

	// 2. High-frequency concurrent Start/Stop/ctx.Cancel/TriggerForGroup stress test under -race.
	stub.delay = 2 * time.Millisecond
	stub.onQueryMu.Lock()
	stub.onQuery = nil
	stub.onQueryMu.Unlock()

	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		runCtx, runCancel := context.WithCancel(context.Background())
		scaler.Start(runCtx, time.Millisecond)

		wg.Add(3)
		go func() {
			defer wg.Done()
			scaler.TriggerForGroup("grp-stress", "crash")
		}()
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration(i%3) * time.Millisecond)
			scaler.Stop()
		}()
		go func() {
			defer wg.Done()
			time.Sleep(time.Duration((i+1)%3) * time.Millisecond)
			runCancel()
		}()
		wg.Wait()
	}
	scaler.Stop()

	// 3. Restart safety: cancelling old ctx after Stop+Start must NOT stop the new instance.
	ctx1, cancel1 := context.WithCancel(context.Background())
	scaler.Start(ctx1, 50*time.Millisecond)
	scaler.Stop()

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	scaler.Start(ctx2, 50*time.Millisecond)
	cancel1()
	time.Sleep(10 * time.Millisecond)

	scaler.mu.Lock()
	stillRunning := scaler.timer != nil && scaler.stop != nil
	scaler.mu.Unlock()
	if !stillRunning {
		t.Fatal("cancelling previous context stopped restarted AutoScaler instance")
	}
	scaler.Stop()
}
