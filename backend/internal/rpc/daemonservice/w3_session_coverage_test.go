package daemonservice

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgconn"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type w3SpyEvents struct {
	spyEvents
	heartbeatCh chan struct{}
	statusCh    chan string
	syncCh      chan string
}

func (s *w3SpyEvents) OnHeartbeat(ctx context.Context, nodeID string, hb *types.NodeHeartbeat, at time.Time) {
	s.spyEvents.OnHeartbeat(ctx, nodeID, hb, at)
	if s.heartbeatCh != nil {
		select {
		case s.heartbeatCh <- struct{}{}:
		default:
		}
	}
}

func (s *w3SpyEvents) OnServerStatusChanged(ctx context.Context, nodeID string, ev *types.ServerStatusEvent) {
	s.spyEvents.OnServerStatusChanged(ctx, nodeID, ev)
	if s.statusCh != nil {
		select {
		case s.statusCh <- ev.GetServerId():
		default:
		}
	}
}

func (s *w3SpyEvents) OnNodeConnectSync(ctx context.Context, nodeID string, running []string) error {
	err := s.spyEvents.OnNodeConnectSync(ctx, nodeID, running)
	if s.syncCh != nil {
		select {
		case s.syncCh <- nodeID:
		default:
		}
	}
	return err
}

func newW3H2CServer(t *testing.T, h *Handler) (*httptest.Server, cloudv2connect.DaemonServiceClient) {
	t.Helper()
	path, handler := cloudv2connect.NewDaemonServiceHandler(h)
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if nodeID := r.Header.Get("x-test-node-id"); nodeID != "" {
			r = r.WithContext(daemonauth.WithContext(r.Context(), &daemonauth.Context{
				NodeID:        nodeID,
				NodeName:      "test-" + nodeID,
				DaemonVersion: "0.8.0",
			}))
		}
		handler.ServeHTTP(w, r)
	}))

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := httptest.NewUnstartedServer(mux)
	srv.Config.Protocols = protocols
	srv.Start()
	t.Cleanup(srv.Close)

	clientProtos := new(http.Protocols)
	clientProtos.SetUnencryptedHTTP2(true)
	httpClient := &http.Client{
		Transport: &http.Transport{
			Protocols: clientProtos,
		},
	}
	t.Cleanup(httpClient.CloseIdleConnections)

	client := cloudv2connect.NewDaemonServiceClient(httpClient, srv.URL, connect.WithGRPC())
	return srv, client
}

