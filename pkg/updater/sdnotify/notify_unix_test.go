//go:build !windows

package sdnotify

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestResolveSocketName(t *testing.T) {
	tests := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "/run/systemd/notify", want: "/run/systemd/notify"},
		{raw: "@org/freedesktop/systemd1/notify", want: "\x00org/freedesktop/systemd1/notify"},
		{raw: "@", wantErr: true},
		{raw: "relative/socket", wantErr: true},
		{raw: "", wantErr: true},
	}
	for _, tc := range tests {
		got, err := resolveSocketName(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("resolveSocketName(%q) = %q, want error", tc.raw, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("resolveSocketName(%q) = (%q, %v), want (%q, nil)", tc.raw, got, err, tc.want)
		}
	}
}

func TestNotifyNoOpAndValidation(t *testing.T) {
	t.Run("unset NOTIFY_SOCKET is clean no-op", func(t *testing.T) {
		t.Setenv(envNotifySocket, "")
		sent, err := Notify(StateReady)
		if sent || err != nil {
			t.Fatalf("Notify(unset) = (%v, %v), want (false, nil)", sent, err)
		}
	})

	t.Run("empty state is clean no-op", func(t *testing.T) {
		t.Setenv(envNotifySocket, "/run/systemd/notify")
		sent, err := Notify("")
		if sent || err != nil {
			t.Fatalf("Notify(empty) = (%v, %v), want (false, nil)", sent, err)
		}
	})

	t.Run("invalid socket prefix returns error", func(t *testing.T) {
		t.Setenv(envNotifySocket, "relative/path.sock")
		sent, err := Notify(StateReady)
		if sent || err == nil || !strings.Contains(err.Error(), "must start with") {
			t.Fatalf("Notify(invalid) = (%v, %v), want prefix error", sent, err)
		}
	})

	t.Run("missing socket path returns dial error", func(t *testing.T) {
		t.Setenv(envNotifySocket, filepath.Join(t.TempDir(), "missing.sock"))
		sent, err := Notify(StateReady)
		if sent || err == nil {
			t.Fatalf("Notify(missing) = (%v, %v), want dial error", sent, err)
		}
	})
}

func shortUnixSockPath(t *testing.T, name string) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "sdn-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, name)
}

func TestNotifyFilesystemUnixgramSocket(t *testing.T) {
	sockPath := shortUnixSockPath(t, "s.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sockPath, Net: "unixgram"})
	if err != nil {
		t.Fatalf("ListenUnixgram: %v", err)
	}
	defer func() { _ = conn.Close() }()

	t.Setenv(envNotifySocket, sockPath)

	payload := StateReady + "\nSTATUS=Serving Aelion Panel"
	sent, err := Notify(payload)
	if !sent || err != nil {
		t.Fatalf("Notify() = (%v, %v), want (true, nil)", sent, err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 256)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read from unixgram socket: %v", err)
	}
	if got := string(buf[:n]); got != payload {
		t.Fatalf("received %q, want %q", got, payload)
	}
}

func TestNotifyAbstractSocketLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("abstract unix sockets are Linux-only")
	}

	abstractName := fmt.Sprintf("aelion-sdnotify-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{
		Name: "\x00" + abstractName,
		Net:  "unixgram",
	})
	if err != nil {
		t.Fatalf("ListenUnixgram(abstract): %v", err)
	}
	defer func() { _ = conn.Close() }()

	t.Setenv(envNotifySocket, "@"+abstractName)

	sent, err := Notify(StateWatchdog)
	if !sent || err != nil {
		t.Fatalf("Notify(@abstract) = (%v, %v), want (true, nil)", sent, err)
	}

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 128)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read abstract socket: %v", err)
	}
	if got := string(buf[:n]); got != StateWatchdog {
		t.Fatalf("received %q, want %q", got, StateWatchdog)
	}
}

func TestStartWatchdogEndToEndUnixgram(t *testing.T) {
	sockPath := shortUnixSockPath(t, "wd.sock")
	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: sockPath, Net: "unixgram"})
	if err != nil {
		t.Fatalf("ListenUnixgram: %v", err)
	}
	defer func() { _ = conn.Close() }()

	t.Setenv(envNotifySocket, sockPath)

	stop := StartWatchdog(context.Background(), 200*time.Millisecond, func(context.Context) error {
		return nil
	}, func(err error) {
		t.Errorf("unexpected watchdog warning: %v", err)
	})
	defer stop()

	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 128)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read WATCHDOG=1: %v", err)
	}
	if got := string(buf[:n]); got != StateWatchdog {
		t.Fatalf("received %q, want %q", got, StateWatchdog)
	}
}
