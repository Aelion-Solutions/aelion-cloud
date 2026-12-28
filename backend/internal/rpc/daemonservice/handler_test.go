package daemonservice

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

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

type dsStubDB struct {
	mu           sync.Mutex
	node         *db.Node
	security     *db.NodeSecurity
	execErrBySub map[string]error
	execSQLs     []string
}

type dsStubRow struct {
	scan func(dest ...any) error
}

func (r dsStubRow) Scan(dest ...any) error { return r.scan(dest...) }

func (d *dsStubDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.execSQLs = append(d.execSQLs, sql)
	for sub, err := range d.execErrBySub {
		if strings.Contains(sql, sub) {
			return pgconn.CommandTag{}, err
		}
	}
	return pgconn.CommandTag{}, nil
}

func (d *dsStubDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (d *dsStubDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetNodeByID"):
		return dsStubRow{scan: func(dest ...any) error {
			if d.node == nil {
				return pgx.ErrNoRows
			}
			n := d.node
			*dest[0].(*string) = n.ID
			*dest[1].(*string) = n.Name
			*dest[2].(*string) = n.Hostname
			*dest[3].(**db.PersistedNodeStatus) = n.Status
			*dest[4].(*bool) = n.IsDraining
			*dest[5].(**time.Time) = n.DrainStartedAt
			*dest[6].(**string) = n.DrainReason
			*dest[7].(**string) = n.Location
			*dest[8].(*[]byte) = n.Tags
			*dest[9].(**time.Time) = n.LastHeartbeat
			*dest[10].(*time.Time) = n.CreatedAt
			*dest[11].(*time.Time) = n.UpdatedAt
			return nil
		}}
	case strings.Contains(sql, "GetNodeSecurityByNodeID"):
		return dsStubRow{scan: func(dest ...any) error {
			if d.security == nil {
				return pgx.ErrNoRows
			}
			s := d.security
			*dest[0].(*string) = s.ID
			*dest[1].(*string) = s.NodeID
			*dest[2].(**string) = s.PublicKey
			*dest[3].(**string) = s.BackendPublicKey
			*dest[4].(**string) = s.BackendPrivateKey
			*dest[5].(**string) = s.RegistrationToken
			*dest[6].(**time.Time) = s.TokenExpiresAt
			*dest[7].(*bool) = s.IsRegistered
			*dest[8].(**time.Time) = s.LastAuthAt
			*dest[9].(*int32) = s.AuthFailures
			*dest[10].(**time.Time) = s.LockedUntil
			*dest[11].(**string) = s.KeyFingerprint
			*dest[12].(**time.Time) = s.KeyCreatedAt
			*dest[13].(**time.Time) = s.KeyRotationDue
			*dest[14].(*time.Time) = s.CreatedAt
			*dest[15].(*time.Time) = s.UpdatedAt
			return nil
		}}
	default:
		return dsStubRow{scan: func(...any) error { return pgx.ErrNoRows }}
	}
}

type spyEvents struct {
	events.Nop
	mu         sync.Mutex
	calls      []string
	syncErr    error
	syncCalled int
}

func (s *spyEvents) record(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, name)
}

func (s *spyEvents) OnHeartbeat(context.Context, string, *types.NodeHeartbeat, time.Time) {
	s.record("heartbeat")
}
func (s *spyEvents) OnServerStatusChanged(context.Context, string, *types.ServerStatusEvent) {
	s.record("status")
}
func (s *spyEvents) OnServerStats(context.Context, string, *types.ServerStats) {
	s.record("stats")
}
func (s *spyEvents) OnConsoleOutput(context.Context, string, *types.ConsoleLine) {
	s.record("console")
}
func (s *spyEvents) OnConsoleOutputBatch(context.Context, string, *types.ConsoleHistory) {
	s.record("console_batch")
}
func (s *spyEvents) OnProvisionProgress(context.Context, string, *types.ProvisionProgress) {
	s.record("provision")
}
func (s *spyEvents) OnTemplateSyncProgress(context.Context, string, *types.TemplateSyncProgress) {
	s.record("tpl_sync")
}
func (s *spyEvents) OnTemplateApplyProgress(context.Context, string, *types.TemplateApplyProgress) {
	s.record("tpl_apply")
}
func (s *spyEvents) OnHardwareUpdate(context.Context, string, *types.DetectedHardware) {
	s.record("hardware")
}
func (s *spyEvents) OnNodeUpdated(context.Context, string) { s.record("node_updated") }
func (s *spyEvents) OnNodeConnectSync(context.Context, string, []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncCalled++
	return s.syncErr
}