func TestW3SessionFullLifecycleAndInlineControlResponse(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &w3SpyEvents{
		heartbeatCh: make(chan struct{}, 4),
		statusCh:    make(chan string, 4),
		syncCh:      make(chan string, 4),
	}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	sec := secrets.NewManager()
	setSvc := settings.NewService(st, nil)
	h := New(reg, mgr, hb, ev, st, sec, setSvc)

	_, client := newW3H2CServer(t, h)

	// 1. Missing daemonauth context returns error immediately.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	unauthStream := client.Session(ctx)
	if err := unauthStream.CloseRequest(); err != nil {
		t.Fatalf("unauth CloseRequest: %v", err)
	}
	if _, err := unauthStream.Receive(); err == nil {
		t.Fatal("expected error for unauthenticated session")
	}

	// 2. Authenticated bidi session: heartbeat -> connect sync -> outbound control -> inline control response -> business event -> clean EOF close.
	stream := client.Session(ctx)
	stream.RequestHeader().Set("x-test-node-id", "node-bidi")

	if err := stream.Send(&services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{
				NodeId:         "node-bidi",
				RunningServers: []string{"srv-a"},
			},
		},
	}); err != nil {
		t.Fatalf("send heartbeat: %v", err)
	}

	select {
	case <-ev.heartbeatCh:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for heartbeat event")
	}

	select {
	case nodeID := <-ev.syncCh:
		if nodeID != "node-bidi" {
			t.Fatalf("sync nodeID = %q, want node-bidi", nodeID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for connect sync")
	}

	// Send outbound control event via RequestNodeControl in a goroutine and reply inline from client.
	ctrlDone := make(chan *nodes.Result, 1)
	go func() {
		ctrlDone <- mgr.RequestNodeControl(ctx, "node-bidi", func(cid string) *services.ControlEvent {
			return &services.ControlEvent{CorrelationId: &cid}
		}, 10*time.Second, false)
	}()

	ctrlEv, err := stream.Receive()
	if err != nil {
		t.Fatalf("stream.Receive control event: %v", err)
	}
	if ctrlEv.GetCorrelationId() == "" {
		t.Fatal("received empty correlationId")
	}

	if err := stream.Send(&services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{
			ControlResponse: &services.ControlResponse{
				CorrelationId: ctrlEv.GetCorrelationId(),
				Success:       true,
				PayloadJson:   []byte(`{"ok":true}`),
			},
		},
	}); err != nil {
		t.Fatalf("send control response: %v", err)
	}

	select {
	case res := <-ctrlDone:
		if res == nil || !res.Success {
			t.Fatalf("unexpected control result: %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for RequestNodeControl result")
	}

	// Send another business event to exercise eventQueue wait/notify wakeup.
	if err := stream.Send(&services.DaemonEvent{
		Event: &services.DaemonEvent_ServerStatusChanged{
			ServerStatusChanged: &types.ServerStatusEvent{ServerId: "srv-a"},
		},
	}); err != nil {
		t.Fatalf("send server status: %v", err)
	}

	select {
	case srvID := <-ev.statusCh:
		if srvID != "srv-a" {
			t.Fatalf("status serverID = %q, want srv-a", srvID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for status event")
	}

	if err := stream.CloseRequest(); err != nil {
		t.Fatalf("CloseRequest: %v", err)
	}
	// Drain until server closes response stream after disconnect.
	for {
		if _, err := stream.Receive(); err != nil {
			break
		}
	}

	if hb.Get("node-bidi") != nil {
		t.Fatal("expected heartbeat cache cleared after session close")
	}
}

func TestConnectSyncIgnoresHeartbeatOfReplacedSession(t *testing.T) {
	applog.InitTest()
	st := &store.Store{Queries: db.New(&dsStubDB{})}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &w3SpyEvents{statusCh: make(chan string, 4), syncCh: make(chan string, 4)}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))
	_, client := newW3H2CServer(t, h)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	const nodeID = "node-replaced"
	open := func(first *services.DaemonEvent) *connect.BidiStreamForClient[services.DaemonEvent, services.ControlEvent] {
		t.Helper()
		stream := client.Session(ctx)
		stream.RequestHeader().Set("x-test-node-id", nodeID)
		if err := stream.Send(first); err != nil {
			t.Fatalf("send: %v", err)
		}
		return stream
	}
	heartbeat := func(reconnected bool, running ...string) *services.DaemonEvent {
		return &services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &types.NodeHeartbeat{
			NodeId: nodeID, RunningServers: running, Reconnected: reconnected,
		}}}
	}
	waitFor := func(ch chan string, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", what)
		}
	}

	open(heartbeat(true, "srv-a"))
	waitFor(ev.syncCh, "first connect sync")

	// The machine was reset, so the first session never closed.
	second := open(&services.DaemonEvent{Event: &services.DaemonEvent_ServerStatusChanged{
		ServerStatusChanged: &types.ServerStatusEvent{ServerId: "srv-a"},
	}})
	waitFor(ev.statusCh, "second session")
	if got := hb.Get(nodeID); got != nil {
		t.Fatalf("heartbeat of the replaced session is still used: %+v", got)
	}

	if err := second.Send(heartbeat(false)); err != nil {
		t.Fatalf("send heartbeat: %v", err)
	}
	waitFor(ev.syncCh, "second connect sync")
	if got := mgr.LastHeartbeat(nodeID); got == nil || got.Reconnected || len(got.RunningServers) != 0 {
		t.Fatalf("LastHeartbeat = %+v, want the one of the new session", got)
	}
}

func TestW3SessionCancelClosesCleanly(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &w3SpyEvents{heartbeatCh: make(chan struct{}, 2)}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

	_, client := newW3H2CServer(t, h)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := client.Session(ctx)
	stream.RequestHeader().Set("x-test-node-id", "node-cancel")

	if err := stream.Send(&services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{NodeId: "node-cancel"},
		},
	}); err != nil {
		t.Fatalf("send heartbeat: %v", err)
	}

	select {
	case <-ev.heartbeatCh:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for heartbeat")
	}

	// Cancel client context to exercise cancellation branch of Session.
	cancel()
	_, _ = stream.Receive()
}

