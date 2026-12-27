package daemonservice

import (
	"context"
	"sync"
	"testing"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestBoundedEventQueueDropPolicies(t *testing.T) {
	// Drop-oldest queue keeps newest events when saturated (telemetry & heartbeats).
	dropOld := newBoundedEventQueue(2, true)
	e1 := &services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{NodeId: "1"}}}
	e2 := &services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{NodeId: "2"}}}
	e3 := &services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{NodeId: "3"}}}

	if dropOld.push(e1) || dropOld.push(e2) {
		t.Fatal("first two pushes should not drop")
	}
	if !dropOld.push(e3) {
		t.Fatal("third push into cap=2 should report drop")
	}
	got1, ok := dropOld.take()
	if !ok || got1 != e2 {
		t.Fatalf("expected e2 first after e1 evicted, got %v", got1)
	}
	got2, ok := dropOld.take()
	if !ok || got2 != e3 {
		t.Fatalf("expected e3 second, got %v", got2)
	}

	// Drop-newest queue preserves already-queued events when full.
	dropNew := newBoundedEventQueue(1, false)
	if dropNew.push(e1) {
		t.Fatal("first push should not drop")
	}
	if !dropNew.push(e2) {
		t.Fatal("second push into cap=1 should drop newest")
	}
	got, ok := dropNew.take()
	if !ok || got != e1 {
		t.Fatalf("expected e1 preserved, got %v", got)
	}
}

func TestEventLaneClassifiers(t *testing.T) {
	complete := "complete"
	errStage := "ERROR"
	downloading := "downloading"
	failed := "Failed"

	if !isSlowLifecycleEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ProvisionProgress{ProvisionProgress: &types.ProvisionProgress{Stage: &complete}}}) {
		t.Fatal("provision complete must be classified as slow lifecycle event")
	}
	if !isSlowLifecycleEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ProvisionProgress{ProvisionProgress: &types.ProvisionProgress{Stage: &errStage}}}) {
		t.Fatal("provision error must be classified as slow lifecycle event")
	}
	if isSlowLifecycleEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ProvisionProgress{ProvisionProgress: &types.ProvisionProgress{Stage: &downloading}}}) {
		t.Fatal("provision downloading should not be slow lifecycle event")
	}
	if !isSlowLifecycleEvent(&services.DaemonEvent{Event: &services.DaemonEvent_TemplateSyncProgress{TemplateSyncProgress: &types.TemplateSyncProgress{Stage: &failed}}}) {
		t.Fatal("template sync failed must be classified as slow lifecycle event")
	}
	if isSlowLifecycleEvent(&services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{}}}) {
		t.Fatal("heartbeat must not be slow lifecycle event")
	}

	if !isTelemetryEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ConsoleOutput{ConsoleOutput: &types.ConsoleLine{}}}) {
		t.Fatal("console output must be telemetry")
	}
	if !isTelemetryEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ConsoleOutputBatch{ConsoleOutputBatch: &types.ConsoleHistory{}}}) {
		t.Fatal("console batch must be telemetry")
	}
	if !isTelemetryEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ServerStats{ServerStats: &types.ServerStats{}}}) {
		t.Fatal("server stats must be telemetry")
	}
	if isTelemetryEvent(&services.DaemonEvent{Event: &services.DaemonEvent_ServerStatusChanged{ServerStatusChanged: &types.ServerStatusEvent{}}}) {
		t.Fatal("status changed must not be telemetry")
	}
}

type blockingSlowEvents struct {
	events.Nop
	provisionStarted chan struct{}
	releaseProvision chan struct{}
	heartbeatDone    chan struct{}
	once             sync.Once
}

func (b *blockingSlowEvents) OnProvisionProgress(context.Context, string, *types.ProvisionProgress) {
	b.once.Do(func() { close(b.provisionStarted) })
	<-b.releaseProvision
}

func (b *blockingSlowEvents) OnHeartbeat(context.Context, string, *types.NodeHeartbeat, time.Time) {
	select {
	case b.heartbeatDone <- struct{}{}:
	default:
	}
}

func TestHeartbeatPriorityLaneNeverBlockedBySlowProvision(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &blockingSlowEvents{
		provisionStarted: make(chan struct{}),
		releaseProvision: make(chan struct{}),
		heartbeatDone:    make(chan struct{}, 1),
	}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

	dctx := &daemonauth.Context{NodeID: "node-hol", NodeName: "hol"}
	mgr.RegisterNode("node-hol")

	// Simulate slow ProvisionProgress("complete") dispatched on the bounded async slow pool
	// while a Heartbeat arrives on the dedicated heartbeat lane.
	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	defer cancelWorkers()
	slowCh := make(chan *services.DaemonEvent, slowEventQueueCapacity)
	slowWG := h.startSlowEventPool(workerCtx, dctx, slowCh)
	defer func() {
		close(slowCh)
		slowWG.Wait()
	}()
	complete := "complete"
	h.dispatchSlowEvent(dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_ProvisionProgress{
			ProvisionProgress: &types.ProvisionProgress{ServerId: "srv-1", Stage: &complete},
		},
	}, slowCh)

	select {
	case <-ev.provisionStarted:
	case <-time.After(2 * time.Second):
		close(ev.releaseProvision)
		t.Fatal("slow provision handler did not start")
	}

	hbQ := newBoundedEventQueue(heartbeatQueueCapacity, true)
	hbDone := h.startQueueWorker(workerCtx, hbQ, dctx)
	hbQ.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{NodeId: "node-hol"}},
	})

	select {
	case <-ev.heartbeatDone:
	case <-time.After(2 * time.Second):
		close(ev.releaseProvision)
		hbQ.close()
		<-hbDone
		t.Fatal("heartbeat was head-of-line blocked by slow provision handler")
	}

	close(ev.releaseProvision)
	hbQ.close()
	<-hbDone
}
