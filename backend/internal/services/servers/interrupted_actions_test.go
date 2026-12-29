package servers

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestReconnectKeepsServerThatIsStillStarting(t *testing.T) {
	applog.InitTest()
	stub := &lifecycleRevertStubDB{servers: map[string]db.Server{
		"booting": {ID: "booting", Status: db.ServerStatusSTARTING},
		"ready":   {ID: "ready", Status: db.ServerStatusSTARTING},
		"stopped": {ID: "stopped", Status: db.ServerStatusSTOPPED},
	}}
	q := db.New(stub)
	mgr := nodes.NewManager(sessionregistry.New(), q, events.Nop{}, 0)
	mgr.RegisterNode("n1")
	running := []string{"booting", "ready", "stopped"}
	mgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{
		NodeID: "n1", Timestamp: time.Now(), RunningServers: running, StartingServers: []string{"booting", "stopped"},
	})
	sync := NewDesiredSync(q, mgr, nil, nil)
	rows := []DesiredSyncServer{
		{ID: "booting", Status: db.ServerStatusSTARTING},
		{ID: "ready", Status: db.ServerStatusSTARTING},
		{ID: "stopped", Status: db.ServerStatusSTOPPED},
	}
	sync.reconcileObservedRuntime(context.Background(), rows, running, sync.startingOnNode("n1"))
	for id, want := range map[string]db.ServerStatus{
		"booting": db.ServerStatusSTARTING, "ready": db.ServerStatusRUNNING, "stopped": db.ServerStatusSTARTING,
	} {
		if got := stub.servers[id].Status; got != want {
			t.Errorf("%s: got %s, want %s", id, got, want)
		}
	}

	// The ready event is newer than the heartbeat.
	mgr.AddServerToHeartbeat("n1", "booting")
	if sync.startingOnNode("n1")["booting"] {
		t.Error("a server that reported ready must not count as starting")
	}
}

// interruptedStubDB returns one stored graceful action the way a restarted panel finds it.
type interruptedStubDB struct {
	lifecycleRevertStubDB
	stored  *db.DrainOperation
	deleted []string
}

func (d *interruptedStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "DeleteDrainOperation") {
		d.mu.Lock()
		d.deleted = append(d.deleted, args[1].(string))
		d.mu.Unlock()
	}
	return d.lifecycleRevertStubDB.Exec(ctx, sql, args...)
}

func (d *interruptedStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ClaimAbandonedServerDrains") && d.stored != nil {
		row := *d.stored
		d.stored = nil
		return &svcFlowRows{items: []any{row}}, nil
	}
	return d.lifecycleRevertStubDB.Query(ctx, sql, args...)
}

func TestInterruptedGracefulStopContinues(t *testing.T) {
	applog.InitTest()
	options, err := json.Marshal(storedGracefulAction{Action: ActionStop, ActAt: time.Now().Add(-time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		status   db.ServerStatus
		wantStop bool
	}{{db.ServerStatusRUNNING, true}, {db.ServerStatusSTOPPED, false}} {
		stub := &interruptedStubDB{stored: &db.DrainOperation{TargetType: "server", TargetID: "srv-1", Options: options}}
		stub.servers = map[string]db.Server{"srv-1": {ID: "srv-1", NodeID: "n1", Status: tc.status}}
		q := db.New(stub)
		reg := sessionregistry.New()
		stops := make(chan struct{}, 4)
		reg.Register("n1", func(ev *servicespb.ControlEvent) error {
			if _, ok := ev.Event.(*servicespb.ControlEvent_StopServer); ok {
				stops <- struct{}{}
			}
			resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", nil)
			go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp}})
			return nil
		}, func() {})
		mgr := nodes.NewManager(reg, q, events.Nop{}, 0)
		mgr.RegisterNode("n1")
		lifecycle := NewLifecycleService(q, mgr, nil, nil)
		lifecycle.ResumeGracefulActions(context.Background())

		if got := lifecycle.IsGracefullyDraining("srv-1"); got != tc.wantStop {
			t.Fatalf("%s: draining = %v", tc.status, got)
		}
		if !tc.wantStop {
			if len(stub.deleted) != 1 {
				t.Fatalf("%s: the stored action must be dropped, got %v", tc.status, stub.deleted)
			}
			continue
		}
		select {
		case <-stops:
		case <-time.After(gracefulResumeMinCountdown + 5*time.Second):
			t.Fatalf("%s: the server was not stopped", tc.status)
		}
	}
}
