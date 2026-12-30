package rpc

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"golang.org/x/net/http2"
)

func TestW2IsControlPlaneEventAndProvisionOrdering(t *testing.T) {
	controlEvents := []*services.DaemonEvent{
		{Event: &services.DaemonEvent_ControlResponse{ControlResponse: &services.ControlResponse{CorrelationId: "c1"}}},
		{Event: &services.DaemonEvent_ServerStatusChanged{ServerStatusChanged: &cloudv2.ServerStatusEvent{ServerId: "s1"}}},
		{Event: &services.DaemonEvent_ProvisionProgress{ProvisionProgress: &cloudv2.ProvisionProgress{ServerId: "s1"}}},
		{Event: &services.DaemonEvent_TemplateSyncProgress{TemplateSyncProgress: &cloudv2.TemplateSyncProgress{TemplateId: "t1"}}},
		{Event: &services.DaemonEvent_TemplateApplyProgress{TemplateApplyProgress: &cloudv2.TemplateApplyProgress{ServerId: "s1"}}},
	}
	for _, ev := range controlEvents {
		if !isControlPlaneEvent(ev) {
			t.Fatalf("expected %T to be control-plane event", ev.Event)
		}
	}

	// ProvisionProgress("complete") must never be overtaken by ServerStatusChanged(STARTING)
	// or dropped by console/stats floods.
	m := newEgressMux()
	defer m.close()

	for i := 0; i < 300; i++ {
		m.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ConsoleOutput{
				ConsoleOutput: &cloudv2.ConsoleLine{ServerId: "s1", Content: "noisy log"},
			},
		})
	}
	complete := "complete"
	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ProvisionProgress{
			ProvisionProgress: &cloudv2.ProvisionProgress{ServerId: "s1", Stage: &complete, Progress: 100},
		},
	})
	m.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ServerStatusChanged{
			ServerStatusChanged: &cloudv2.ServerStatusEvent{
				ServerId: "s1",
				Status:   cloudv2.ServerStatus_SERVER_STATUS_STARTING,
			},
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	first, err := m.next(ctx)
	if err != nil {
		t.Fatalf("next #1: %v", err)
	}
	if first.GetProvisionProgress() == nil || first.GetProvisionProgress().GetStage() != "complete" {
		t.Fatalf("expected ProvisionProgress(complete) first, got %T", first.Event)
	}
	m.noteControlSent()

	second, err := m.next(ctx)
	if err != nil {
		t.Fatalf("next #2: %v", err)
	}
	if second.GetServerStatusChanged() == nil || second.GetServerStatusChanged().GetStatus() != cloudv2.ServerStatus_SERVER_STATUS_STARTING {
		t.Fatalf("expected ServerStatusChanged(STARTING) second, got %T", second.Event)
	}
	m.noteControlSent()
}

