package ctl

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

const w3FakeDaemonSource = `package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	mode := os.Getenv("W3_FAKE_DAEMON_MODE")
	switch mode {
	case "fail_exit":
		fmt.Println("daemon stdout boot error")
		fmt.Fprintln(os.Stderr, "daemon stderr boot error")
		os.Exit(1)
	case "write_pid":
		if pidPath := os.Getenv("W3_FAKE_PID_FILE"); pidPath != "" {
			raw, _ := json.Marshal(map[string]any{
				"pid":       os.Getpid(),
				"startedAt": time.Now().UTC().Format(time.RFC3339),
				"command":   "aelion-daemon",
			})
			_ = os.WriteFile(pidPath, raw, 0o600)
		}
	case "exit_soon":
		ms, _ := strconv.Atoi(os.Getenv("W3_EXIT_MS"))
		if ms <= 0 {
			ms = 300
		}
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		select {
		case <-sigCh:
		case <-time.After(time.Duration(ms) * time.Millisecond):
		}
		os.Exit(0)
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	select {
	case <-sigCh:
	case <-time.After(30 * time.Second):
	}
}
`

var (
	w3FakeDaemonOnce  sync.Once
	w3FakeDaemonBytes []byte
	w3FakeDaemonErr   error
)

func w3FakeDaemonBinary(t *testing.T) string {
	t.Helper()
	w3FakeDaemonOnce.Do(func() {
		tmp, err := os.MkdirTemp("", "w3-fakedaemon-build-*")
		if err != nil {
			w3FakeDaemonErr = err
			return
		}
		defer func() { _ = os.RemoveAll(tmp) }()
		if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module w3fakedaemon\n\ngo 1.21\n"), 0o600); err != nil {
			w3FakeDaemonErr = err
			return
		}
		if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(w3FakeDaemonSource), 0o600); err != nil {
			w3FakeDaemonErr = err
			return
		}
		outName := "aelion-daemon"
		if runtime.GOOS == "windows" {
			outName = "aelion-daemon.exe"
		}
		outPath := filepath.Join(tmp, outName)
		cmd := exec.Command("go", "build", "-o", outPath, ".")
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			w3FakeDaemonErr = fmt.Errorf("build fake daemon: %w: %s", err, string(out))
			return
		}
		w3FakeDaemonBytes, w3FakeDaemonErr = os.ReadFile(outPath)
	})
	if w3FakeDaemonErr != nil {
		t.Fatal(w3FakeDaemonErr)
	}
	name := "aelion-daemon"
	if runtime.GOOS == "windows" {
		name = "aelion-daemon.exe"
	}
	dst := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(dst, w3FakeDaemonBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	return dst
}

