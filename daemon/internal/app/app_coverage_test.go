package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/lock"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

type fakeRPCSession struct {
	flushed      atomic.Bool
	disconnected atomic.Bool
	flushErr     error
}

func (f *fakeRPCSession) Disconnect() error {
	f.disconnected.Store(true)
	return nil
}

func (f *fakeRPCSession) IsConnected() bool {
	return !f.disconnected.Load()
}

func (f *fakeRPCSession) FlushControl(_ context.Context) error {
	f.flushed.Store(true)
	return f.flushErr
}

func newTestAdminServer(t *testing.T) *admin.Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	srv, err := admin.NewServer("tcp:"+addr, admin.RuntimeStatus{RpcStatus: admin.RpcStatusConnected})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestRequestShutdown(t *testing.T) {
	// Safe when no cancel registered.
	setProcessCancel(nil)
	RequestShutdown()

	var called atomic.Bool
	setProcessCancel(func() { called.Store(true) })
	defer setProcessCancel(nil)

	RequestShutdown()
	if !called.Load() {
		t.Fatal("expected RequestShutdown to invoke registered cancel")
	}
}

func TestScheduleReconnect(t *testing.T) {
	log.InitTest()
	d := &Daemon{}
	defer d.stopReconnectTimer()
	adm := newTestAdminServer(t)

	// Cancelled context returns without changing attempts.
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	attempts := 0
	scheduleReconnect(cancelledCtx, d, adm, &attempts, 3, 5*time.Millisecond, "closed", func() {
		t.Error("connect should not run when context is cancelled")
	})
	if attempts != 0 {
		t.Fatalf("attempts = %d, want 0", attempts)
	}

	// Max attempts reached sets disconnected and does not schedule.
	attempts = 3
	scheduleReconnect(context.Background(), d, adm, &attempts, 3, 5*time.Millisecond, "eof", func() {
		t.Error("connect should not run when max attempts reached")
	})
	if attempts != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}

	// Below max attempts increments counter and invokes connect callback.
	attempts = 0
	done := make(chan struct{}, 1)
	scheduleReconnect(context.Background(), d, adm, &attempts, 3, 5*time.Millisecond, "network drop", func() {
		select {
		case done <- struct{}{}:
		default:
		}
	})
	if attempts != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled reconnect callback did not fire")
	}
}

func TestScheduleAfter_AlreadyCancelled(t *testing.T) {
	d := &Daemon{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d.scheduleAfter(ctx, 5*time.Millisecond, func() {
		t.Error("should not fire on cancelled ctx")
	})
	if d.reconnectTimer != nil {
		t.Fatal("expected nil timer when context already cancelled")
	}
}

func TestGracefulShutdown(t *testing.T) {
	log.InitTest()
	origServers := config.C.Paths.Servers
	t.Cleanup(func() { config.C.Paths.Servers = origServers })
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "servers")

	lockDir := t.TempDir()
	h, err := lock.Acquire(lockDir)
	if err != nil {
		t.Fatal(err)
	}
	adm := newTestAdminServer(t)
	sess := &fakeRPCSession{flushErr: context.DeadlineExceeded}

	d := &Daemon{
		dataDir:     lockDir,
		lockHandle:  h,
		rpcSession:  sess,
		adminServer: adm,
	}
	if err := d.gracefulShutdown(nil); err != nil {
		t.Fatalf("gracefulShutdown: %v", err)
	}
	if !sess.flushed.Load() || !sess.disconnected.Load() {
		t.Fatalf("expected session flush and disconnect: flushed=%v disconnected=%v", sess.flushed.Load(), sess.disconnected.Load())
	}
	if _, err := os.Stat(filepath.Join(lockDir, "daemon.pid")); !os.IsNotExist(err) {
		t.Fatal("expected lock file released during gracefulShutdown")
	}
}

func TestStartDaemon_EarlyFailurePaths(t *testing.T) {
	log.InitTest()
	root := t.TempDir()
	t.Setenv("AELION_DATA_DIR", root)

	// 1. Existing live lock prevents StartDaemon.
	h, err := lock.Acquire(paths.DataDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := StartDaemon(); err == nil {
		t.Fatal("expected lock conflict error from StartDaemon")
	}
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}

	// 2. Unregistered dataDir fails self-check (CriticalFailure).
	if err := StartDaemon(); err == nil {
		t.Fatal("expected self-check failure when unregistered")
	}
}