func TestW2AuthRevokedDisconnectsStreamAutomatically(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	origInterval := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 60000
	t.Cleanup(func() { config.C.Heartbeat.Interval = origInterval })

	privKey := testPrivateKeyPEM(t)
	serverObservedClose := make(chan struct{})
	svc := &w3CustomDaemonSvc{
		sessionFn: func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			defer close(serverObservedClose)
			// Drain initial heartbeat + hardware update.
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			revCID := "rev-auto-disconnect"
			if err := stream.Send(&services.ControlEvent{
				CorrelationId: &revCID,
				Event: &services.ControlEvent_AuthRevoked{
					AuthRevoked: &services.AuthRevoked{Reason: "node revoked"},
				},
			}); err != nil {
				return err
			}
			// Keep the server handler alive waiting for client-initiated close!
			for {
				if _, err := stream.Receive(); err != nil {
					return nil
				}
			}
		},
	}
	ts := startFakeConnectRPCServer(t, svc)

	authErrCh := make(chan string, 1)
	var healthyCalls atomic.Int32
	var discCalls atomic.Int32
	sess, err := StartSession("node-auto-rev", privKey, ts.URL, StartSessionOptions{
		OnAuthError:    func(msg string) { authErrCh <- msg },
		OnDisconnected: func(_ string) { discCalls.Add(1) },
		OnHealthy:      func() { healthyCalls.Add(1) },
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	ds := sess.(*daemonSession)

	select {
	case msg := <-authErrCh:
		if msg != "node revoked" {
			t.Fatalf("OnAuthError = %q, want node revoked", msg)
		}
	case <-time.After(5 * time.Second):
		_ = sess.Disconnect()
		t.Fatal("timed out waiting for OnAuthError")
	}

	// Without calling sess.Disconnect() manually, both loops and the server handler must exit!
	select {
	case <-ds.recvDone:
	case <-time.After(5 * time.Second):
		_ = sess.Disconnect()
		t.Fatal("receive loop did not exit automatically after AuthRevoked")
	}
	select {
	case <-ds.sendDone:
	case <-time.After(5 * time.Second):
		_ = sess.Disconnect()
		t.Fatal("send loop did not exit automatically after AuthRevoked")
	}
	select {
	case <-serverObservedClose:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not observe stream close after daemon AuthRevoked")
	}
	if sess.IsConnected() {
		t.Fatal("expected IsConnected false after AuthRevoked")
	}
	if got := healthyCalls.Load(); got != 1 {
		t.Fatalf("OnHealthy calls = %d, want 1", got)
	}
	if got := discCalls.Load(); got != 0 {
		t.Fatalf("OnDisconnected calls = %d, want 0", got)
	}
}

func TestW2OnHealthyFiresOnceAcrossMultipleFrames(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	origInterval := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 60000
	t.Cleanup(func() { config.C.Heartbeat.Interval = origInterval })

	privKey := testPrivateKeyPEM(t)
	pingsAcked := make(chan struct{})
	svc := &w3CustomDaemonSvc{
		sessionFn: func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			for _, cid := range []string{"ping-1", "ping-2"} {
				id := cid
				if err := stream.Send(&services.ControlEvent{
					CorrelationId: &id,
					Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
				}); err != nil {
					return err
				}
			}
			acks := 0
			for {
				ev, err := stream.Receive()
				if err != nil {
					return nil
				}
				if cr := ev.GetControlResponse(); cr != nil && (cr.GetCorrelationId() == "ping-1" || cr.GetCorrelationId() == "ping-2") {
					acks++
					if acks == 2 {
						close(pingsAcked)
					}
				}
			}
		},
	}
	ts := startFakeConnectRPCServer(t, svc)

	var healthyCalls atomic.Int32
	sess, err := StartSession("node-healthy", privKey, ts.URL, StartSessionOptions{
		OnHealthy: func() { healthyCalls.Add(1) },
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	defer func() { _ = sess.Disconnect() }()

	select {
	case <-pingsAcked:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for two ping round trips")
	}
	if got := healthyCalls.Load(); got != 1 {
		t.Fatalf("OnHealthy called %d times, want 1", got)
	}
}

func TestHeartbeatReportsReconnectOnlyAfterSettledSession(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	origDelay := sessionSettleDelay
	wasConnected.Store(false)
	t.Cleanup(func() {
		sessionSettleDelay = origDelay
		wasConnected.Store(false)
	})

	reported := make(chan bool, 4)
	svc := &w3CustomDaemonSvc{
		sessionFn: func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			id := "ping"
			if err := stream.Send(&services.ControlEvent{
				CorrelationId: &id,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			}); err != nil {
				return err
			}
			for {
				ev, err := stream.Receive()
				if err != nil {
					return nil
				}
				if hb := ev.GetHeartbeat(); hb != nil {
					reported <- hb.GetReconnected()
				}
			}
		},
	}
	ts := startFakeConnectRPCServer(t, svc)
	privKey := testPrivateKeyPEM(t)

	connectOnce := func(waitSettled bool) bool {
		t.Helper()
		healthy := make(chan struct{})
		sess, err := StartSession("node-settle", privKey, ts.URL, StartSessionOptions{OnHealthy: func() { close(healthy) }})
		if err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		defer func() { _ = sess.Disconnect() }()
		var got bool
		select {
		case got = <-reported:
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for the heartbeat")
		}
		<-healthy
		for deadline := time.Now().Add(5 * time.Second); waitSettled && !wasConnected.Load(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("session never settled")
			}
		}
		return got
	}

	sessionSettleDelay = 300 * time.Millisecond
	if connectOnce(false) {
		t.Fatal("first session reported a reconnect")
	}
	time.Sleep(2 * sessionSettleDelay)
	if connectOnce(true) {
		t.Fatal("a session lost right away counted as a connection")
	}
	if !connectOnce(false) {
		t.Fatal("reconnect after a settled session was not reported")
	}
}

