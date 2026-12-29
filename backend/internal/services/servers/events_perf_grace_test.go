package servers

import (
	"context"
	"fmt"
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
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type serverUpdateRecorder struct {
	events.NopPublisher
	updates atomic.Int32
}

func (r *serverUpdateRecorder) PublishServerUpdated(string) { r.updates.Add(1) }

type countingEventsDB struct {
	mu              sync.Mutex
	onNode          map[string]bool
	withGroup       map[string]db.GetServerByIDWithGroupRow
	serversByID     map[string]db.Server
	findOnNodeCalls atomic.Int32
	persistPlayers  atomic.Int32
}

func (d *countingEventsDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "PersistPlayerCountIfChanged") || strings.Contains(sql, "current_players") {
		d.persistPlayers.Add(1)
	}
	return pgconn.NewCommandTag("UPDATE 1"), nil
}

func (d *countingEventsDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &srvRows{}, nil
}

func (d *countingEventsDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case strings.Contains(sql, "FindServerIDOnNode"):
		d.findOnNodeCalls.Add(1)
		key := args[0].(string) + ":" + args[1].(string)
		if !d.onNode[key] {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { *dest[0].(*string) = args[0].(string); return nil }}
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		row, ok := d.withGroup[args[0].(string)]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	case strings.Contains(sql, "GetServerByID"):
		row, ok := d.serversByID[args[0].(string)]
		if !ok {
			return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
		}
		return srvRow{scan: func(dest ...any) error { return scanSrvStruct(row, dest) }}
	default:
		return srvRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyOfflinePurger struct {
	calls atomic.Int32
}

func (s *spyOfflinePurger) PurgeOfflineEphemeral(context.Context, []string) error {
	s.calls.Add(1)
	return nil
}

func TestOnServerStatsCachesLookupAndDedupsPlayerPersist(t *testing.T) {
	applog.InitTest()
	stub := &countingEventsDB{
		onNode: map[string]bool{"srv-1:n1": true},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	stats := NewStatsCache()
	pub := &serverUpdateRecorder{}
	ev := NewEvents(q, mgr, stats, nil, console.New(q), nil, nil, nil, nil, pub)

	var invalidated atomic.Int32
	ev.SetFleetCacheInvalidator(func() { invalidated.Add(1) })

	ctx := context.Background()
	for i := 0; i < 5; i++ {
		ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 7})
	}
	// Wait briefly for the single async PersistPlayerCountIfChanged goroutine.
	deadline := time.Now().Add(2 * time.Second)
	for stub.persistPlayers.Load() < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	// Give any spurious extra goroutines a moment to land.
	time.Sleep(30 * time.Millisecond)

	if got := stub.findOnNodeCalls.Load(); got != 1 {
		t.Fatalf("FindServerIDOnNode calls = %d, want 1 (cached)", got)
	}
	if got := stub.persistPlayers.Load(); got != 1 {
		t.Fatalf("PersistPlayerCountIfChanged calls = %d, want 1 (deduped)", got)
	}
	if got := invalidated.Load(); got != 1 {
		t.Fatalf("fleet invalidations = %d, want 1", got)
	}

	// Player count change triggers a second persist + fleet invalidation.
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-1", Players: 8})
	deadline = time.Now().Add(2 * time.Second)
	for stub.persistPlayers.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := stub.persistPlayers.Load(); got != 2 {
		t.Fatalf("PersistPlayerCountIfChanged after change = %d, want 2", got)
	}
	if got := invalidated.Load(); got != 2 {
		t.Fatalf("fleet invalidations after change = %d, want 2", got)
	}
	// Open server lists learn about each stored count.
	deadline = time.Now().Add(2 * time.Second)
	for pub.updates.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := pub.updates.Load(); got != 2 {
		t.Fatalf("published server updates = %d, want 2", got)
	}
}

func TestOnNodeConnectSyncStartupGraceAndMultiNodeSafety(t *testing.T) {
	applog.InitTest()
	q := db.New(&countingEventsDB{})
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, nil, events.NopPublisher{})

	purger := &spyOfflinePurger{}
	ev.SetGroupHooks(nil, nil, purger)

	now := time.Date(2026, 12, 26, 4, 0, 0, 0, time.UTC)
	ev.startedAt = now
	ev.startupGrace = 60 * time.Second
	ev.now = func() time.Time { return now.Add(15 * time.Second) }

	// During startup grace: Node A reconnecting must NOT purge offline Node B's ephemeral servers.
	if err := ev.OnNodeConnectSync(context.Background(), "node-a", nil); err != nil {
		t.Fatalf("OnNodeConnectSync in grace: %v", err)
	}
	if got := purger.calls.Load(); got != 0 {
		t.Fatalf("PurgeOfflineEphemeral calls during startup grace = %d, want 0", got)
	}

	// After startup grace elapses: PurgeOfflineEphemeral runs normally.
	ev.now = func() time.Time { return now.Add(65 * time.Second) }
	if err := ev.OnNodeConnectSync(context.Background(), "node-a", nil); err != nil {
		t.Fatalf("OnNodeConnectSync post grace: %v", err)
	}
	if got := purger.calls.Load(); got != 1 {
		t.Fatalf("PurgeOfflineEphemeral calls after startup grace = %d, want 1", got)
	}
}

