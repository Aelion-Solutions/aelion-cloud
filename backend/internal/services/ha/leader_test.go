package ha

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
)

type fakeRedisEntry struct {
	val       string
	expiresAt time.Time
}

type fakeRedis struct {
	mu          sync.Mutex
	data        map[string]fakeRedisEntry
	setErr      error
	evalErr     error
	renewCalls  atomic.Int32
	releaseCnt  atomic.Int32
	forceLoseOn int32
}

func newFakeRedis() *fakeRedis {
	return &fakeRedis{data: make(map[string]fakeRedisEntry)}
}

func (f *fakeRedis) SetNX(_ context.Context, key, value string, ttl time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return false, f.setErr
	}
	now := time.Now()
	if cur, ok := f.data[key]; ok && now.Before(cur.expiresAt) {
		return false, nil
	}
	f.data[key] = fakeRedisEntry{val: value, expiresAt: now.Add(ttl)}
	return true, nil
}

func (f *fakeRedis) Eval(_ context.Context, script string, keys []string, args ...any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.evalErr != nil {
		return nil, f.evalErr
	}
	key := keys[0]
	owner, _ := args[0].(string)
	now := time.Now()

	if strings.Contains(script, "PEXPIRE") {
		n := f.renewCalls.Add(1)
		if f.forceLoseOn > 0 && n >= f.forceLoseOn {
			delete(f.data, key)
			return int64(0), nil
		}
		cur, ok := f.data[key]
		if !ok || !now.Before(cur.expiresAt) || cur.val != owner {
			return int64(0), nil
		}
		ttlMs, _ := args[1].(int64)
		f.data[key] = fakeRedisEntry{val: owner, expiresAt: now.Add(time.Duration(ttlMs) * time.Millisecond)}
		return int64(1), nil
	}

	if strings.Contains(script, "DEL") {
		f.releaseCnt.Add(1)
		cur, ok := f.data[key]
		if !ok || cur.val != owner {
			return int64(0), nil
		}
		delete(f.data, key)
		return int64(1), nil
	}
	return int64(0), nil
}

func TestManager_NilAndDisabledFallback(t *testing.T) {
	applog.InitTest()
	var nilMgr *Manager
	if nilMgr.Enabled() || nilMgr.InstanceID() != "" || len(nilMgr.ActiveLocks()) != 0 {
		t.Fatalf("unexpected nil manager state")
	}
	if !nilMgr.IsLeader(LockAutoScaler) || !nilMgr.AcquireOrHold(context.Background(), LockAutoScaler, time.Second) {
		t.Fatalf("nil manager must always act as leader")
	}
	if st := nilMgr.Status(); st.Enabled || st.InstanceID != "" || st.ActiveLocks == nil || len(st.ActiveLocks) != 0 {
		t.Fatalf("unexpected nil status: %+v", st)
	}
	if err := nilMgr.Release(context.Background(), LockAutoScaler); err != nil {
		t.Fatalf("nil Release: %v", err)
	}
	if err := nilMgr.ReleaseAll(context.Background()); err != nil {
		t.Fatalf("nil ReleaseAll: %v", err)
	}

	single := NewManager(nil)
	if single.Enabled() {
		t.Fatal("expected disabled when rdb is nil")
	}
	if single.InstanceID() == "" {
		t.Fatal("expected generated instanceID")
	}
	called := false
	if !single.RunIfLeader(context.Background(), LockSchedules, time.Second, func(context.Context) { called = true }) || !called {
		t.Fatal("expected single-panel RunIfLeader to execute")
	}
}