func TestW3QueuesBlockingNotifyAndEdgeBranches(t *testing.T) {
	cq := newControlQueue()
	gotCh := make(chan *services.ControlEvent, 1)
	go func() {
		ev, ok := cq.take(context.Background())
		if ok {
			gotCh <- ev
		}
	}()
	// Push wakes blocked take via notify channel.
	wakeID := "wake-1"
	want := &services.ControlEvent{CorrelationId: &wakeID}
	if err := cq.push(want); err != nil {
		t.Fatalf("controlQueue push: %v", err)
	}
	select {
	case got := <-gotCh:
		if got != want {
			t.Fatalf("got %v, want %v", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for controlQueue.take")
	}

	eq := newBoundedEventQueue(0, false)
	evGotCh := make(chan *services.DaemonEvent, 1)
	go func() {
		ev, ok := eq.take()
		if ok {
			evGotCh <- ev
		}
	}()
	wantDE := &services.DaemonEvent{}
	eq.push(wantDE)
	select {
	case got := <-evGotCh:
		if got != wantDE {
			t.Fatalf("got %v, want %v", got, wantDE)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for eventQueue.take")
	}
	eq.close()
}

func TestW3ConnectSyncGuardsAndDBErrorBranches(t *testing.T) {
	applog.InitTest()
	execDone := make(chan string, 10)
	stub := &w3ExecSpyDB{
		errBySub: map[string]error{
			"UpdateNodeLastHeartbeat": errors.New("hb db down"),
			"UpsertNodeHardware":      errors.New("hw db down"),
		},
		onExec: func(sql string) {
			execDone <- sql
		},
	}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &spyEvents{}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

	// runNodeConnectSync early returns: not pending, pending with nil heartbeat, already in-flight.
	h.runNodeConnectSync("no-pending")
	h.mu.Lock()
	h.pendingConnectSync["no-hb"] = true
	h.mu.Unlock()
	h.runNodeConnectSync("no-hb")

	hb.Set(&heartbeats.Snapshot{NodeID: "inflight"})
	h.mu.Lock()
	h.pendingConnectSync["inflight"] = true
	h.connectSyncInFlight["inflight"] = true
	h.mu.Unlock()
	h.runNodeConnectSync("inflight")
	if got := ev.syncCalls(); got != 0 {
		t.Fatalf("expected 0 sync calls, got %d", got)
	}

	dctx := &daemonauth.Context{NodeID: "node-err", DaemonVersion: "0.8.0"}
	ctx := context.Background()

	// Wait for persistHeartbeatAsync's deferred in-flight guard to clear after
	// Exec fires; otherwise a back-to-back heartbeat can legitimately drop on
	// hbPersistInFlight before the prior goroutine exits.
	waitHbPersistIdle := func(nodeID string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			h.mu.Lock()
			inFlight := h.hbPersistInFlight[nodeID]
			h.mu.Unlock()
			if !inFlight {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatalf("timed out waiting for hbPersistInFlight[%q] to clear", nodeID)
	}

	// Heartbeat with UpdateNodeLastHeartbeat error.
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{
				NodeId:    "node-err",
				Resources: &types.NodeResources{Memory: 4096, Cpu: 4, Disk: 10000},
			},
		},
	})
	select {
	case sql := <-execDone:
		if !strings.Contains(sql, "UpdateNodeLastHeartbeat") {
			t.Fatalf("unexpected first exec SQL: %q", sql)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expected UpdateNodeLastHeartbeat exec")
	}
	waitHbPersistIdle("node-err")

	// Heartbeat with UpdateNodeLastHeartbeat OK + UpdateNodeResourceTotals error.
	stub.setErr("UpdateNodeLastHeartbeat", nil)
	stub.setErr("UpdateNodeResourceTotals", errors.New("totals db down"))
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{
				NodeId:    "node-err",
				Resources: &types.NodeResources{Memory: 4096, Cpu: 4, Disk: 10000},
			},
		},
	})
	var gotHeartbeatExec, gotTotalsExec bool
	for i := 0; i < 2; i++ {
		select {
		case sql := <-execDone:
			if strings.Contains(sql, "UpdateNodeLastHeartbeat") {
				gotHeartbeatExec = true
			}
			if strings.Contains(sql, "UpdateNodeResourceTotals") {
				gotTotalsExec = true
			}
		case <-time.After(5 * time.Second):
			t.Fatal("expected heartbeat + totals exec")
		}
	}
	if !gotHeartbeatExec || !gotTotalsExec {
		t.Fatalf("expected both heartbeat and totals exec, got heartbeat=%v totals=%v", gotHeartbeatExec, gotTotalsExec)
	}
	waitHbPersistIdle("node-err")

	// Heartbeat with nil Resources (early return after UpdateNodeLastHeartbeat).
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{NodeId: "node-err"},
		},
	})
	select {
	case sql := <-execDone:
		if !strings.Contains(sql, "UpdateNodeLastHeartbeat") {
			t.Fatalf("unexpected nil-resources exec SQL: %q", sql)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expected UpdateNodeLastHeartbeat exec for nil resources")
	}
	waitHbPersistIdle("node-err")

	// HardwareUpdate DB error skips OnHardwareUpdate / OnNodeUpdated.
	beforeCalls := ev.callCount()
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_HardwareUpdate{
			HardwareUpdate: &types.DetectedHardware{
				Cpu: &types.CpuInfo{Model: "EPYC", Cores: 16},
			},
		},
	})
	if got := ev.callCount(); got != beforeCalls {
		t.Fatalf("expected no event callbacks on UpsertNodeHardware error, got %d want %d", got, beforeCalls)
	}
}

type w3ExecSpyDB struct {
	dsStubDB
	mu       sync.Mutex
	errBySub map[string]error
	onExec   func(sql string)
}

func (d *w3ExecSpyDB) setErr(sub string, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if err == nil {
		delete(d.errBySub, sub)
		return
	}
	d.errBySub[sub] = err
}

func (d *w3ExecSpyDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	var matchedErr error
	for sub, err := range d.errBySub {
		if err != nil && strings.Contains(sql, sub) {
			matchedErr = err
			break
		}
	}
	onExec := d.onExec
	d.mu.Unlock()

	var tag pgconn.CommandTag
	var err error
	if matchedErr != nil {
		err = matchedErr
	} else {
		tag, err = d.dsStubDB.Exec(ctx, sql, args...)
	}
	if onExec != nil {
		onExec(sql)
	}
	return tag, err
}
