//go:build !windows

package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartDaemonContext_SystemdReadyWatchdogStoppingWithoutPanel(t *testing.T) {
	// Point the daemon at an unreachable closed loopback port to prove systemd
	// READY=1 and WATCHDOG=1 are emitted independently of panel RPC reachability.
	w3SetupAppEnv(t, "http://"+w3FreeTCPAddr(t))

	sockDir, err := os.MkdirTemp("", "ae-sdn-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	t.Setenv("AELION_ADMIN_BIND", "unix:"+filepath.Join(sockDir, "adm.sock"))

	sockPath := filepath.Join(sockDir, "notify.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sockPath, Net: "unixgram"})
	if err != nil {
		t.Fatalf("ListenUnixgram: %v", err)
	}

	t.Setenv("NOTIFY_SOCKET", sockPath)
	t.Setenv("WATCHDOG_USEC", "200000")
	t.Setenv("WATCHDOG_PID", "")

	msgs := make(chan string, 32)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 512)
		for {
			n, readErr := conn.Read(buf)
			if readErr != nil {
				return
			}
			select {
			case msgs <- string(buf[:n]):
			default:
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() {
		cancel()
		_ = conn.Close()
		<-readerDone
	})

	errCh := make(chan error, 1)
	go func() {
		errCh <- StartDaemonContext(ctx)
	}()

	waitForMsg := func(wantSubstr string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		exited := errCh
		for {
			select {
			case got := <-msgs:
				if strings.Contains(got, wantSubstr) {
					return
				}
			case runErr := <-exited:
				// The message may have been sent right before the exit and still be on its way.
				errCh <- runErr
				exited = nil
				deadline = time.After(time.Second)
			case <-deadline:
				cancel()
				if exited == nil {
					t.Fatalf("StartDaemonContext exited (%v) without emitting %q", <-errCh, wantSubstr)
				}
				t.Fatalf("timed out waiting for sd_notify payload containing %q", wantSubstr)
			}
		}
	}

	waitForMsg("READY=1\nSTATUS=Daemon active")
	waitForMsg("WATCHDOG=1")

	cancel()
	waitForMsg("STOPPING=1\nSTATUS=Stopping servers")

	select {
	case runErr := <-errCh:
		if runErr != nil {
			t.Fatalf("StartDaemonContext returned error: %v", runErr)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("StartDaemonContext did not exit after cancel")
	}
}