func TestManager_MultiReplicaElectionRenewalAndReleaseAll(t *testing.T) {
	applog.InitTest()
	redis := newFakeRedis()

	p1 := NewManagerWithBackend(redis, Options{InstanceID: "panel-a"})
	p2 := NewManagerWithBackend(redis, Options{InstanceID: "panel-b"})
	defer func() {
		_ = p1.ReleaseAll(context.Background())
		_ = p2.ReleaseAll(context.Background())
	}()

	if !p1.Enabled() || p1.InstanceID() != "panel-a" {
		t.Fatalf("unexpected p1 metadata: enabled=%v id=%q", p1.Enabled(), p1.InstanceID())
	}
	if p1.AcquireOrHold(context.Background(), "  ", time.Second) || p1.IsLeader("") {
		t.Fatal("empty lock name must be rejected")
	}

	// Panel A wins autoscaler; Panel B must skip it.
	if !p1.AcquireOrHold(context.Background(), LockAutoScaler, 300*time.Millisecond) {
		t.Fatal("panel-a should acquire autoscaler lock")
	}
	if !p1.IsLeader(LockAutoScaler) {
		t.Fatal("panel-a should report IsLeader=true")
	}
	if p2.AcquireOrHold(context.Background(), LockAutoScaler, 300*time.Millisecond) {
		t.Fatal("panel-b must NOT acquire lock already held by panel-a")
	}
	if p2.IsLeader(LockAutoScaler) {
		t.Fatal("panel-b should report IsLeader=false")
	}

	// Panel B can win a different lock concurrently.
	if !p2.AcquireOrHold(context.Background(), LockSchedules, 300*time.Millisecond) {
		t.Fatal("panel-b should acquire schedules lock")
	}

	// Wait for at least one ttl/3 background renewal (100ms).
	time.Sleep(260 * time.Millisecond)
	if redis.renewCalls.Load() < 1 {
		t.Fatalf("expected >=1 background renewal, got %d", redis.renewCalls.Load())
	}

	// Check Status / ActiveLocks sorted.
	_ = p1.AcquireOrHold(context.Background(), LockBackupScheduler, 300*time.Millisecond)
	st := p1.Status()
	if !st.Enabled || st.InstanceID != "panel-a" || len(st.ActiveLocks) != 2 ||
		st.ActiveLocks[0] != LockAutoScaler || st.ActiveLocks[1] != LockBackupScheduler {
		t.Fatalf("unexpected p1 status: %+v", st)
	}

	// Release single lock lets panel-b take over immediately.
	if err := p1.Release(context.Background(), LockAutoScaler); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if p1.IsLeader(LockAutoScaler) {
		t.Fatal("panel-a should no longer be leader after Release")
	}
	if !p2.AcquireOrHold(context.Background(), LockAutoScaler, 300*time.Millisecond) {
		t.Fatal("panel-b should take over autoscaler after panel-a Release")
	}

	// ReleaseAll releases all locks and prevents further acquisitions.
	if err := p2.ReleaseAll(context.Background()); err != nil {
		t.Fatalf("ReleaseAll: %v", err)
	}
	if len(p2.ActiveLocks()) != 0 {
		t.Fatalf("expected 0 active locks after ReleaseAll, got %v", p2.ActiveLocks())
	}
	if p2.AcquireOrHold(context.Background(), LockAutoScaler, 300*time.Millisecond) {
		t.Fatal("closed manager must not acquire new locks")
	}
}

func TestManager_RedisUnavailableFallbackAndLostLeaseEviction(t *testing.T) {
	applog.InitTest()
	redis := newFakeRedis()
	redis.setErr = errors.New("connection refused")

	mgr := NewManagerWithBackend(redis, Options{InstanceID: "panel-fallback"})
	defer func() { _ = mgr.ReleaseAll(context.Background()) }()

	// Redis down in multi-panel HA mode -> fail closed (return false) to prevent split-brain.
	if mgr.AcquireOrHold(context.Background(), LockReconciliation, 300*time.Millisecond) {
		t.Fatal("expected fail-closed (false) when Redis SetNX fails in HA mode")
	}
	if len(mgr.ActiveLocks()) != 0 {
		t.Fatalf("failed acquire must not record active Redis lease, got %v", mgr.ActiveLocks())
	}

	// Redis recovers -> acquire succeeds, then simulated ownership loss evicts local lease.
	redis.setErr = nil
	redis.forceLoseOn = 1
	if !mgr.AcquireOrHold(context.Background(), LockReconciliation, 300*time.Millisecond) {
		t.Fatal("expected acquire after Redis recovery")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && mgr.IsLeader(LockReconciliation) {
		time.Sleep(25 * time.Millisecond)
	}
	if mgr.IsLeader(LockReconciliation) {
		t.Fatal("expected local lease eviction after renewal returned 0")
	}

	// Renewal error also evicts local lease cleanly.
	redis.forceLoseOn = 0
	if !mgr.AcquireOrHold(context.Background(), LockConsoleLogPruner, 300*time.Millisecond) {
		t.Fatal("expected acquire for console-log-pruner")
	}
	redis.mu.Lock()
	redis.evalErr = errors.New("redis timeout")
	redis.mu.Unlock()
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) && mgr.IsLeader(LockConsoleLogPruner) {
		time.Sleep(25 * time.Millisecond)
	}
	if mgr.IsLeader(LockConsoleLogPruner) {
		t.Fatal("expected local lease eviction after renewal error")
	}
}

