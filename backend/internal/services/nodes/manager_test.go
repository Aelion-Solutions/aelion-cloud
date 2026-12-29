package nodes

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

// fakeDB is a no-op DBTX so manager background persistence doesn't panic.
type fakeDB struct{}

func (fakeDB) Exec(context.Context, string, ...interface{}) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, nil
}

func (fakeDB) Query(context.Context, string, ...interface{}) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

type fakeRow struct{}

func (fakeRow) Scan(...interface{}) error { return pgx.ErrNoRows }

func (fakeDB) QueryRow(context.Context, string, ...interface{}) pgx.Row { return fakeRow{} }

func newTestManager() (*Manager, sessionregistry.Registry) {
	registry := sessionregistry.New()
	return NewManager(registry, db.New(fakeDB{}), nil, 0), registry
}

func snapshot(nodeID string, servers ...string) *heartbeats.Snapshot {
	return &heartbeats.Snapshot{
		NodeID:         nodeID,
		Timestamp:      time.Now(),
		RunningServers: servers,
		Allocated:      heartbeats.Resources{Memory: 1024, Cpu: 1, Disk: 2048},
		Total:          heartbeats.Resources{Memory: 8192, Cpu: 4, Disk: 100_000},
	}
}

func TestRegisterNodePreservesTrackingOnRearm(t *testing.T) {
	m, _ := newTestManager()

	m.RegisterNode("node-1")
	first := m.GetConnection("node-1")
	require.NotNil(t, first)

	m.UpdateHeartbeat("node-1", snapshot("node-1", "srv-1"))
	m.UpdateHeartbeat("node-1", snapshot("node-1", "srv-1"))

	// Reconnect keeps connectedAt and the heartbeat count/data.
	m.RegisterNode("node-1")
	rearmed := m.GetConnection("node-1")
	require.NotNil(t, rearmed)
	assert.Equal(t, first.ConnectedAt, rearmed.ConnectedAt)
	assert.Equal(t, 2, rearmed.HeartbeatCount)
	assert.Equal(t, 0, rearmed.MissedHeartbeats)
	require.NotNil(t, rearmed.LastHeartbeatData)
	assert.Equal(t, []string{"srv-1"}, rearmed.LastHeartbeatData.RunningServers)
}

func TestUpdateHeartbeatResetsMissedCount(t *testing.T) {
	m, _ := newTestManager()
	m.RegisterNode("node-1")

	m.mu.Lock()
	m.connections["node-1"].MissedHeartbeats = 2
	m.mu.Unlock()

	m.UpdateHeartbeat("node-1", snapshot("node-1", "srv-1", "srv-2"))

	conn := m.GetConnection("node-1")
	require.NotNil(t, conn)
	assert.Equal(t, 0, conn.MissedHeartbeats)
	assert.Equal(t, 1, conn.HeartbeatCount)

	hb := m.LastHeartbeat("node-1")
	require.NotNil(t, hb)
	assert.Equal(t, []string{"srv-1", "srv-2"}, hb.RunningServers)
	assert.Nil(t, m.LastHeartbeat("ghost"))
}

func TestUnregisterNodeGenerationSafety(t *testing.T) {
	m, registry := newTestManager()

	gen1 := registry.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})
	m.RegisterNode("node-1")

	// A newer session replaces the registration...
	registry.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})

	// ...so the stale generation's cleanup must not drop tracking.
	assert.False(t, m.UnregisterNode("node-1", &gen1))
	assert.NotNil(t, m.GetConnection("node-1"))
	assert.True(t, m.IsNodeConnected("node-1"))

	// Unconditional unregister removes everything.
	assert.True(t, m.UnregisterNode("node-1", nil))
	assert.Nil(t, m.GetConnection("node-1"))
	assert.False(t, m.IsNodeConnected("node-1"))

	// Second unregister on already-removed node returns false.
	assert.False(t, m.UnregisterNode("node-1", nil))
}

type countingExecDB struct {
	fakeDB
	hbExecs atomic.Int32
}

func (d *countingExecDB) Exec(_ context.Context, sql string, _ ...interface{}) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "UpdateNodeLastHeartbeat") {
		d.hbExecs.Add(1)
	}
	return pgconn.CommandTag{}, nil
}