func (s *spyEvents) setSyncErr(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncErr = err
}

func (s *spyEvents) syncCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncCalled
}

func (s *spyEvents) callCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.calls)
}

type spySftp struct {
	ch chan string
}

func (s *spySftp) TouchLastUsed(_ context.Context, nodeID, username string) {
	s.ch <- nodeID + ":" + username
}

func TestQueues(t *testing.T) {
	cq := newControlQueue()
	ev1 := &services.ControlEvent{}
	if err := cq.push(ev1); err != nil {
		t.Fatalf("push failed: %v", err)
	}
	got, ok := cq.take(context.Background())
	if !ok || got != ev1 {
		t.Fatalf("take got (%v,%v)", got, ok)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := cq.take(ctx); ok {
		t.Fatal("expected canceled take to return false")
	}

	cq.close()
	if err := cq.push(ev1); err == nil {
		t.Fatal("expected error pushing to closed controlQueue")
	}
	if _, ok := cq.take(context.Background()); ok {
		t.Fatal("expected closed empty controlQueue to return false")
	}

	eq := newBoundedEventQueue(0, false)
	de := &services.DaemonEvent{}
	eq.push(de)
	if got, ok := eq.take(); !ok || got != de {
		t.Fatalf("eventQueue take got (%v,%v)", got, ok)
	}
	eq.close()
	eq.push(de) // ignored when closed
	if _, ok := eq.take(); ok {
		t.Fatal("expected closed empty eventQueue to return false")
	}
}

func TestHandleDaemonEventAndConnectSync(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &spyEvents{}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	sec := secrets.NewManager()
	setSvc := settings.NewService(st, nil)

	h := New(reg, mgr, hb, nil, st, sec, setSvc)
	h.SetEvents(nil)
	h.SetEvents(ev)
	sftpSpy := &spySftp{ch: make(chan string, 1)}
	h.SetSftpLogins(sftpSpy)

	dctx := &daemonauth.Context{NodeID: "node-1", NodeName: "n1", DaemonVersion: "0.6.0"}
	gen := reg.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("node-1")

	ctx := context.Background()

	// Control response
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_ControlResponse{ControlResponse: &services.ControlResponse{CorrelationId: "c1", Success: true}},
	})

	// Heartbeat with full resources + public IP + SFTP
	pubIP := "203.0.113.42"
	fp := "SHA256:abc"
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_Heartbeat{
			Heartbeat: &types.NodeHeartbeat{
				NodeId:             "node-1",
				RunningServers:     []string{"srv-1"},
				AllocatedResources: &types.NodeResources{Memory: 2048, Cpu: 2.0, Disk: 10240},
				Resources:          &types.NodeResources{Memory: 16384, Cpu: 8.0, Disk: 102400},
				PublicIp:           &pubIP,
				Sftp: &types.SftpListenerStatus{
					Enabled:            true,
					Listening:          true,
					Port:               2022,
					HostKeyFingerprint: &fp,
				},
			},
		},
	})
	snap := hb.Get("node-1")
	if snap == nil || snap.PublicIP != pubIP || snap.SFTPPort != 2022 || len(snap.RunningServers) != 1 {
		t.Fatalf("unexpected heartbeat snapshot: %+v", snap)
	}

	// Telemetry forwarding events
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_ServerStatusChanged{ServerStatusChanged: &types.ServerStatusEvent{ServerId: "srv-1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_ServerStats{ServerStats: &types.ServerStats{ServerId: "srv-1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_ConsoleOutput{ConsoleOutput: &types.ConsoleLine{ServerId: "srv-1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_ConsoleOutputBatch{ConsoleOutputBatch: &types.ConsoleHistory{}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_ProvisionProgress{ProvisionProgress: &types.ProvisionProgress{ServerId: "srv-1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_TemplateSyncProgress{TemplateSyncProgress: &types.TemplateSyncProgress{TemplateId: "t1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_TemplateApplyProgress{TemplateApplyProgress: &types.TemplateApplyProgress{ServerId: "srv-1"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{Event: &services.DaemonEvent_SftpLogin{SftpLogin: &types.SftpLoginEvent{Username: "alice"}}})
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{}) // default branch

	select {
	case got := <-sftpSpy.ch:
		if got != "node-1:alice" {
			t.Fatalf("sftp login touch = %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("expected SftpLogin TouchLastUsed call")
	}

	// Hardware update (success + error branch)
	diskType := "nvme"
	h.HandleDaemonEvent(ctx, dctx, &services.DaemonEvent{
		Event: &services.DaemonEvent_HardwareUpdate{
			HardwareUpdate: &types.DetectedHardware{
				Cpu:     &types.CpuInfo{Model: "Xeon", Cores: 8, Threads: 16, Speed: 3500},
				Memory:  &types.MemoryInfo{Total: 32768, Available: 16384},
				Storage: &types.StorageInfo{Total: 500000, Available: 250000, Type: &diskType},
				System:  &types.SystemInfo{Os: "linux", Kernel: "6.8", Hostname: "edge-1"},
			},
		},
	})

	// Connect sync: fail once (re-queues), then succeed.
	// Use a dedicated node ID so the async runNodeConnectSync goroutine
	// spawned by the earlier "node-1" heartbeat cannot race with manual
	// pendingConnectSync state transitions.
	const syncNodeID = "node-sync"
	hb.Set(&heartbeats.Snapshot{NodeID: syncNodeID, RunningServers: []string{"srv-1"}})
	h.mu.Lock()
	h.pendingConnectSync[syncNodeID] = true
	h.mu.Unlock()
	ev.setSyncErr(errors.New("temporary failure"))
	h.runNodeConnectSync(syncNodeID)
	h.mu.Lock()
	requeued := h.pendingConnectSync[syncNodeID]
	h.mu.Unlock()
	if !requeued {
		t.Fatal("expected pendingConnectSync to be re-queued on error")
	}
	ev.setSyncErr(nil)
	h.runNodeConnectSync(syncNodeID)
	if got := ev.syncCalls(); got != 2 {
		t.Fatalf("syncCalled = %d, want 2", got)
	}
	h.mu.Lock()
	stillPending := h.pendingConnectSync[syncNodeID]
	h.mu.Unlock()
	if stillPending {
		t.Fatal("expected pendingConnectSync cleared after successful sync")
	}

	// Disconnect clears heartbeat and tracking
	h.onNodeDisconnect("node-1", gen)
	if hb.Get("node-1") != nil {
		t.Fatal("expected heartbeat cleared on disconnect")
	}
	if mgr.GetConnection("node-1") != nil {
		t.Fatal("expected manager connection removed on disconnect")
	}
}

func TestRotateDaemonKeys(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	mgr := nodes.NewManager(reg, st.Queries, nil, 0)
	sec := secrets.NewManager()
	setSvc := settings.NewService(st, nil)
	h := New(reg, mgr, hb, nil, st, sec, setSvc)

	validPub, _, err := secrets.GenerateNodeKeyPair()
	if err != nil {
		t.Fatalf("GenerateNodeKeyPair: %v", err)
	}
	authedCtx := daemonauth.WithContext(context.Background(), &daemonauth.Context{NodeID: "node-1"})

	// Missing daemon context
	if _, err := h.RotateDaemonKeys(context.Background(), connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("missing ctx code = %v, want Internal", connect.CodeOf(err))
	}

	// Invalid PEM
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: "not-a-key"})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("bad key code = %v, want InvalidArgument", connect.CodeOf(err))
	}

	// Node not found
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("missing node code = %v, want NotFound", connect.CodeOf(err))
	}

	// Node exists, not registered
	stub.node = &db.Node{ID: "node-1", Name: "alpha"}
	stub.security = &db.NodeSecurity{NodeID: "node-1", IsRegistered: false}
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("unregistered code = %v, want NotFound", connect.CodeOf(err))
	}

	// Registered, missing master secret
	stub.security.IsRegistered = true
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("no master secret code = %v, want FailedPrecondition", connect.CodeOf(err))
	}

	// Full success
	sec.SetMasterSecret("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	resp, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub}))
	if err != nil {
		t.Fatalf("RotateDaemonKeys failed: %v", err)
	}
	if !strings.Contains(resp.Msg.GetBackendPublicKey(), "-----BEGIN PUBLIC KEY-----") || resp.Msg.GetKeyRotationDueAt() == "" {
		t.Fatalf("unexpected rotation response: %+v", resp.Msg)
	}

	// Rotate DB errors (ErrNoRows -> NotFound, other -> Internal)
	stub.execErrBySub = map[string]error{"RotateNodeSecurityKeys": pgx.ErrNoRows}
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("pgx.ErrNoRows code = %v, want NotFound", connect.CodeOf(err))
	}
	stub.execErrBySub = map[string]error{"RotateNodeSecurityKeys": errors.New("write failed")}
	if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: validPub})); connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("db err code = %v, want Internal", connect.CodeOf(err))
	}

	// Weak / malformed keys must be rejected with InvalidArgument (P1-17).
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa: %v", err)
	}
	ecDER, err := x509.MarshalPKIXPublicKey(&ecKey.PublicKey)
	if err != nil {
		t.Fatalf("marshal ecdsa: %v", err)
	}
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecDER}))

	shortRSA, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate 1024 rsa: %v", err)
	}
	shortDER, err := x509.MarshalPKIXPublicKey(&shortRSA.PublicKey)
	if err != nil {
		t.Fatalf("marshal 1024 rsa: %v", err)
	}
	shortPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: shortDER}))

	for _, badKey := range []string{
		"-----BEGIN PUBLIC KEY-----\nabc\n-----END PUBLIC KEY-----",
		ecPEM,
		shortPEM,
	} {
		if _, err := h.RotateDaemonKeys(authedCtx, connect.NewRequest(&services.RotateDaemonKeysRequest{NewPublicKey: badKey})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("expected InvalidArgument for bad key, got %v", connect.CodeOf(err))
		}
	}
}