func TestHelpers_LuaReplyPositiveAndSanitize(t *testing.T) {
	if !luaReplyPositive(int64(1)) || !luaReplyPositive(int(1)) || !luaReplyPositive(uint64(1)) ||
		!luaReplyPositive(float64(1)) || !luaReplyPositive(true) {
		t.Fatal("expected positive replies to be true")
	}
	if luaReplyPositive(int64(0)) || luaReplyPositive(false) || luaReplyPositive("1") || luaReplyPositive(nil) {
		t.Fatal("expected non-positive/unknown replies to be false")
	}
	if got := sanitizeIDPart("  host.name/01  "); got != "host-name-01" {
		t.Fatalf("sanitizeIDPart = %q", got)
	}
	if got := sanitizeIDPart("!!!"); got != "panel" {
		t.Fatalf("sanitizeIDPart fallback = %q", got)
	}
	if got := sanitizeLogVal("lock\r\nname"); got != "lockname" {
		t.Fatalf("sanitizeLogVal = %q", got)
	}
	if got := sanitizeIDPart(strings.Repeat("x", 80)); len(got) != 48 {
		t.Fatalf("sanitizeIDPart truncation len = %d, want 48", len(got))
	}

	// waitLeaseDone with already-cancelled context returns immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	waitLeaseDone(ctx, make(chan struct{}))
	doneCh := make(chan struct{})
	close(doneCh)
	waitLeaseDone(context.Background(), doneCh)
}

func TestManager_EdgeCasesAndErrorPaths(t *testing.T) {
	applog.InitTest()
	redis := newFakeRedis()
	m1 := NewManagerWithBackend(redis, Options{
		InstanceID: "panel-edge-1",
		KeyPrefix:  "custom:ha:",
	})
	m2 := NewManagerWithBackend(redis, Options{
		InstanceID: "panel-edge-2",
		KeyPrefix:  "custom:ha:",
	})
	defer func() {
		_ = m1.ReleaseAll(context.Background())
		_ = m2.ReleaseAll(context.Background())
	}()

	// Default TTL (<=0) + already-held fast path.
	if !m1.AcquireOrHold(context.Background(), LockMetricsCollector, 0) {
		t.Fatal("expected acquire with default TTL")
	}
	if !m1.AcquireOrHold(context.Background(), LockMetricsCollector, 50*time.Millisecond) {
		t.Fatal("expected already-held fast path to return true")
	}

	// RunIfLeader skips when another instance holds the lock.
	ran := false
	if m2.RunIfLeader(context.Background(), LockMetricsCollector, 100*time.Millisecond, func(context.Context) { ran = true }) || ran {
		t.Fatal("m2 RunIfLeader must skip lock held by m1")
	}

	// Release empty name and unheld lock are no-ops.
	if err := m1.Release(context.Background(), "  "); err != nil {
		t.Fatalf("Release empty: %v", err)
	}
	if err := m1.Release(context.Background(), "not-held"); err != nil {
		t.Fatalf("Release unheld: %v", err)
	}

	// ReleaseAll propagates eval error cleanly.
	redis.mu.Lock()
	redis.evalErr = errors.New("del failed")
	redis.mu.Unlock()
	if err := m1.ReleaseAll(context.Background()); err == nil {
		t.Fatal("expected ReleaseAll to return release error")
	}
}

func TestManager_LeaseFencedContextCancelledOnLossAndError(t *testing.T) {
	applog.InitTest()

	t.Run("ownership_loss_cancels_child_context", func(t *testing.T) {
		redis := newFakeRedis()
		redis.forceLoseOn = 1
		mgr := NewManagerWithBackend(redis, Options{InstanceID: "panel-fence-1"})
		defer func() { _ = mgr.ReleaseAll(context.Background()) }()

		leaseCtx, releaseLease, ok := mgr.AcquireOrHoldContext(context.Background(), LockAutoScaler, 300*time.Millisecond)
		if !ok {
			t.Fatal("expected initial acquire to succeed")
		}
		defer releaseLease()

		select {
		case <-leaseCtx.Done():
			// Expected: renewal returned 0 and cancelled leaseCtx immediately.
		case <-time.After(1500 * time.Millisecond):
			t.Fatal("expected leaseCtx to cancel immediately on ownership loss")
		}
	})

	t.Run("renewal_error_cancels_RunIfLeader_context", func(t *testing.T) {
		redis := newFakeRedis()
		mgr := NewManagerWithBackend(redis, Options{InstanceID: "panel-fence-2"})
		defer func() { _ = mgr.ReleaseAll(context.Background()) }()

		cancelled := make(chan struct{})
		ran := mgr.RunIfLeader(context.Background(), LockBackupScheduler, 300*time.Millisecond, func(leaseCtx context.Context) {
			redis.mu.Lock()
			redis.evalErr = errors.New("redis failover")
			redis.mu.Unlock()
			select {
			case <-leaseCtx.Done():
				close(cancelled)
			case <-time.After(1500 * time.Millisecond):
			}
		})
		if !ran {
			t.Fatal("expected RunIfLeader to execute")
		}
		select {
		case <-cancelled:
		default:
			t.Fatal("expected RunIfLeader lease context to cancel on renewal error")
		}
	})
}
