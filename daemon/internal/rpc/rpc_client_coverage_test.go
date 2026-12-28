package rpc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	sftpsvc "github.com/Aelion-Solutions/aelion-cloud/daemon/internal/sftp"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services/cloudv2connect"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

type fakeDaemonServiceHandler struct {
	mu           sync.Mutex
	rotatedKey   string
	authHeaders  http.Header
	receivedEvts []*services.DaemonEvent
	pingRespCh   chan *services.ControlResponse
}

func (f *fakeDaemonServiceHandler) RotateDaemonKeys(_ context.Context, req *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error) {
	f.mu.Lock()
	f.rotatedKey = req.Msg.GetNewPublicKey()
	f.authHeaders = req.Header().Clone()
	f.mu.Unlock()
	return connect.NewResponse(&services.RotateDaemonKeysResponse{
		BackendPublicKey: "backend-pub-2",
		KeyRotationDueAt: "2029-01-01T00:00:00Z",
	}), nil
}

func (f *fakeDaemonServiceHandler) Session(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
	cid := "srv-ping-1"
	if err := stream.Send(&services.ControlEvent{
		CorrelationId: &cid,
		Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
	}); err != nil {
		return err
	}
	for {
		ev, err := stream.Receive()
		if err != nil {
			return nil
		}
		f.mu.Lock()
		f.receivedEvts = append(f.receivedEvts, ev)
		f.mu.Unlock()
		if cr := ev.GetControlResponse(); cr != nil && cr.GetCorrelationId() == cid {
			select {
			case f.pingRespCh <- cr:
			default:
			}
		}
	}
}

func startFakeConnectRPCServer(t *testing.T, svc cloudv2connect.DaemonServiceHandler) *httptest.Server {
	t.Helper()
	_, handler := cloudv2connect.NewDaemonServiceHandler(svc)
	mux := http.NewServeMux()
	mux.Handle("/rpc/", http.StripPrefix("/rpc", handler))
	ts := httptest.NewUnstartedServer(mux)
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)
	ts.Config.Protocols = protocols
	ts.Start()
	t.Cleanup(ts.Close)
	return ts
}

