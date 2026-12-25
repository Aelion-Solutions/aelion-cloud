package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services/cloudv2connect"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func TestW3AppHelperSubprocess(t *testing.T) {
	if os.Getenv("AELION_W3_APP_HELPER") != "1" {
		return
	}
	<-time.After(60 * time.Second)
}

type w3MockDaemonRPC struct {
	sessionFn func(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error
}

func (m *w3MockDaemonRPC) RotateDaemonKeys(_ context.Context, _ *connect.Request[services.RotateDaemonKeysRequest]) (*connect.Response[services.RotateDaemonKeysResponse], error) {
	return connect.NewResponse(&services.RotateDaemonKeysResponse{}), nil
}

func (m *w3MockDaemonRPC) Session(ctx context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
	return m.sessionFn(ctx, stream)
}

func w3StartMockRPCServer(t *testing.T, svc cloudv2connect.DaemonServiceHandler) *httptest.Server {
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

func w3FreeTCPAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func w3SetupAppEnv(t *testing.T, backendURL string) string {
	t.Helper()
	log.InitTest()
	origPaths := config.C.Paths
	origSFTP := config.C.SFTP
	origServers := config.C.Servers
	origHB := config.C.Heartbeat
	t.Cleanup(func() {
		config.C.Paths = origPaths
		config.C.SFTP = origSFTP
		config.C.Servers = origServers
		config.C.Heartbeat = origHB
	})

	root := t.TempDir()
	t.Setenv("AELION_DATA_DIR", root)
	t.Setenv("AELION_RPC_URL", "")
	t.Setenv("AELION_RPC_HTTP2_PORT", "")
	t.Setenv("AELION_ADMIN_BIND", "tcp:"+w3FreeTCPAddr(t))

	config.C.Paths.Servers = filepath.Join(root, "servers")
	config.C.Paths.Templates = filepath.Join(root, "templates")
	config.C.Paths.Logs = filepath.Join(root, "logs")
	config.C.Paths.Cache = filepath.Join(root, "cache")
	config.C.Paths.Backups = filepath.Join(root, "backups")
	config.C.SFTP.Enabled = false
	config.C.Servers.StatsIntervalMs = 500 // exercises < 1000ms clamp
	config.C.Heartbeat.Interval = 60000    // prevent periodic heartbeat from racing stream close

	pub, priv, err := auth.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	dataDir := paths.DataDir()
	if err := fsperm.MkdirAll(dataDir); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveCredentials(dataDir, &auth.Credentials{
		NodeID:         "node-w3-app",
		NodeName:       "w3-app-node",
		PublicKey:      pub,
		PrivateKey:     priv,
		BackendURL:     backendURL,
		KeyRotationDue: "2020-01-01T00:00:00Z", // overdue to hit rotation warning
	}); err != nil {
		t.Fatal(err)
	}
	return root
}

func w3WaitAdminStatus(t *testing.T, timeout time.Duration, pred func(*admin.RuntimeStatus) bool) *admin.RuntimeStatus {
	t.Helper()
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		st, err := admin.GetStatus(ctx)
		cancel()
		if err == nil && st != nil && pred(st) {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for admin status condition; last st=%+v err=%v", st, err)
		}
		<-ticker.C
	}
}

func TestW3StartDaemon_ConnectReconnectLockedAndShutdown(t *testing.T) {
	var connCount atomic.Int32
	secondConnected := make(chan struct{}, 1)
	svc := &w3MockDaemonRPC{
		sessionFn: func(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			n := connCount.Add(1)
			// Drain heartbeat + hardware update, then round-trip a Ping so the client
			// send goroutine is 100% idle before closing the stream.
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			pingCID := "app-sync"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			_, _ = stream.Receive()
			if n == 1 {
				return connect.NewError(connect.CodeUnavailable, errors.New("temporary drop"))
			}
			select {
			case secondConnected <- struct{}{}:
			default:
			}
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("node is locked"))
		},
	}
	ts := w3StartMockRPCServer(t, svc)
	w3SetupAppEnv(t, ts.URL)

	// Spawn a live stale process and write .aelion-runtime.ae so StartDaemon exercises
	// KillStaleRuntimeServers returning n > 0.
	staleDir := filepath.Join(config.C.Paths.Servers, "stale-srv")
	if err := fsperm.MkdirAll(staleDir); err != nil {
		t.Fatal(err)
	}
	helper := exec.Command(os.Args[0], "-test.run=^TestW3AppHelperSubprocess$")
	helper.Env = append(os.Environ(), "AELION_W3_APP_HELPER=1")
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	helperExited := make(chan struct{})
	go func() {
		_ = helper.Wait()
		close(helperExited)
	}()
	t.Cleanup(func() {
		if helper.Process != nil {
			_ = helper.Process.Kill()
		}
		<-helperExited
	})
	recRaw, _ := json.Marshal(map[string]any{
		"serverId":  "stale-srv",
		"pid":       helper.Process.Pid,
		"startedAt": time.Now().UTC().Format(time.RFC3339),
	})
	if err := fsperm.WriteFile(filepath.Join(staleDir, ".aelion-runtime.ae"), recRaw); err != nil {
		t.Fatal(err)
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- StartDaemon()
	}()

	// Wait for reconnect (2nd session) and locked disconnect state on admin API.
	// Allow generous timeout under parallel Windows taskkill load.
	select {
	case <-secondConnected:
	case <-time.After(30 * time.Second):
		RequestShutdown()
		t.Fatal("timed out waiting for second RPC connection")
	}

	w3WaitAdminStatus(t, 15*time.Second, func(st *admin.RuntimeStatus) bool {
		return st.RpcStatus == admin.RpcStatusDisconnected && st.LastError == "locked"
	})

	// Trigger graceful shutdown via admin HTTP /shutdown endpoint.
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	if err := admin.RequestShutdown(shutCtx); err != nil {
		RequestShutdown()
		t.Fatalf("admin.RequestShutdown: %v", err)
	}

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("StartDaemon returned error: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("StartDaemon did not exit after shutdown")
	}
}