func TestOnNodeDisconnect_StaleGenerationPreservesReconnectedState(t *testing.T) {
	applog.InitTest()
	stub := &dsStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	reg := sessionregistry.New()
	hb := heartbeats.NewCache()
	ev := &spyEvents{}
	mgr := nodes.NewManager(reg, st.Queries, ev, 0)
	h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

	gen1 := reg.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("node-1")

	// Session gen 2 reconnects before gen 1 disconnects.
	gen2 := reg.Register("node-1", func(*services.ControlEvent) error { return nil }, func() {})
	mgr.RegisterNode("node-1")
	hb.Set(&heartbeats.Snapshot{NodeID: "node-1", RunningServers: []string{"srv-live"}})
	h.mu.Lock()
	h.pendingConnectSync["node-1"] = true
	h.mu.Unlock()

	// Stale gen 1 disconnect must NOT wipe gen 2 heartbeat or pendingConnectSync.
	h.onNodeDisconnect("node-1", gen1)
	if snap := hb.Get("node-1"); snap == nil || len(snap.RunningServers) != 1 {
		t.Fatalf("stale disconnect wiped reconnected heartbeat: %+v", snap)
	}
	h.mu.Lock()
	stillPending := h.pendingConnectSync["node-1"]
	h.mu.Unlock()
	if !stillPending {
		t.Fatal("stale disconnect cleared pendingConnectSync for active gen 2")
	}
	if mgr.GetConnection("node-1") == nil {
		t.Fatal("stale disconnect removed active node manager connection")
	}

	// Matching gen 2 disconnect clears everything cleanly.
	h.onNodeDisconnect("node-1", gen2)
	if hb.Get("node-1") != nil {
		t.Fatal("expected heartbeat deleted on active gen disconnect")
	}
	h.mu.Lock()
	pendingAfter := h.pendingConnectSync["node-1"]
	h.mu.Unlock()
	if pendingAfter {
		t.Fatal("expected pendingConnectSync cleared on active gen disconnect")
	}
	if mgr.GetConnection("node-1") != nil {
		t.Fatal("expected manager connection cleared on active gen disconnect")
	}
}

