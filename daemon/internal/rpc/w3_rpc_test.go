package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services/cloudv2connect"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/template"
)

type w3CustomDaemonSvc struct {
	rotateFn  func(context.Context, *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error)
	sessionFn func(context.Context, *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error
}

func (s *w3CustomDaemonSvc) RotateDaemonKeys(ctx context.Context, req *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error) {
	if s.rotateFn != nil {
		return s.rotateFn(ctx, req)
	}
	return connect.NewResponse(&services.RotateDaemonKeysResponse{}), nil
}

func (s *w3CustomDaemonSvc) Session(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
	if s.sessionFn != nil {
		return s.sessionFn(ctx, stream)
	}
	return nil
}

func TestW3ClientSessionAndQueueBranches(t *testing.T) {
	setupRPCPaths(t)
	privKey := testPrivateKeyPEM(t)

	// RPCBaseURL edge branches.
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "9090")
	if got := RPCBaseURL("http://panel.example.com:8080/api/v1"); got != "http://panel.example.com:9090/rpc" {
		t.Fatalf("RPCBaseURL http2 override with path = %q", got)
	}
	t.Setenv("AELION_RPC_HTTP2_PORT", "")
	if got := RPCBaseURL("http://panel.example.com:8080/api/v1"); got != "http://panel.example.com:8080/rpc" {
		t.Fatalf("RPCBaseURL http with path = %q", got)
	}

	// newHTTPClient with TLS insecure and empty CA path.
	t.Setenv("AELION_RPC_TLS_CA", "")
	t.Setenv("AELION_RPC_TLS_INSECURE", "true")
	hc := newHTTPClient("https://panel.example.com/rpc")
	if hc == nil {
		t.Fatal("expected https client")
	}

	// isControlPlaneEvent(nil) and egressMux.next with closed channels.
	if isControlPlaneEvent(nil) {
		t.Fatal("nil event is not control plane")
	}
	mux1 := newEgressMux()
	close(mux1.control.ch)
	if _, err := mux1.next(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed control.ch = %v", err)
	}
	mux2 := newEgressMux()
	close(mux2.telemetry.ch)
	if _, err := mux2.next(context.Background()); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed telemetry.ch = %v", err)
	}

	// startHeartbeat with interval <= 0 defaults to 30s and exits on cancel.
	origHB := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 0
	t.Cleanup(func() { config.C.Heartbeat.Interval = origHB })
	hbCtx, hbCancel := context.WithCancel(context.Background())
	startHeartbeat(hbCtx, "n1", func(_ *services.DaemonEvent) {})
	hbCancel()

	// Prevent periodic heartbeat ticks from racing session close in tests below.
	config.C.Heartbeat.Interval = 60000

	// StartSession: AuthRevoked event + disconnect error path + https transport label.
	authRevokedCh := make(chan string, 1)
	revAcked := make(chan struct{})
	revDrained := make(chan struct{})
	svc := &w3CustomDaemonSvc{
		sessionFn: func(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			// Wait for heartbeat + hardware update, then round-trip a Ping so the
			// client send goroutine is idle before closing the stream.
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			pingCID := "sync-rev"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			_, _ = stream.Receive()
			revCID := "rev-1"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &revCID,
				Event:         &services.ControlEvent_AuthRevoked{AuthRevoked: &services.AuthRevoked{Reason: "key revoked"}},
			})
			<-revAcked
			close(revDrained)
			return connect.NewError(connect.CodeUnavailable, errors.New("server closed"))
		},
	}
	ts := startFakeConnectRPCServer(t, svc)

	sess, err := StartSession("node-rev", privKey, ts.URL, StartSessionOptions{
		OnAuthError: func(msg string) { authRevokedCh <- msg },
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	select {
	case msg := <-authRevokedCh:
		if msg != "key revoked" {
			t.Fatalf("unexpected auth revoked reason: %q", msg)
		}
	case <-time.After(5 * time.Second):
		close(revAcked)
		t.Fatal("timed out waiting for AuthRevoked callback")
	}
	close(revAcked)
	<-revDrained
	fCtx1, fCancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	_ = sess.FlushControl(fCtx1)
	fCancel1()
	_ = sess.Disconnect()

	// Session where server disconnects without AuthRevoked -> invokes OnDisconnected.
	discCh2 := make(chan string, 1)
	discServerDone := make(chan struct{})
	svcDisc := &w3CustomDaemonSvc{
		sessionFn: func(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			defer close(discServerDone)
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			pingCID := "sync-disc"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			_, _ = stream.Receive()
			return connect.NewError(connect.CodeUnavailable, errors.New("eof"))
		},
	}
	tsDisc := startFakeConnectRPCServer(t, svcDisc)
	sess2, err := StartSession("node-disc", privKey, tsDisc.URL, StartSessionOptions{
		OnDisconnected: func(reason string) {
			select {
			case discCh2 <- reason:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("StartSession disc: %v", err)
	}
	select {
	case reason := <-discCh2:
		if reason == "" {
			t.Fatal("expected non-empty disconnect reason")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for OnDisconnected")
	}
	<-discServerDone
	fCtx2, fCancel2 := context.WithTimeout(context.Background(), 2*time.Second)
	_ = sess2.FlushControl(fCtx2)
	fCancel2()
	_ = sess2.Disconnect()

	// StartSession with https:// URL over TLS Connect-RPC test server covers the
	// HTTPS/TLS transport label and tears down cleanly before tlsTS.Close.
	tlsSynced := make(chan struct{})
	svcTLS := &w3CustomDaemonSvc{
		sessionFn: func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			pingCID := "sync-tls"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			_, _ = stream.Receive()
			close(tlsSynced)
			<-ctx.Done()
			return nil
		},
	}
	_, tlsHandler := cloudv2connect.NewDaemonServiceHandler(svcTLS)
	tlsMux := http.NewServeMux()
	tlsMux.Handle("/rpc/", http.StripPrefix("/rpc", tlsHandler))
	tlsTS := httptest.NewUnstartedServer(tlsMux)
	tlsTS.EnableHTTP2 = true
	tlsTS.StartTLS()
	t.Cleanup(tlsTS.Close)
	t.Setenv("AELION_RPC_TLS_INSECURE", "true")
	sessTLS, err := StartSession("node-tls", privKey, tlsTS.URL, StartSessionOptions{})
	if err != nil {
		t.Fatalf("StartSession TLS: %v", err)
	}
	select {
	case <-tlsSynced:
	case <-time.After(5 * time.Second):
		_ = sessTLS.Disconnect()
		t.Fatal("timed out waiting for TLS session sync")
	}
	fCtx3, fCancel3 := context.WithTimeout(context.Background(), 2*time.Second)
	_ = sessTLS.FlushControl(fCtx3)
	fCancel3()
	_ = sessTLS.Disconnect()

	// RotateKeys RPC failure path.
	svcRotErr := &w3CustomDaemonSvc{
		rotateFn: func(_ context.Context, _ *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error) {
			return nil, connect.NewError(connect.CodeInternal, errors.New("rotate boom"))
		},
	}
	tsRot := startFakeConnectRPCServer(t, svcRotErr)
	rotDir := t.TempDir()
	if err := auth.SaveCredentials(rotDir, &auth.Credentials{
		NodeID: "node-rot", NodeName: "rot", PrivateKey: privKey, BackendURL: tsRot.URL,
	}); err != nil {
		t.Fatal(err)
	}
	if err := RotateKeys(rotDir); err == nil {
		t.Fatal("expected RotateKeys RPC error")
	}
}

func TestW3DispatchCoreServerSnapshotAndTelemetry(t *testing.T) {
	root := setupRPCPaths(t)

	// sendControlResponse with unmarshalable payload logs warning and still pushes response.
	var pushed []*services.DaemonEvent
	sendControlResponse(func(ev *services.DaemonEvent) { pushed = append(pushed, ev) }, "c-bad", true, "", make(chan int))
	if len(pushed) != 1 || len(pushed[0].GetControlResponse().GetPayloadJson()) != 0 {
		t.Fatalf("unexpected response for unmarshalable payload: %+v", pushed)
	}

	// controlEventName edge cases: nil and empty oneof.
	if got := controlEventName(nil); got != "unknown" {
		t.Fatalf("nil controlEventName = %q", got)
	}
	if got := controlEventName(&services.ControlEvent{}); got != "empty" {
		t.Fatalf("empty controlEventName = %q", got)
	}

	// Missing correlation ID logs warning and does not panic.
	if err := HandleControlEvent(context.Background(), &services.ControlEvent{
		Event: &services.ControlEvent_Ping{Ping: &services.Ping{}},
	}, &DispatchContext{Push: func(_ *services.DaemonEvent) {}}); err != nil {
		t.Fatalf("HandleControlEvent missing cid: %v", err)
	}

	// sendHeartbeat with live SFTP listener exercises fingerprint & publicIp fields.
	origSFTP := config.C.SFTP
	origPubIP := config.C.PublicIP
	t.Setenv("AELION_DATA_DIR", root)
	config.C.SFTP.Enabled = true
	config.C.SFTP.Port = 0
	config.C.PublicIP = "203.0.113.42"
	t.Cleanup(func() {
		sftpsvc.Default.Stop()
		config.C.SFTP = origSFTP
		config.C.PublicIP = origPubIP
	})
	if err := sftpsvc.Default.Start(); err != nil {
		t.Fatalf("sftp.Start: %v", err)
	}
	var hbEv *services.DaemonEvent
	sendHeartbeat("node-hb", func(ev *services.DaemonEvent) { hbEv = ev })
	if hbEv == nil || hbEv.GetHeartbeat().GetSftp().GetHostKeyFingerprint() == "" || hbEv.GetHeartbeat().GetPublicIp() != "203.0.113.42" {
		t.Fatalf("unexpected heartbeat: %+v", hbEv)
	}
	sftpsvc.Default.Stop()

	// Dispatch server handlers via HandleControlEvent.
	run := func(cid string, ev *services.ControlEvent, extraPush func(*services.DaemonEvent)) *services.ControlResponse {
		ev.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{Push: extraPush}, ev)
	}

	if r := run("cc1", &services.ControlEvent{Event: &services.ControlEvent_ConsoleCommand{
		ConsoleCommand: &cloudv2.ConsoleCommand{ServerId: "s-none", Command: "list"},
	}}, nil); !r.Success {
		t.Fatalf("ConsoleCommand: %v", r.Error)
	}
	// Observe async server start completions so config.C.Paths.Servers is not mutated while EnqueueStart runs.
	missingStartDone := make(chan struct{}, 1)
	provOkStarted := make(chan struct{}, 1)
	prevConsole, prevStatus, prevStats := server.Default.SetEventHandlers(nil, func(ev server.StatusEvent) {
		if ev.ServerID == "s-prov-ok" {
			select {
			case provOkStarted <- struct{}{}:
			default:
			}
		}
		switch ev.Status {
		case cloudv2.ServerStatus_SERVER_STATUS_ERROR,
			cloudv2.ServerStatus_SERVER_STATUS_CRASHED,
			cloudv2.ServerStatus_SERVER_STATUS_STOPPED:
			if ev.ServerID == "s-missing-start" {
				select {
				case missingStartDone <- struct{}{}:
				default:
				}
			}
		}
	}, nil)
	defer server.Default.SetEventHandlers(prevConsole, prevStatus, prevStats)

	if r := run("st1", &services.ControlEvent{Event: &services.ControlEvent_StartServer{
		StartServer: &cloudv2.ServerStartConfig{Id: "s-missing-start", Name: "M", JavaPath: "java"},
	}}, nil); !r.Success {
		t.Fatalf("StartServer: %v", r.Error)
	}
	select {
	case <-missingStartDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for async StartServer failure")
	}
	if r := run("sp1", &services.ControlEvent{Event: &services.ControlEvent_StopServer{
		StopServer: &services.ServerIdRequest{ServerId: "s-missing-stop"},
	}}, nil); !r.Success {
		t.Fatalf("StopServer: %v", r.Error)
	}
	if r := run("rs1", &services.ControlEvent{Event: &services.ControlEvent_RestartServer{
		RestartServer: &services.ServerIdRequest{ServerId: "s-missing-restart"},
	}}, nil); !r.Success {
		t.Fatalf("RestartServer: %v", r.Error)
	}
	if r := run("kl1", &services.ControlEvent{Event: &services.ControlEvent_KillServer{
		KillServer: &services.ServerIdRequest{ServerId: "s-missing-kill"},
	}}, nil); !r.Success {
		t.Fatalf("KillServer: %v", r.Error)
	}

	// DeleteServer: not found, then existing server deleted cleanly.
	if r := run("dl1", &services.ControlEvent{Event: &services.ControlEvent_DeleteServer{
		DeleteServer: &services.ServerIdRequest{ServerId: "s-not-found"},
	}}, nil); r.Success {
		t.Fatal("expected DeleteServer not found failure")
	}
	delDir := filepath.Join(config.C.Paths.Servers, "s-del-me")
	_ = fsperm.MkdirAll(delDir)
	if r := run("dl2", &services.ControlEvent{Event: &services.ControlEvent_DeleteServer{
		DeleteServer: &services.ServerIdRequest{ServerId: "s-del-me"},
	}}, nil); !r.Success {
		t.Fatalf("DeleteServer existing: %v", r.Error)
	}

	// ProvisionServer failure pushes SERVER_STATUS_ERROR asynchronously.
	errStatusCh := make(chan *cloudv2.ServerStatusEvent, 2)
	if r := run("pr1", &services.ControlEvent{Event: &services.ControlEvent_ProvisionServer{
		ProvisionServer: &services.ProvisionServerRequest{
			ServerId: "s-prov-fail",
			Name:     "FailSrv",
			Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_CUSTOM,
			// Missing CustomJarURL triggers immediate failure.
		},
	}}, func(de *services.DaemonEvent) {
		if sc := de.GetServerStatusChanged(); sc != nil {
			errStatusCh <- sc
		}
	}); !r.Success {
		t.Fatalf("ProvisionServer ack: %v", r.Error)
	}
	select {
	case sc := <-errStatusCh:
		if sc.GetStatus() != cloudv2.ServerStatus_SERVER_STATUS_ERROR {
			t.Fatalf("expected ERROR status, got %v", sc.GetStatus())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for async provision ERROR status")
	}

	// ProvisionServer success with cached template entrypoint & AutoStart=true:
	// daemon must finish provisioning WITHOUT prematurely auto-starting so the
	// Panel can inject Aero config, plugins, and proxy forwarding before StartServer.
	provCompleteDone := make(chan struct{}, 1)
	provision.Default.SetProgressHandler(func(p provision.SetupProgress) {
		if p.ServerID == "s-prov-ok" && p.Stage == "complete" {
			select {
			case provCompleteDone <- struct{}{}:
			default:
			}
		}
	})
	defer provision.Default.SetProgressHandler(nil)

	tplID := "tpl-rpc-prov"
	tplDir := filepath.Join(config.C.Paths.Templates, tplID)
	_ = fsperm.MkdirAll(tplDir)
	_ = fsperm.WriteFile(filepath.Join(tplDir, "entry.jar"), []byte("jar"))
	_ = template.Default.SyncTemplate(template.CachedTemplateManifest{
		TemplateID:    tplID,
		EntryPointJar: "entry.jar",
	}, nil)
	maxPlayers := int32(20)
	if r := run("pr2", &services.ControlEvent{Event: &services.ControlEvent_ProvisionServer{
		ProvisionServer: &services.ProvisionServerRequest{
			ServerId:   "s-prov-ok",
			Name:       "OkSrv",
			Software:   cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
			Version:    "1.21.4",
			Memory:     512,
			Port:       25565,
			MaxPlayers: &maxPlayers,
			TemplateId: &tplID,
			AutoStart:  true,
		},
	}}, nil); !r.Success {
		t.Fatalf("ProvisionServer ok ack: %v", r.Error)
	}
	select {
	case <-provCompleteDone:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for async provision complete")
	}
	if _, err := os.Stat(filepath.Join(config.C.Paths.Servers, "s-prov-ok", ".aelion-start.ae")); err != nil {
		t.Fatalf("expected .aelion-start.ae after provision: %v", err)
	}
	select {
	case <-provOkStarted:
		t.Fatal("daemon must not auto-start JVM directly after provision before panel post-provision hooks")
	case <-time.After(100 * time.Millisecond):
	}

	// CleanupOrphans success + error when Servers root missing.
	_ = fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, "orphan-srv"))
	if r := run("co1", &services.ControlEvent{Event: &services.ControlEvent_CleanupOrphans{
		CleanupOrphans: &services.CleanupOrphanServersRequest{ActiveServerIds: []string{"s-prov-ok"}, DryRun: false},
	}}, nil); !r.Success || !strings.Contains(string(r.PayloadJson), "orphan-srv") {
		t.Fatalf("CleanupOrphans: success=%v payload=%s", r.Success, r.PayloadJson)
	}

	origServers := config.C.Paths.Servers
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "missing-servers")
	if r := run("co2", &services.ControlEvent{Event: &services.ControlEvent_CleanupOrphans{
		CleanupOrphans: &services.CleanupOrphanServersRequest{DryRun: true},
	}}, nil); r.Success {
		t.Fatal("expected CleanupOrphans error on missing servers dir")
	}
	config.C.Paths.Servers = origServers

	// Snapshot ListSnapshots / SnapshotStats error branches via invalid NUL path.
	origBackups := config.C.Paths.Backups
	config.C.Paths.Backups = filepath.Join(t.TempDir(), "bad\x00backups")
	if r := run("sn-err1", &services.ControlEvent{Event: &services.ControlEvent_ListSnapshots{
		ListSnapshots: &cloudv2.ListSnapshotsRequest{ServerId: "s1"},
	}}, nil); r.Success {
		t.Fatal("expected ListSnapshots error")
	}
	if r := run("sn-err2", &services.ControlEvent{Event: &services.ControlEvent_SnapshotStats{
		SnapshotStats: &cloudv2.SnapshotStatsRequest{ServerId: "s1"},
	}}, nil); r.Success {
		t.Fatal("expected SnapshotStats error")
	}
	config.C.Paths.Backups = origBackups

	// telemetryBuffer: clamp BufferSize > 200, overflow batch flush, single-line flush, empty flush.
	origConsole := config.C.Console
	config.C.Console.BufferSize = 500
	config.C.Console.FlushInterval = 5000
	t.Cleanup(func() { config.C.Console = origConsole })
	var tbMu sync.Mutex
	var tbEvents []*services.DaemonEvent
	tb := newTelemetryBuffer(func(ev *services.DaemonEvent) {
		tbMu.Lock()
		tbEvents = append(tbEvents, ev)
		tbMu.Unlock()
	})
	if tb.maxBatch != 200 {
		t.Fatalf("maxBatch = %d, want 200", tb.maxBatch)
	}
	tb.flushServer("empty-srv")
	tb.onConsole(server.ConsoleMessage{ServerID: "single", Content: "one line", Timestamp: time.Now()})
	tb.flushServer("single")
	tb.maxBatch = 2
	tb.onConsole(server.ConsoleMessage{ServerID: "batch", Content: "l1", Timestamp: time.Now()})
	tb.onConsole(server.ConsoleMessage{ServerID: "batch", Content: "l2", Timestamp: time.Now()})
	tb.stop()

	tbMu.Lock()
	var sawSingle, sawBatch bool
	for _, ev := range tbEvents {
		if ev.GetConsoleOutput() != nil {
			sawSingle = true
		}
		if ev.GetConsoleOutputBatch() != nil {
			sawBatch = true
		}
	}
	tbMu.Unlock()
	if !sawSingle || !sawBatch {
		t.Fatalf("expected both single and batch console events: single=%v batch=%v", sawSingle, sawBatch)
	}
}

func TestW3DispatchAeroForwardingProxyReplaceAndTemplateErrors(t *testing.T) {
	setupRPCPaths(t)
	privKey := testPrivateKeyPEM(t)

	run := func(cid string, ev *services.ControlEvent) *services.ControlResponse {
		ev.CorrelationId = &cid
		return dispatchAndCapture(t, &DispatchContext{NodeID: "n1", PrivateKey: privKey, BackendURL: "http://127.0.0.1:1"}, ev)
	}

	// 1. EnsureAeroConfig: unsupported software (Vanilla), default bind/port, write error.
	vanillaID := "srv-vanilla"
	_ = fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, vanillaID))
	_ = servermetadata.Write(vanillaID, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VANILLA})
	if r := run("ae1", &services.ControlEvent{Event: &services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{ServerId: vanillaID, Token: "tok"},
	}}); r.Success {
		t.Fatal("expected unsupported software error")
	}

	paperID := "srv-paper-aero"
	_ = fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, paperID))
	_ = servermetadata.Write(paperID, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER})
	if r := run("ae2", &services.ControlEvent{Event: &services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{ServerId: paperID, Token: "tok", PanelUrl: "http://127.0.0.1:8080"},
	}}); !r.Success {
		t.Fatalf("EnsureAeroConfig defaults: %v", r.Error)
	}
	// Block plugins path with a file so aero.EnsureConfig fails.
	badAeroID := "srv-bad-aero"
	badAeroDir := filepath.Join(config.C.Paths.Servers, badAeroID)
	_ = fsperm.MkdirAll(badAeroDir)
	_ = servermetadata.Write(badAeroID, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER})
	_ = os.WriteFile(filepath.Join(badAeroDir, "plugins"), []byte("blocker"), 0o600)
	if r := run("ae3", &services.ControlEvent{Event: &services.ControlEvent_EnsureAeroConfig{
		EnsureAeroConfig: &cloudv2.EnsureAeroConfigRequest{ServerId: badAeroID, Token: "tok"},
	}}); r.Success {
		t.Fatal("expected EnsureAeroConfig write error")
	}

	// 2. Forwarding error paths via HandleControlEvent.
	velErrID := "srv-vel-err"
	velErrDir := filepath.Join(config.C.Paths.Servers, velErrID)
	_ = fsperm.MkdirAll(filepath.Join(velErrDir, "forwarding.secret"))
	_ = servermetadata.Write(velErrID, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY})
	if r := run("fw1", &services.ControlEvent{Event: &services.ControlEvent_EnsureVelocityForwarding{
		EnsureVelocityForwarding: &cloudv2.EnsureVelocityForwardingRequest{ServerId: velErrID},
	}}); r.Success {
		t.Fatal("expected EnsureVelocityForwarding error")
	}

	// ConfigureBackendProxyMode errors: enable velocity (config is file), enable bungee (spigot.yml is dir), disable errors.
	bp1 := "srv-bp-err1"
	bp1Dir := filepath.Join(config.C.Paths.Servers, bp1)
	_ = fsperm.MkdirAll(bp1Dir)
	_ = os.WriteFile(filepath.Join(bp1Dir, "config"), []byte("blocker"), 0o600)
	if r := run("fw2", &services.ControlEvent{Event: &services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{ServerId: bp1, Enabled: true, ForwardingSecret: "sec"},
	}}); r.Success {
		t.Fatal("expected ConfigureBackendProxyMode velocity error")
	}
	if r := run("fw3", &services.ControlEvent{Event: &services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{ServerId: bp1, Enabled: false},
	}}); r.Success {
		t.Fatal("expected ConfigureBackendProxyMode disable paper velocity error")
	}

	bp2 := "srv-bp-err2"
	bp2Dir := filepath.Join(config.C.Paths.Servers, bp2)
	_ = fsperm.MkdirAll(filepath.Join(bp2Dir, "spigot.yml"))
	if r := run("fw4", &services.ControlEvent{Event: &services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{ServerId: bp2, Enabled: true},
	}}); r.Success {
		t.Fatal("expected ConfigureBackendProxyMode legacy bungee error")
	}
	// Valid paper-global disable followed by spigot.yml dir error.
	if r := run("fw5", &services.ControlEvent{Event: &services.ControlEvent_ConfigureBackendProxyMode{
		ConfigureBackendProxyMode: &cloudv2.ConfigureBackendProxyModeRequest{ServerId: bp2, Enabled: false},
	}}); r.Success {
		t.Fatal("expected ConfigureBackendProxyMode disable spigot error")
	}

	// 3. Proxy helpers: ensureProxyServerReady errors, tryAeroHotApply, handleUpdateProxyBackends.
	velProf := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY)
	bunProf := profile.ForSoftware(cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD)
	if err := ensureProxyServerReady(velProf, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, Port: 99999}, velErrDir); err == nil {
		t.Fatal("expected invalid port error in ensureProxyServerReady")
	}
	if err := ensureProxyServerReady(velProf, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, Port: 0}, velErrDir); err == nil {
		t.Fatal("expected velocity forwarding error in ensureProxyServerReady")
	}
	if err := ensureProxyServerReady(bunProf, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD, Port: 0}, t.TempDir()); err == nil {
		t.Fatal("expected bungee settings error in ensureProxyServerReady")
	}

	// tryAeroHotApply: disabled control -> false; 200 OK -> true; 500 -> false.
	var aeroStatus atomic.Int32
	aeroStatus.Store(http.StatusOK)
	aeroTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(int(aeroStatus.Load()))
	}))
	defer aeroTS.Close()
	_, aPortStr, _ := net.SplitHostPort(aeroTS.Listener.Addr().String())
	aPort, _ := strconv.Atoi(aPortStr)

	hotDir := t.TempDir()
	_ = aero.WriteConfig(hotDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, aero.Config{
		ServerID: "p1", Token: "t", Control: aero.Control{Enabled: false},
	})
	if tryAeroHotApply(hotDir, nil) {
		t.Fatal("expected false when aero control disabled")
	}
	_ = aero.WriteConfig(hotDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, aero.Config{
		ServerID: "p1", Token: "t", Control: aero.Control{Enabled: true, Bind: "127.0.0.1", Port: aPort, Token: "ct"},
	})
	if !tryAeroHotApply(hotDir, []profile.BackendEntry{{Name: "lobby", Address: "127.0.0.1:25565"}}) {
		t.Fatal("expected true on 200 OK hot apply")
	}
	aeroStatus.Store(http.StatusInternalServerError)
	if tryAeroHotApply(hotDir, nil) {
		t.Fatal("expected false on 500 hot apply")
	}

	// handleUpdateProxyBackends through HandleControlEvent: missing velocity.toml fails ApplyBackendRegistry.
	velEmptyID := "srv-vel-empty"
	velEmptyDir := filepath.Join(config.C.Paths.Servers, velEmptyID)
	_ = fsperm.MkdirAll(velEmptyDir)
	_ = servermetadata.Write(velEmptyID, servermetadata.Record{Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY, Port: 25577})
	// Corrupt velocity.toml so ApplyBackendRegistry fails after ensureProxyServerReady.
	_ = fsperm.WriteFile(filepath.Join(velEmptyDir, "velocity.toml"), []byte("[[[invalid toml"))
	if r := run("px1", &services.ControlEvent{Event: &services.ControlEvent_UpdateProxyBackends{
		UpdateProxyBackends: &cloudv2.UpdateProxyBackendsRequest{ServerId: velEmptyID},
	}}); r.Success {
		t.Fatal("expected UpdateProxyBackends error on corrupt velocity.toml")
	}

	// 4. ReplaceServerJar through HandleControlEvent (error path + success path).
	if r := run("rj1", &services.ControlEvent{Event: &services.ControlEvent_ReplaceServerJar{
		ReplaceServerJar: &cloudv2.ReplaceServerJarRequest{},
	}}); r.Success {
		t.Fatal("expected ReplaceServerJar missing serverId error")
	}

	// 5. Template sync fallback & download error branches.
	if _, _, err := downloadTemplateArchive("http://127.0.0.1:1", "n1", "bad-key", "t1"); err == nil {
		t.Fatal("expected bad key error")
	}
	if _, _, err := downloadTemplateArchive("://bad-url", "n1", privKey, "t1"); err == nil {
		t.Fatal("expected bad url error")
	}
	if _, _, err := downloadTemplateArchive("http://127.0.0.1:1", "n1", privKey, "t1"); err == nil {
		t.Fatal("expected dial error")
	}
	if _, err := downloadTemplateFiles("http://127.0.0.1:1", "n1", privKey, "t1", template.CachedTemplateManifest{
		Files: []template.CachedTemplateFile{{Path: "../evil.txt"}},
	}); err == nil {
		t.Fatal("expected traversal error")
	}
	if _, err := downloadTemplateFiles("http://127.0.0.1:1", "n1", "bad-key", "t1", template.CachedTemplateManifest{
		Files: []template.CachedTemplateFile{{Path: "ok.txt"}},
	}); err == nil {
		t.Fatal("expected bad key error in downloadTemplateFiles")
	}
	if _, err := downloadTemplateFiles("://bad-url", "n1", privKey, "t1", template.CachedTemplateManifest{
		Files: []template.CachedTemplateFile{{Path: "ok.txt"}},
	}); err == nil {
		t.Fatal("expected bad url error in downloadTemplateFiles")
	}
	if _, err := downloadTemplateFiles("http://127.0.0.1:1", "n1", privKey, "t1", template.CachedTemplateManifest{
		Files: []template.CachedTemplateFile{{Path: "ok.txt"}},
	}); err == nil {
		t.Fatal("expected dial error in downloadTemplateFiles")
	}

	// handleSyncTemplate with fallback data.TemplateId (manifest has empty TemplateId).
	rSync := run("ts1", &services.ControlEvent{Event: &services.ControlEvent_SyncTemplate{
		SyncTemplate: &cloudv2.SyncTemplateRequest{
			TemplateId: "tpl-fallback-id",
			Manifest:   &cloudv2.TemplateManifest{},
		},
	}})
	if !rSync.Success {
		t.Fatalf("handleSyncTemplate fallback: %v", rSync.Error)
	}
	// runTemplateSyncBackground archive download error path (unreachable backend).
	chk := "abc"
	runTemplateSyncBackground(&DispatchContext{NodeID: "n1", PrivateKey: privKey, BackendURL: "http://127.0.0.1:1"},
		&cloudv2.SyncTemplateRequest{TemplateId: "t-unreach", ArchiveChecksum: &chk},
		template.CachedTemplateManifest{TemplateID: "t-unreach", Files: []template.CachedTemplateFile{{Path: "a.txt"}}},
	)

	// Avoid unused encoding/json warning.
	_ = json.Valid
}