func TestW3StartDaemon_AuthErrorAndSFTPFailureLog(t *testing.T) {
	svc := &w3MockDaemonRPC{
		sessionFn: func(_ context.Context, stream *connect.BidiStream[services.DaemonEvent, services.ControlEvent]) error {
			// Drain initial heartbeat + hardware update and round-trip a Ping so send goroutine stays idle.
			_, _ = stream.Receive()
			_, _ = stream.Receive()
			pingCID := "app-auth-sync"
			_ = stream.Send(&services.ControlEvent{
				CorrelationId: &pingCID,
				Event:         &services.ControlEvent_Ping{Ping: &services.Ping{}},
			})
			_, _ = stream.Receive()
			return connect.NewError(connect.CodeUnauthenticated, errors.New("revoked key"))
		},
	}
	ts := w3StartMockRPCServer(t, svc)
	w3SetupAppEnv(t, ts.URL)

	// Occupy a TCP port and point SFTP at it so sftp.Default.Start logs an error cleanly.
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busyLn.Close() }()
	config.C.SFTP.Enabled = true
	config.C.SFTP.Port = busyLn.Addr().(*net.TCPAddr).Port

	errCh := make(chan error, 1)
	go func() {
		errCh <- StartDaemon()
	}()

	w3WaitAdminStatus(t, 15*time.Second, func(st *admin.RuntimeStatus) bool {
		return st.RpcStatus == admin.RpcStatusAuthFailed
	})

	RequestShutdown()
	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("StartDaemon auth error shutdown: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("StartDaemon did not exit after RequestShutdown")
	}
}

func TestW3StartDaemon_StartupErrorPaths(t *testing.T) {
	t.Run("mkdir cache directory fails over regular file", func(t *testing.T) {
		root := w3SetupAppEnv(t, "http://127.0.0.1:1")
		blocker := filepath.Join(root, "cache-blocker")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		config.C.Paths.Cache = filepath.Join(blocker, "nested")
		err := StartDaemon()
		if err == nil {
			t.Fatal("expected MkdirAll error for blocked cache path")
		}
	})

	t.Run("invalid admin bind fails admin.NewServer", func(t *testing.T) {
		w3SetupAppEnv(t, "http://127.0.0.1:1")
		t.Setenv("AELION_ADMIN_BIND", "bogus-bind")
		err := StartDaemon()
		if err == nil {
			t.Fatal("expected admin.NewServer error")
		}
	})

	t.Run("occupied admin port fails adminSrv.Start", func(t *testing.T) {
		w3SetupAppEnv(t, "http://127.0.0.1:1")
		busyLn, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = busyLn.Close() }()
		t.Setenv("AELION_ADMIN_BIND", "tcp:"+busyLn.Addr().String())
		if err := StartDaemon(); err == nil {
			t.Fatal("expected adminSrv.Start bind conflict error")
		}
	})
}

func TestW3GracefulShutdown_RemoveEphemeralErrorAndScheduleAfterCancel(t *testing.T) {
	log.InitTest()
	origServers := config.C.Paths.Servers
	t.Cleanup(func() { config.C.Paths.Servers = origServers })

	// Regular file at Servers path causes os.ReadDir error in RemoveEphemeralServerData.
	serversFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(serversFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.C.Paths.Servers = serversFile

	d := &Daemon{}
	if err := d.gracefulShutdown(nil); err != nil {
		t.Fatalf("gracefulShutdown: %v", err)
	}

	// Cover scheduleAfter inner ctx.Err() guard by cancelling immediately before timer fires.
	var mu sync.Mutex
	ran := false
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	d.scheduleAfter(ctx, 5*time.Millisecond, func() {
		mu.Lock()
		ran = true
		mu.Unlock()
	})
	cancel()
	// Wait slightly past timer using AfterFunc synchronization rather than sleep.
	time.AfterFunc(30*time.Millisecond, func() { close(done) })
	<-done
	d.stopReconnectTimer()
	mu.Lock()
	defer mu.Unlock()
	if ran {
		t.Fatal("callback should not run after context cancellation")
	}
}