func TestW2HTTPClientTimeoutsAndTLSCAConfiguration(t *testing.T) {
	// 1. h2c transport preserves AllowHTTP and sets ReadIdleTimeout / PingTimeout.
	t.Setenv("AELION_RPC_TLS_CA", "")
	t.Setenv("AELION_RPC_TLS_INSECURE", "")
	h2cClient := newHTTPClient("http://127.0.0.1:8080/rpc")
	h2t, ok := h2cClient.Transport.(*http2.Transport)
	if !ok {
		t.Fatalf("expected *http2.Transport for h2c, got %T", h2cClient.Transport)
	}
	if !h2t.AllowHTTP || h2t.ReadIdleTimeout != rpcH2ReadIdleTimeout || h2t.PingTimeout != rpcH2PingTimeout {
		t.Fatalf("unexpected h2c transport config: AllowHTTP=%v ReadIdle=%v Ping=%v", h2t.AllowHTTP, h2t.ReadIdleTimeout, h2t.PingTimeout)
	}

	// 2. HTTPS transport with missing CA fails closed (empty root pool, no silent fallback).
	missingCA := filepath.Join(t.TempDir(), "missing-ca.pem")
	t.Setenv("AELION_RPC_TLS_CA", missingCA)
	t.Setenv("AELION_RPC_TLS_INSECURE", "")
	httpsFailClient := newHTTPClient("https://127.0.0.1:8443/rpc")
	ht, ok := httpsFailClient.Transport.(*http.Transport)
	if !ok || ht.TLSClientConfig == nil || ht.TLSClientConfig.RootCAs == nil || ht.TLSClientConfig.MinVersion != tls.VersionTLS12 {
		t.Fatalf("expected fail-closed HTTPS TLS config, got %+v", httpsFailClient.Transport)
	}
	if _, err := newTemplateHTTPClient(5 * time.Second); err == nil {
		t.Fatal("expected newTemplateHTTPClient to fail closed on missing CA")
	}

	// 3. Invalid PEM CA also fails closed.
	badCA := filepath.Join(t.TempDir(), "bad-ca.pem")
	if err := os.WriteFile(badCA, []byte("not-a-cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_RPC_TLS_CA", badCA)
	if _, err := newTemplateHTTPClient(5 * time.Second); err == nil || !strings.Contains(err.Error(), "no valid certificates") {
		t.Fatalf("expected invalid cert error, got %v", err)
	}

	// 4. Valid CA trusts a local TLS server in downloadTemplateArchive and downloadTemplateFileToWriter.
	tlsTS := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok-tls-body"))
	}))
	defer tlsTS.Close()

	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tlsTS.Certificate().Raw})
	validCA := filepath.Join(t.TempDir(), "valid-ca.pem")
	if err := os.WriteFile(validCA, caPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_RPC_TLS_CA", validCA)
	t.Setenv("AELION_RPC_TLS_INSECURE", "")

	privKey := testPrivateKeyPEM(t)
	body, status, err := downloadTemplateArchive(tlsTS.URL, "node-tls-tpl", privKey, "tpl-1")
	if err != nil {
		t.Fatalf("downloadTemplateArchive with valid CA failed: %v", err)
	}
	_ = body.Close()
	if status != http.StatusOK {
		t.Fatalf("archive status = %d, want 200", status)
	}

	tplClient, err := newTemplateHTTPClient(10 * time.Second)
	if err != nil {
		t.Fatalf("newTemplateHTTPClient with valid CA failed: %v", err)
	}
	var fileBuf bytes.Buffer
	if err := downloadTemplateFileToWriter(tplClient, tlsTS.URL, "node-tls-tpl", privKey, "tpl-1", "server.properties", &fileBuf); err != nil {
		t.Fatalf("downloadTemplateFileToWriter with valid CA failed: %v", err)
	}
	if fileBuf.String() != "ok-tls-body" {
		t.Fatalf("downloaded body = %q, want ok-tls-body", fileBuf.String())
	}

	// Failing CA rejects template archive/file downloads before dialing.
	t.Setenv("AELION_RPC_TLS_CA", missingCA)
	if _, _, err := downloadTemplateArchive(tlsTS.URL, "node-tls-tpl", privKey, "tpl-1"); err == nil {
		t.Fatal("expected downloadTemplateArchive to fail on unreadable CA")
	}
	if _, err := newTemplateHTTPClient(10 * time.Second); err == nil {
		t.Fatal("expected newTemplateHTTPClient to fail on unreadable CA")
	}
}