func TestStartSessionAndRotateKeysEndToEnd(t *testing.T) {
	setupRPCPaths(t)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")

	origInterval := config.C.Heartbeat.Interval
	config.C.Heartbeat.Interval = 50
	t.Cleanup(func() { config.C.Heartbeat.Interval = origInterval })

	privKey := testPrivateKeyPEM(t)
	svc := &fakeDaemonServiceHandler{pingRespCh: make(chan *services.ControlResponse, 1)}
	ts := startFakeConnectRPCServer(t, svc)

	// 1. StartSession end-to-end over HTTP/2 h2c.
	connectedCh := make(chan struct{}, 1)
	sess, err := StartSession("node-e2e", privKey, ts.URL, StartSessionOptions{
		OnConnected: func() {
			select {
			case connectedCh <- struct{}{}:
			default:
			}
		},
	})
	if err != nil {
		t.Fatalf("StartSession: %v", err)
	}
	select {
	case <-connectedCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for post-handshake OnConnected")
	}
	if !sess.IsConnected() {
		t.Fatal("expected session connected after handshake")
	}

	// Trigger SFTP login reporter wired by StartSession.
	sftpsvc.Default.UpsertAccount(sftpsvc.Account{
		Username: "u", PasswordHash: sftpsvc.HashPassword("p"), Enabled: true,
		Jails: []sftpsvc.Jail{{ServerID: "s1", Folder: "f", Writable: true}},
	})
	// Wait for our Ping ControlEvent round-trip response.
	select {
	case cr := <-svc.pingRespCh:
		if !cr.GetSuccess() {
			t.Fatalf("ping response failed: %+v", cr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Ping ControlResponse over h2c session")
	}

	flushCtx, flushCancel := context.WithTimeout(context.Background(), 2*time.Second)
	if err := sess.FlushControl(flushCtx); err != nil {
		t.Fatalf("FlushControl: %v", err)
	}
	flushCancel()

	if err := sess.Disconnect(); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if sess.IsConnected() {
		t.Fatal("expected IsConnected false after Disconnect")
	}

	// 2. RotateKeys error paths + live round-trip.
	emptyDir := t.TempDir()
	if err := RotateKeys(emptyDir); err == nil || !strings.Contains(err.Error(), "not registered") {
		t.Fatalf("RotateKeys unregistered = %v", err)
	}
	if err := os.WriteFile(auth.CredentialsPath(emptyDir), []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RotateKeys(emptyDir); err == nil {
		t.Fatal("expected RotateKeys corrupt JSON error")
	}

	rotDir := t.TempDir()
	if err := auth.SaveCredentials(rotDir, &auth.Credentials{
		NodeID:     "node-e2e",
		NodeName:   "alpha",
		PrivateKey: privKey,
		BackendURL: ts.URL,
	}); err != nil {
		t.Fatal(err)
	}
	if err := RotateKeys(rotDir); err != nil {
		t.Fatalf("RotateKeys live: %v", err)
	}
	updated, err := auth.LoadCredentials(rotDir)
	if err != nil || updated == nil || updated.BackendPublicKey != "backend-pub-2" || updated.KeyRotationDue != "2029-01-01T00:00:00Z" {
		t.Fatalf("rotated creds = %+v err=%v", updated, err)
	}
	svc.mu.Lock()
	gotNodeID := svc.authHeaders.Get("x-node-id")
	gotPub := svc.rotatedKey
	svc.mu.Unlock()
	if gotNodeID != "node-e2e" || !strings.Contains(gotPub, "BEGIN PUBLIC KEY") {
		t.Fatalf("rotate request invalid: nodeId=%q pubLen=%d", gotNodeID, len(gotPub))
	}
}

func TestHandleDisconnectBranches(t *testing.T) {
	cases := []struct {
		name           string
		err            error
		wantAuthErr    bool
		wantDisconnect string
	}{
		{"unauthenticated", connect.NewError(connect.CodeUnauthenticated, errors.New("denied")), true, ""},
		{"permission denied", connect.NewError(connect.CodePermissionDenied, errors.New("forbidden")), true, ""},
		{"invalid signature msg", connect.NewError(connect.CodeUnknown, errors.New("invalid signature")), true, ""},
		{"node not registered", connect.NewError(connect.CodeUnknown, errors.New("node not registered")), true, ""},
		{"locked node", connect.NewError(connect.CodeFailedPrecondition, errors.New("node is locked")), false, "locked"},
		{"generic error", errors.New("connection reset"), false, "connection reset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotAuth, gotDisc string
			handleDisconnect(tc.err, StartSessionOptions{
				OnAuthError:    func(msg string) { gotAuth = msg },
				OnDisconnected: func(reason string) { gotDisc = reason },
			})
			if tc.wantAuthErr && gotAuth == "" {
				t.Fatalf("expected OnAuthError, got disconnect=%q", gotDisc)
			}
			if !tc.wantAuthErr && gotDisc != tc.wantDisconnect {
				t.Fatalf("OnDisconnected = %q, want %q", gotDisc, tc.wantDisconnect)
			}
		})
	}
}

func TestNewHTTPClientAndAuthInterceptorHelpers(t *testing.T) {
	// HTTPS client with CA file and insecure flag.
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, []byte("not-a-cert"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AELION_RPC_TLS_CA", caFile)
	t.Setenv("AELION_RPC_TLS_INSECURE", "true")
	hc := newHTTPClient("https://panel.example.com/rpc")
	if hc == nil || hc.Transport == nil {
		t.Fatal("expected HTTPS client")
	}

	// HTTP h2c client.
	hc2 := newHTTPClient("http://127.0.0.1:8080/rpc")
	if hc2 == nil || hc2.Transport == nil {
		t.Fatal("expected h2c client")
	}

	// authInterceptor error and WrapStreamingHandler passthrough.
	aiBad := &authInterceptor{nodeID: "n1", privateKey: "invalid-key"}
	if err := aiBad.setHeaders(http.Header{}); err == nil {
		t.Fatal("expected setHeaders error for invalid key")
	}
	wrappedUnary := aiBad.WrapUnary(func(_ context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		return nil, nil
	})
	if _, err := wrappedUnary(context.Background(), connect.NewRequest(&services.Ping{})); err == nil {
		t.Fatal("expected WrapUnary error with invalid key")
	}
	called := false
	sh := aiBad.WrapStreamingHandler(func(_ context.Context, _ connect.StreamingHandlerConn) error {
		called = true
		return nil
	})
	_ = sh(context.Background(), nil)
	if !called {
		t.Fatal("expected WrapStreamingHandler passthrough")
	}

	// RPCBaseURL edge cases: empty backendURL and bare host.
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")
	if got := RPCBaseURL(""); got != "http://localhost:8080/rpc" {
		t.Fatalf("empty RPCBaseURL = %q", got)
	}
	if got := RPCBaseURL("custom.example.com"); got != "custom.example.com/rpc" {
		t.Fatalf("bare RPCBaseURL = %q", got)
	}
}

func TestEventQueueEgressMuxAndEventKind(t *testing.T) {
	// Zero capacity clamps to 1.
	q := newEventQueue("test", 0)
	q.pushDroppable(&services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &cloudv2.NodeHeartbeat{}}})
	q.pushDroppable(&services.DaemonEvent{Event: &services.DaemonEvent_Heartbeat{Heartbeat: &cloudv2.NodeHeartbeat{}}})
	if q.buffered() != 1 || q.droppedTotal.Load() == 0 {
		t.Fatalf("buffered=%d dropped=%d", q.buffered(), q.droppedTotal.Load())
	}
	q.close()
	// Push after close returns without blocking.
	q.pushBlocking(&services.DaemonEvent{})
	q.pushDroppable(&services.DaemonEvent{})

	// eventKind coverage.
	if got := eventKind(nil); got != "nil" {
		t.Fatalf("nil eventKind = %q", got)
	}
	if got := eventKind(&services.DaemonEvent{Event: &services.DaemonEvent_SftpLogin{SftpLogin: &cloudv2.SftpLoginEvent{}}}); got != "other" {
		t.Fatalf("other eventKind = %q", got)
	}

	// egressMux.next respects cancelled context and closed channels.
	mux := newEgressMux()
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := mux.next(cctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("next cancelled = %v", err)
	}

	// FlushControl on nil queue returns nil; pending control times out on cancelled ctx.
	sessNil := &daemonSession{}
	if err := sessNil.FlushControl(context.Background()); err != nil {
		t.Fatalf("FlushControl nil queue: %v", err)
	}
	mux.push(&services.DaemonEvent{Event: &services.DaemonEvent_ControlResponse{ControlResponse: &services.ControlResponse{}}})
	sessPending := &daemonSession{queue: mux}
	tctx, tcancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer tcancel()
	if err := sessPending.FlushControl(tctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("FlushControl pending timeout = %v", err)
	}
	mux.close()
}