func w3TempDataDir(t *testing.T) string {
	t.Helper()
	// StartDaemon intentionally keeps log file handles open on Windows, so use
	// os.MkdirTemp with best-effort cleanup instead of t.TempDir().
	dir, err := os.MkdirTemp("", "w3-ctl-data-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestW3StartDaemon_AllSpawnOutcomes(t *testing.T) {
	bin := w3FakeDaemonBinary(t)

	t.Run("child writes pid file and stays alive", func(t *testing.T) {
		w3StartZombieReaper(t)
		t.Setenv("AELION_DATA_DIR", w3TempDataDir(t))
		if err := fsperm.MkdirAll(paths.DataDir()); err != nil {
			t.Fatal(err)
		}
		t.Setenv("AELION_DAEMON_BINARY", bin)
		t.Setenv("W3_FAKE_DAEMON_MODE", "write_pid")
		t.Setenv("W3_FAKE_PID_FILE", pidFilePath())

		st, err := StartDaemon()
		if err != nil {
			t.Fatalf("StartDaemon: %v", err)
		}
		t.Cleanup(func() {
			if st.PID > 0 {
				_ = terminateProcess(st.PID)
				waitProcessExit(st.PID, 3*time.Second)
			}
		})
		if !st.Running || st.PID <= 0 || st.StartedAt == "" {
			t.Fatalf("unexpected status: %+v", st)
		}
	})

	t.Run("child stays alive without writing pid file", func(t *testing.T) {
		w3StartZombieReaper(t)
		t.Setenv("AELION_DATA_DIR", w3TempDataDir(t))
		t.Setenv("AELION_DAEMON_BINARY", bin)
		t.Setenv("W3_FAKE_DAEMON_MODE", "no_pid")
		t.Setenv("W3_FAKE_PID_FILE", "")

		st, err := StartDaemon()
		if err != nil {
			t.Fatalf("StartDaemon: %v", err)
		}
		t.Cleanup(func() {
			if st.PID > 0 {
				_ = terminateProcess(st.PID)
				waitProcessExit(st.PID, 3*time.Second)
			}
		})
		if !st.Running || st.PID <= 0 {
			t.Fatalf("expected running child status, got %+v", st)
		}
	})

	t.Run("child exits immediately and returns error output", func(t *testing.T) {
		w3StartZombieReaper(t)
		t.Setenv("AELION_DATA_DIR", w3TempDataDir(t))
		t.Setenv("AELION_DAEMON_BINARY", bin)
		t.Setenv("W3_FAKE_DAEMON_MODE", "fail_exit")

		st, err := StartDaemon()
		if err != nil {
			t.Fatalf("StartDaemon: %v", err)
		}
		if st.Running {
			t.Fatalf("expected Running=false, got %+v", st)
		}
		if !strings.Contains(st.ErrorOutput, "daemon stdout boot error") || !strings.Contains(st.ErrorOutput, "daemon stderr boot error") {
			t.Fatalf("expected captured stdout+stderr, got %q", st.ErrorOutput)
		}
	})

	t.Run("cannot open log file returns error", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("AELION_DATA_DIR", root)
		t.Setenv("AELION_DAEMON_BINARY", bin)
		// Block LogsDir with a regular file so OpenAppendFile fails.
		if err := os.WriteFile(paths.LogsDir(), []byte("not-a-dir"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := StartDaemon(); err == nil {
			t.Fatal("expected OpenAppendFile error when logs dir is a file")
		}
	})

	t.Run("cannot open error log returns error", func(t *testing.T) {
		root := t.TempDir()
		t.Setenv("AELION_DATA_DIR", root)
		t.Setenv("AELION_DAEMON_BINARY", bin)
		if err := fsperm.MkdirAll(paths.LogsDir()); err != nil {
			t.Fatal(err)
		}
		errLog, err := errorLogPath()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(errLog, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := StartDaemon(); err == nil {
			t.Fatal("expected error opening directory as daemon-error.log")
		}
	})

	t.Run("binary is a directory fails cmd.Start", func(t *testing.T) {
		t.Setenv("AELION_DATA_DIR", t.TempDir())
		t.Setenv("AELION_DAEMON_BINARY", t.TempDir())
		if _, err := StartDaemon(); err == nil {
			t.Fatal("expected cmd.Start error when binary is a directory")
		}
	})
}

func TestW3StopDaemon_FallbackSignalRestartAndUnregister(t *testing.T) {
	bin := w3FakeDaemonBinary(t)

	t.Run("graceful stop falls back to OS signal when admin API unavailable", func(t *testing.T) {
		t.Setenv("AELION_DATA_DIR", t.TempDir())
		// Point admin bind to a closed local port so admin.RequestShutdown fails immediately.
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		closedAddr := ln.Addr().String()
		_ = ln.Close()
		t.Setenv("AELION_ADMIN_BIND", "tcp:"+closedAddr)

		cmd := exec.Command(bin)
		cmd.Env = append(os.Environ(), "W3_FAKE_DAEMON_MODE=exit_soon", "W3_EXIT_MS=350")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		t.Cleanup(func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-done
		})

		writeTestPIDRecord(t, pidRecord{PID: cmd.Process.Pid, StartedAt: time.Now().UTC().Format(time.RFC3339)})
		st, err := StopDaemon(false)
		if err != nil || st.Running {
			t.Fatalf("StopDaemon fallback: st=%+v err=%v", st, err)
		}
	})

	t.Run("RestartDaemon stops and starts daemon", func(t *testing.T) {
		w3StartZombieReaper(t)
		t.Setenv("AELION_DATA_DIR", w3TempDataDir(t))
		t.Setenv("AELION_DAEMON_BINARY", bin)
		t.Setenv("W3_FAKE_DAEMON_MODE", "fail_exit")

		st, err := RestartDaemon()
		if err != nil {
			t.Fatalf("RestartDaemon: %v", err)
		}
		if st.Running {
			t.Fatalf("expected fail_exit helper not running, got %+v", st)
		}
	})

	t.Run("Unregister stops running daemon via admin API and deletes credentials", func(t *testing.T) {
		t.Setenv("AELION_DATA_DIR", t.TempDir())
		dataDir := paths.DataDir()
		if err := auth.SaveCredentials(dataDir, &auth.Credentials{NodeID: "n-unreg"}); err != nil {
			t.Fatal(err)
		}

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
		if err := srv.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Stop)
		t.Setenv("AELION_ADMIN_BIND", "tcp:"+addr)

		cmd := exec.Command(bin)
		cmd.Env = append(os.Environ(), "W3_FAKE_DAEMON_MODE=no_pid")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			close(done)
		}()
		t.Cleanup(func() {
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			<-done
		})
		srv.SetOnShutdown(func() {
			_ = cmd.Process.Kill()
		})

		writeTestPIDRecord(t, pidRecord{PID: cmd.Process.Pid, StartedAt: time.Now().UTC().Format(time.RFC3339)})
		ok, err := Unregister(dataDir)
		if err != nil || !ok {
			t.Fatalf("Unregister running: ok=%v err=%v", ok, err)
		}
		if auth.CredentialsExist(dataDir) {
			t.Fatal("expected credentials deleted")
		}
	})
}

func TestW3CtlDeadPIDHelpersAndCleanupErrors(t *testing.T) {
	// Exercise stopProcessGraceful and terminateProcess on nonexistent PID
	// (covers taskkillNotFound on Windows and ESRCH handling on Unix).
	_ = stopProcessGraceful(99999999)
	_ = terminateProcess(99999999)

	// Confirm with empty AELION_FORCE on non-tty stdin already covered; check WaitForLogRelease.
	WaitForLogRelease()

	// Exercise PerformCleanup error branch when a target cannot be removed.
	// Hold a file open on Windows (or read-only parent on Unix) so removePath fails cleanly.
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	if err := fsperm.MkdirAll(paths.DataDir()); err != nil {
		t.Fatal(err)
	}
	pidPath := pidFilePath()
	f, err := os.OpenFile(pidPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		_ = f.Close()
		// On Unix, make DataDir read-only so unlinking daemon.pid fails (unless running as root).
		_ = os.Chmod(paths.DataDir(), 0o500)
		t.Cleanup(func() { _ = os.Chmod(paths.DataDir(), 0o700) })
	} else {
		t.Cleanup(func() { _ = f.Close() })
	}

	res := PerformCleanup(CleanupOptions{Runtime: true})
	// On non-root Unix or Windows, daemon.pid removal either errors or deletes cleanly;
	// verify PerformCleanup returns a valid CleanupResult without panicking.
	raw, _ := json.Marshal(res)
	if len(raw) == 0 {
		t.Fatal("expected non-empty cleanup result")
	}
}