func TestSession_ForceOfflineAndRevokeUnblockHalfOpenStream(t *testing.T) {
	applog.InitTest()

	t.Run("ForceOffline unblocks half-open stream and runs disconnect", func(t *testing.T) {
		stub := &dsStubDB{}
		st := &store.Store{Queries: db.New(stub)}
		reg := sessionregistry.New()
		hb := heartbeats.NewCache()
		ev := &w3SpyEvents{heartbeatCh: make(chan struct{}, 2)}
		mgr := nodes.NewManager(reg, st.Queries, ev, 0)
		h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

		_, client := newW3H2CServer(t, h)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		stream := client.Session(ctx)
		stream.RequestHeader().Set("x-test-node-id", "node-force")
		if err := stream.Send(&services.DaemonEvent{
			Event: &services.DaemonEvent_Heartbeat{
				Heartbeat: &types.NodeHeartbeat{NodeId: "node-force"},
			},
		}); err != nil {
			t.Fatalf("send heartbeat: %v", err)
		}
		select {
		case <-ev.heartbeatCh:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for heartbeat")
		}

		// Client deliberately does NOT call CloseRequest() (simulating half-open TCP).
		mgr.ForceOffline("node-force", "missed heartbeats")

		// Client Receive must observe stream close promptly, and node state must be offline.
		recvErrCh := make(chan error, 1)
		go func() {
			_, err := stream.Receive()
			recvErrCh <- err
		}()
		select {
		case err := <-recvErrCh:
			if err == nil {
				t.Fatal("expected stream close error after ForceOffline")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("ForceOffline deadlocked half-open stream")
		}
		if mgr.IsNodeConnected("node-force") || hb.Get("node-force") != nil {
			t.Fatal("expected node offline and heartbeat cleared after ForceOffline")
		}
	})

	t.Run("RevokeConnection delivers AuthRevoked and closes stream", func(t *testing.T) {
		stub := &dsStubDB{}
		st := &store.Store{Queries: db.New(stub)}
		reg := sessionregistry.New()
		hb := heartbeats.NewCache()
		ev := &w3SpyEvents{heartbeatCh: make(chan struct{}, 2)}
		mgr := nodes.NewManager(reg, st.Queries, ev, 0)
		h := New(reg, mgr, hb, ev, st, secrets.NewManager(), settings.NewService(st, nil))

		_, client := newW3H2CServer(t, h)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		stream := client.Session(ctx)
		stream.RequestHeader().Set("x-test-node-id", "node-revoke")
		if err := stream.Send(&services.DaemonEvent{
			Event: &services.DaemonEvent_Heartbeat{
				Heartbeat: &types.NodeHeartbeat{NodeId: "node-revoke"},
			},
		}); err != nil {
			t.Fatalf("send heartbeat: %v", err)
		}
		select {
		case <-ev.heartbeatCh:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for heartbeat")
		}

		mgr.RevokeConnection("node-revoke", "key compromised")

		ctrlEv, err := stream.Receive()
		if err != nil {
			t.Fatalf("expected AuthRevoked before close, got err: %v", err)
		}
		if ctrlEv.GetAuthRevoked() == nil || ctrlEv.GetAuthRevoked().GetReason() != "key compromised" {
			t.Fatalf("unexpected control event: %+v", ctrlEv)
		}
		// Next receive observes server stream end without client calling CloseRequest().
		if _, err := stream.Receive(); err == nil {
			t.Fatal("expected stream closed after AuthRevoked")
		}
		if mgr.IsNodeConnected("node-revoke") || hb.Get("node-revoke") != nil {
			t.Fatal("expected revoked node unregistered")
		}
	})
}

func TestQueuesReleaseBackingArrayWhenDrained(t *testing.T) {
	cq := newControlQueue()
	for i := 0; i < 64; i++ {
		if err := cq.push(&services.ControlEvent{}); err != nil {
			t.Fatalf("push %d: %v", i, err)
		}
	}
	for i := 0; i < 64; i++ {
		if _, ok := cq.take(context.Background()); !ok {
			t.Fatalf("take %d failed", i)
		}
	}
	if cq.items != nil {
		t.Fatalf("expected controlQueue backing array released when empty, cap=%d", cap(cq.items))
	}

	eq := newBoundedEventQueue(0, false)
	for i := 0; i < 64; i++ {
		eq.push(&services.DaemonEvent{})
	}
	for i := 0; i < 64; i++ {
		if _, ok := eq.take(); !ok {
			t.Fatalf("eventQueue take %d failed", i)
		}
	}
	if eq.items != nil {
		t.Fatalf("expected eventQueue backing array released when empty, cap=%d", cap(eq.items))
	}
}