func TestManagerNeverWritesLastHeartbeat(t *testing.T) {
	cdb := &countingExecDB{}
	reg := sessionregistry.New()
	m := NewManager(reg, db.New(cdb), nil, 0)

	reg.Register("node-hb", func(*services.ControlEvent) error { return nil }, func() {})
	m.RegisterNode("node-hb")

	// Connecting is no heartbeat: the column must stay untouched until a real one
	// arrives, and daemonservice persists that.
	for i := 0; i < 5; i++ {
		m.UpdateHeartbeat("node-hb", snapshot("node-hb", "srv-1"))
	}
	time.Sleep(30 * time.Millisecond)
	assert.Equal(t, int32(0), cdb.hbExecs.Load())
}

func TestManagerWaitHeartbeatLoop(t *testing.T) {
	m, _ := newTestManager()
	ctx, cancel := context.WithCancel(context.Background())
	m.StartHeartbeatLoop(ctx)

	// Wait expires while loop is still running.
	shortCtx, shortCancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer shortCancel()
	assert.ErrorIs(t, m.Wait(shortCtx), context.DeadlineExceeded)

	// Canceling loop context allows Wait to return nil cleanly.
	cancel()
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer waitCancel()
	assert.NoError(t, m.Wait(waitCtx))
}

func TestHeartbeatServerListMutation(t *testing.T) {
	m, _ := newTestManager()
	m.RegisterNode("node-1")
	m.UpdateHeartbeat("node-1", snapshot("node-1", "srv-1", "srv-2"))

	m.RemoveServerFromHeartbeat("node-1", "srv-1")
	assert.Equal(t, []string{"srv-2"}, m.LastHeartbeat("node-1").RunningServers)

	m.AddServerToHeartbeat("node-1", "srv-3")
	assert.Equal(t, []string{"srv-2", "srv-3"}, m.LastHeartbeat("node-1").RunningServers)

	// Duplicate add is a no-op.
	m.AddServerToHeartbeat("node-1", "srv-3")
	assert.Equal(t, []string{"srv-2", "srv-3"}, m.LastHeartbeat("node-1").RunningServers)
}

func TestInReconnectGrace(t *testing.T) {
	m, reg := newTestManager()
	now := time.Now()
	m.now = func() time.Time { return now }
	m.StartReconnectGrace(now)
	check := func(step string, want bool) {
		t.Helper()
		if got := m.InReconnectGrace("n1"); got != want {
			t.Fatalf("%s: InReconnectGrace = %v, want %v", step, got, want)
		}
	}

	check("panel just started", true)
	now = now.Add(ReconnectGrace)
	check("never came back", false)

	reg.Register("n1", func(*services.ControlEvent) error { return nil }, func() {})
	check("session open but not tracked yet", true)
	m.RegisterNode("n1")
	check("connected", true)

	m.UnregisterNode("n1", nil)
	check("dropped before the first heartbeat", false)

	m.RegisterNode("n1")
	m.UpdateHeartbeat("n1", snapshot("n1"))
	m.UnregisterNode("n1", nil)
	now = now.Add(ReconnectGrace - time.Second)
	check("gone for less than the grace", true)
	now = now.Add(time.Second)
	check("gone for the whole grace", false)
	m.StartReconnectGrace(now)
	check("panel took over", true)

	if m.InReconnectGrace("") {
		t.Fatal("servers without a node are never in grace")
	}
}

type heartbeatDB struct {
	fakeDB
	at time.Time
}

func (d *heartbeatDB) QueryRow(context.Context, string, ...interface{}) pgx.Row { return d }

func (d *heartbeatDB) Scan(dest ...interface{}) error {
	for _, v := range dest {
		// last_heartbeat is the only **time.Time that matters here.
		if p, ok := v.(**time.Time); ok {
			*p = &d.at
		}
	}
	return nil
}

func TestIsOnPeerPanel(t *testing.T) {
	now := time.Now()
	stored := &heartbeatDB{}
	reg := sessionregistry.New()
	m := NewManager(reg, db.New(stored), nil, 0)
	m.now = func() time.Time { return now }
	check := func(step string, want bool) {
		t.Helper()
		got, err := m.IsOnPeerPanel(context.Background(), "n1")
		require.NoError(t, err)
		assert.Equal(t, want, got, step)
	}

	stored.at = now.Add(-20 * time.Second)
	check("recent heartbeat, never seen here", true)
	stored.at = now.Add(-ReconnectGrace)
	check("heartbeats stopped", false)

	// The node connects here and drops: the stored heartbeat is this panel's own.
	m.RegisterNode("n1")
	stored.at = now
	m.UnregisterNode("n1", nil)
	check("last seen by this panel", false)
	stored.at = now.Add(time.Second)
	now = now.Add(20 * time.Second)
	check("moved to a peer afterwards", true)
}