func TestOnServerDeletedClearsCachesAndBoundsOrphanWarned(t *testing.T) {
	applog.InitTest()
	stub := &countingEventsDB{onNode: map[string]bool{"srv-del:n1": true}}
	q := db.New(stub)
	reg := sessionregistry.New()
	mgr := nodes.NewManager(reg, q, nil, 0)
	stats := NewStatsCache()
	ev := NewEvents(q, mgr, stats, nil, console.New(q), nil, nil, nil, nil, events.NopPublisher{})

	var invalidated atomic.Int32
	ev.SetFleetCacheInvalidator(func() { invalidated.Add(1) })

	ctx := context.Background()
	ev.OnServerStats(ctx, "n1", &types.ServerStats{ServerId: "srv-del", Players: 3})
	if stats.Get("srv-del") == nil {
		t.Fatal("expected stats cached before delete")
	}

	// Fill orphanWarned past maxOrphanWarnedPerNode and verify cap holds.
	for i := 0; i < maxOrphanWarnedPerNode+20; i++ {
		ev.warnOrphanServerOnce(ctx, "n1", fmt.Sprintf("orphan-%d", i), "orphan")
	}
	ev.mu.Lock()
	for _, tm := range ev.orphanSweep {
		tm.Stop()
	}
	warnedCount := len(ev.orphanWarned["n1"])
	ev.mu.Unlock()
	if warnedCount > maxOrphanWarnedPerNode {
		t.Fatalf("orphanWarned exceeded bound: got %d > %d", warnedCount, maxOrphanWarnedPerNode)
	}

	ev.OnServerDeleted("srv-del")
	if stats.Get("srv-del") != nil {
		t.Fatal("expected StatsCache cleared on OnServerDeleted")
	}
	ev.mu.Lock()
	_, cachedAfterDelete := ev.nodeServerCache["n1"]["srv-del"]
	ev.mu.Unlock()
	if cachedAfterDelete {
		t.Fatal("expected nodeServerCache entry cleared on OnServerDeleted")
	}

	// Disconnect clears per-node maps completely.
	ev.OnNodeDisconnected("n1")
	ev.mu.Lock()
	_, hasWarned := ev.orphanWarned["n1"]
	_, hasCache := ev.nodeServerCache["n1"]
	ev.mu.Unlock()
	if hasWarned || hasCache {
		t.Fatal("expected per-node orphanWarned and nodeServerCache cleared on disconnect")
	}
}

type orderRecordingHooks struct {
	mu    sync.Mutex
	order []string
}

func (h *orderRecordingHooks) ProvisionEnvironment(context.Context, string) map[string]string {
	return nil
}
func (h *orderRecordingHooks) EnsureRuntimeConfig(context.Context, string) error {
	h.mu.Lock()
	h.order = append(h.order, "aero")
	h.mu.Unlock()
	return nil
}
func (h *orderRecordingHooks) InstallAllOnDaemon(context.Context, string) error {
	h.mu.Lock()
	h.order = append(h.order, "plugins")
	h.mu.Unlock()
	return nil
}
func (h *orderRecordingHooks) SyncBeforeStart(context.Context, string) error {
	h.mu.Lock()
	h.order = append(h.order, "modules")
	h.mu.Unlock()
	return nil
}
func (h *orderRecordingHooks) EnsureChildForwarding(context.Context, string) error {
	h.mu.Lock()
	h.order = append(h.order, "forwarding")
	h.mu.Unlock()
	return nil
}

func TestHandleProvisionCompleteStartsServerAfterHooks(t *testing.T) {
	applog.InitTest()
	hooks := &orderRecordingHooks{}
	stub := &countingEventsDB{
		onNode: map[string]bool{"srv-prov:n1": true},
		withGroup: map[string]db.GetServerByIDWithGroupRow{
			"srv-prov": {
				ID:        "srv-prov",
				Name:      "ProvSrv",
				NodeID:    "n1",
				Status:    db.ServerStatusPROVISIONING,
				AutoStart: true,
			},
		},
		serversByID: map[string]db.Server{
			"srv-prov": {
				ID:        "srv-prov",
				Name:      "ProvSrv",
				NodeID:    "n1",
				Port:      25565,
				Memory:    1024,
				AutoStart: true,
			},
		},
	}
	q := db.New(stub)
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *services.ControlEvent) error {
		if ev.GetStartServer() != nil {
			hooks.mu.Lock()
			hooks.order = append(hooks.order, "start_server")
			hooks.mu.Unlock()
		}
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	mgr := nodes.NewManager(reg, q, nil, 2*time.Second)
	mgr.RegisterNode("n1")
	ev := NewEvents(q, mgr, NewStatsCache(), nil, console.New(q), nil, nil, nil, hooks, events.NopPublisher{})
	ev.SetPluginInstaller(hooks)
	ev.SetModuleSyncer(hooks)
	ev.SetProxyModeEnsurer(hooks)

	complete := "complete"
	ev.OnProvisionProgress(context.Background(), "n1", &types.ProvisionProgress{
		ServerId: "srv-prov",
		Stage:    &complete,
		Progress: 100,
	})

	hooks.mu.Lock()
	got := strings.Join(hooks.order, ",")
	hooks.mu.Unlock()
	want := "aero,plugins,forwarding,modules,start_server"
	if got != want {
		t.Fatalf("post-provision execution order = %q, want %q", got, want)
	}
}