func TestW2BindServiceEvents_StaleUnbindDoesNotClobberNewSession(t *testing.T) {
	setupRPCPaths(t)

	var baseCalled atomic.Int32
	prevC, prevS, prevSt := server.Default.SetEventHandlers(nil, func(_ server.StatusEvent) {
		baseCalled.Add(1)
	}, nil)
	t.Cleanup(func() {
		server.Default.SetEventHandlers(prevC, prevS, prevSt)
	})

	var mu sync.Mutex
	var s1Events, s2Events int

	unbind1 := bindServiceEvents("node-1", func(_ *services.DaemonEvent) {
		mu.Lock()
		s1Events++
		mu.Unlock()
	})
	unbind2 := bindServiceEvents("node-2", func(_ *services.DaemonEvent) {
		mu.Lock()
		s2Events++
		mu.Unlock()
	})

	// Unbinding stale session 1 (twice for idempotency) must NOT clobber session 2's callbacks.
	unbind1()
	unbind1()

	server.Default.OnStatus(server.StatusEvent{
		ServerID: "srv-live",
		Status:   cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	})

	mu.Lock()
	gotS1, gotS2 := s1Events, s2Events
	mu.Unlock()
	if gotS2 != 1 || gotS1 != 0 {
		t.Fatalf("expected session 2 to receive event after stale unbind1: s1=%d s2=%d", gotS1, gotS2)
	}
	if baseCalled.Load() != 0 {
		t.Fatalf("base handler should not have been restored yet; baseCalled=%d", baseCalled.Load())
	}

	// Unbinding active session 2 restores the original base handler.
	unbind2()
	server.Default.OnStatus(server.StatusEvent{
		ServerID: "srv-after",
		Status:   cloudv2.ServerStatus_SERVER_STATUS_STOPPED,
	})
	if baseCalled.Load() != 1 {
		t.Fatalf("expected original base handler restored after active unbind2; baseCalled=%d", baseCalled.Load())
	}
}

func TestW2ApplyTemplate_SnapshotFailureAndAeroEnvStripping(t *testing.T) {
	setupRPCPaths(t)

	// 1. Pre-apply snapshot failure must fail applyTemplate cleanly (missing server dir).
	snapTrue := true
	var stages []cloudv2.TemplateApplyStage
	res, err := applyTemplate(context.Background(), &cloudv2.ApplyTemplateRequest{
		ServerId:       "missing-server-for-snap",
		TemplateId:     "tpl-any",
		CreateSnapshot: &snapTrue,
	}, &DispatchContext{
		NodeID: "node-1",
		Push: func(ev *services.DaemonEvent) {
			if p := ev.GetTemplateApplyProgress(); p != nil {
				stages = append(stages, p.GetStage())
			}
		},
	})
	if err != nil {
		t.Fatalf("applyTemplate unexpected error: %v", err)
	}
	if res.success || res.errMsg == "" {
		t.Fatalf("expected snapshot failure to fail applyTemplate, got %+v", res)
	}
	if len(stages) == 0 || stages[len(stages)-1] != cloudv2.TemplateApplyStage_TEMPLATE_APPLY_STAGE_FAILED {
		t.Fatalf("expected FAILED stage emitted, got %v", stages)
	}

	// 2. stripAeroProcessEnv strips all AELION_AERO_* keys while preserving normal user env vars.
	filtered := stripAeroProcessEnv(map[string]string{
		"AELION_AERO_TOKEN":         "secret-panel-token",
		"AELION_AERO_CONTROL_TOKEN": "secret-ctrl-token",
		"CUSTOM_FLAG":               "keep-me",
	})
	if _, leaked := filtered["AELION_AERO_TOKEN"]; leaked {
		t.Fatal("AELION_AERO_TOKEN leaked into process environment")
	}
	if _, leaked := filtered["AELION_AERO_CONTROL_TOKEN"]; leaked {
		t.Fatal("AELION_AERO_CONTROL_TOKEN leaked into process environment")
	}
	if filtered["CUSTOM_FLAG"] != "keep-me" {
		t.Fatalf("expected CUSTOM_FLAG preserved, got %+v", filtered)
	}

	// 3. ApplyTemplate happy path with existing server directory still succeeds.
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-tpl-ok")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "eula.txt"), []byte("eula=true\n")); err != nil {
		t.Fatal(err)
	}
	tplDir := filepath.Join(config.C.Paths.Templates, "tpl-w2")
	if err := fsperm.MkdirAll(tplDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(tplDir, "server.properties"), []byte("motd=hello\n")); err != nil {
		t.Fatal(err)
	}
	_ = template.Default.SyncTemplateStream(template.CachedTemplateManifest{TemplateID: "tpl-w2"}, nil)

	overTrue := true
	resOK, err := applyTemplate(context.Background(), &cloudv2.ApplyTemplateRequest{
		ServerId:       "srv-tpl-ok",
		TemplateId:     "tpl-w2",
		ServerName:     "Lobby",
		OverwriteFiles: &overTrue,
		CreateSnapshot: &snapTrue,
		Environment:    map[string]string{"AELION_AERO_TOKEN": "secret", "FOO": "bar"},
	}, &DispatchContext{NodeID: "node-1", Push: func(*services.DaemonEvent) {}})
	if err != nil || !resOK.success {
		t.Fatalf("expected applyTemplate success, got res=%+v err=%v", resOK, err)
	}
}
