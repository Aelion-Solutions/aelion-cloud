package ctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/admin"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
)

func init() {
	log.InitTest()
}

// TestCtlHelperSleepProcess is a subprocess helper used to test real process
// stop/kill paths cleanly on both Windows and Linux without shell dependencies.
func TestCtlHelperSleepProcess(t *testing.T) {
	if os.Getenv("AELION_CTL_TEST_HELPER") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}

func spawnHelperProcess(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCtlHelperSleepProcess$")
	cmd.Env = append(os.Environ(), "AELION_CTL_TEST_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	return cmd
}

func writeTestPIDRecord(t *testing.T, rec pidRecord) {
	t.Helper()
	if err := fsperm.MkdirAll(paths.DataDir()); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(pidFilePath(), raw); err != nil {
		t.Fatal(err)
	}
}

func TestResolveCleanupPaths(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)

	t.Run("none selected", func(t *testing.T) {
		got := resolveCleanupPaths(CleanupOptions{})
		if len(got) != 0 {
			t.Fatalf("expected 0 paths, got %v", got)
		}
	})

	t.Run("all deduplicates with individual flags", func(t *testing.T) {
		got := resolveCleanupPaths(CleanupOptions{
			All:         true,
			Servers:     true,
			Logs:        true,
			Credentials: true,
			Templates:   true,
			Backups:     true,
			Runtime:     true,
		})
		// servers, logs, credentials, templates, backups, daemon.pid, remote-config.ae, admin.sock = 8 unique
		if len(got) != 8 {
			t.Fatalf("expected 8 unique paths, got %d: %v", len(got), got)
		}
		seen := make(map[string]bool)
		for _, p := range got {
			if seen[p] {
				t.Fatalf("duplicate path %q in %v", p, got)
			}
			seen[p] = true
		}
	})

	t.Run("individual selections", func(t *testing.T) {
		got := resolveCleanupPaths(CleanupOptions{Servers: true, Credentials: true})
		if len(got) != 2 {
			t.Fatalf("expected 2 paths, got %v", got)
		}
	})
}

func TestPerformCleanup(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)

	if err := fsperm.MkdirAll(paths.ServersDir()); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(paths.ServersDir(), "s1.txt"), []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(paths.DataDir()); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(paths.DataDir(), "daemon.pid"), []byte(`{"pid":1}`)); err != nil {
		t.Fatal(err)
	}

	res := PerformCleanup(CleanupOptions{Servers: true, Runtime: true, Logs: true})
	if len(res.Errors) != 0 {
		t.Fatalf("unexpected errors: %+v", res.Errors)
	}
	// ServersDir and daemon.pid existed -> 2 deleted; LogsDir, remote-config.ae, admin.sock skipped -> 3 skipped.
	if len(res.Deleted) != 2 {
		t.Fatalf("deleted = %v, want 2 items", res.Deleted)
	}
	if len(res.Skipped) != 3 {
		t.Fatalf("skipped = %v, want 3 items", res.Skipped)
	}
	if _, err := os.Stat(paths.ServersDir()); !os.IsNotExist(err) {
		t.Fatal("expected servers dir to be removed")
	}
	if _, err := os.Stat(filepath.Join(paths.DataDir(), "daemon.pid")); !os.IsNotExist(err) {
		t.Fatal("expected daemon.pid to be removed")
	}
}

func TestRemovePath_NotExist(t *testing.T) {
	err := removePath(filepath.Join(t.TempDir(), "does-not-exist"))
	if !os.IsNotExist(err) {
		t.Fatalf("expected not-exist error, got %v", err)
	}
}

func TestIsFileLocked(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"windows lock", errors.New("The process cannot access the file because it is being used by another process"), true},
		{"unix busy", errors.New("unlink: device or resource busy"), true},
		{"other error", errors.New("permission denied"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isFileLocked(tc.err); got != tc.want {
				t.Fatalf("isFileLocked(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestDescribeCleanup(t *testing.T) {
	cases := []struct {
		name      string
		opts      CleanupOptions
		wantCount int
		wantSub   string
	}{
		{"all", CleanupOptions{All: true}, 1, "All data"},
		{"empty", CleanupOptions{}, 1, "(nothing selected)"},
		{"servers", CleanupOptions{Servers: true}, 1, "server data"},
		{"logs", CleanupOptions{Logs: true}, 1, "Log files"},
		{"credentials", CleanupOptions{Credentials: true}, 1, "credentials"},
		{"templates", CleanupOptions{Templates: true}, 1, "Template cache"},
		{"backups", CleanupOptions{Backups: true}, 1, "Backups"},
		{"runtime", CleanupOptions{Runtime: true}, 1, "Runtime files"},
		{"multiple", CleanupOptions{Servers: true, Logs: true, Runtime: true}, 3, "server data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DescribeCleanup(tc.opts)
			if len(got) != tc.wantCount {
				t.Fatalf("len = %d (%v), want %d", len(got), got, tc.wantCount)
			}
			if !strings.Contains(strings.Join(got, " | "), tc.wantSub) {
				t.Fatalf("items %v missing %q", got, tc.wantSub)
			}
		})
	}
}

func TestConfirmAndConfirmDanger(t *testing.T) {
	t.Run("force=1 returns true", func(t *testing.T) {
		t.Setenv("AELION_FORCE", "1")
		if !Confirm("proceed?") {
			t.Fatal("expected Confirm true with AELION_FORCE=1")
		}
		if !ConfirmDanger("wipe?") {
			t.Fatal("expected ConfirmDanger true with AELION_FORCE=1")
		}
	})

	t.Run("force=true returns true", func(t *testing.T) {
		t.Setenv("AELION_FORCE", "true")
		if !Confirm("proceed?") {
			t.Fatal("expected Confirm true with AELION_FORCE=true")
		}
	})

	t.Run("non-tty stdin returns false without force", func(t *testing.T) {
		t.Setenv("AELION_FORCE", "")
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			_ = r.Close()
			_ = w.Close()
		}()
		origStdin := os.Stdin
		os.Stdin = r
		defer func() { os.Stdin = origStdin }()

		if Confirm("proceed?") {
			t.Fatal("expected Confirm false on non-tty stdin")
		}
		if ConfirmDanger("wipe?") {
			t.Fatal("expected ConfirmDanger false on non-tty stdin")
		}
	})
}

func TestProcessAliveAndReadPIDFile(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	if processAlive(0) || processAlive(-5) {
		t.Fatal("expected non-positive PID to be dead")
	}
	if !processAlive(os.Getpid()) {
		t.Fatal("expected current process PID to be alive")
	}
	if processAlive(99999999) {
		t.Fatal("expected bogus PID to be dead")
	}

	if _, err := readPIDFile(); err == nil {
		t.Fatal("expected error reading missing PID file")
	}

	if err := fsperm.MkdirAll(paths.DataDir()); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(pidFilePath(), []byte("{not json")); err != nil {
		t.Fatal(err)
	}
	if _, err := readPIDFile(); err == nil {
		t.Fatal("expected error reading invalid JSON PID file")
	}

	// Fallback from CreatedAt when StartedAt is empty.
	created := time.Now().UTC().Format(time.RFC3339)
	writeTestPIDRecord(t, pidRecord{PID: os.Getpid(), CreatedAt: created, Command: "aelion-daemon"})
	rec, err := readPIDFile()
	if err != nil {
		t.Fatalf("readPIDFile: %v", err)
	}
	if rec.StartedAt != created || rec.PID != os.Getpid() {
		t.Fatalf("unexpected record: %+v", rec)
	}
}

func TestGetDaemonStatus(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	st, err := GetDaemonStatus()
	if err != nil || st.Running {
		t.Fatalf("missing pid: st=%+v err=%v", st, err)
	}

	writeTestPIDRecord(t, pidRecord{PID: 0})
	st, err = GetDaemonStatus()
	if err != nil || st.Running {
		t.Fatalf("zero pid: st=%+v err=%v", st, err)
	}

	writeTestPIDRecord(t, pidRecord{PID: 99999999})
	st, err = GetDaemonStatus()
	if err != nil || st.Running {
		t.Fatalf("dead pid: st=%+v err=%v", st, err)
	}
	if _, statErr := os.Stat(pidFilePath()); !os.IsNotExist(statErr) {
		t.Fatal("expected stale PID file to be removed")
	}

	started := time.Now().Add(-2 * time.Minute).UTC().Format(time.RFC3339)
	writeTestPIDRecord(t, pidRecord{PID: os.Getpid(), StartedAt: started, Command: "aelion-daemon"})
	st, err = GetDaemonStatus()
	if err != nil || !st.Running || st.PID != os.Getpid() || st.Uptime == "" {
		t.Fatalf("alive pid: st=%+v err=%v", st, err)
	}
}

func TestStartDaemon_AlreadyRunningAndMissingBinary(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	started := time.Now().UTC().Format(time.RFC3339)
	writeTestPIDRecord(t, pidRecord{PID: os.Getpid(), StartedAt: started, Command: "aelion-daemon"})
	st, err := StartDaemon()
	if err != nil || !st.Running || st.PID != os.Getpid() {
		t.Fatalf("already running: st=%+v err=%v", st, err)
	}

	_ = os.Remove(pidFilePath())
	t.Setenv("AELION_DAEMON_BINARY", filepath.Join(t.TempDir(), "nonexistent-daemon-bin"))
	_, err = StartDaemon()
	if err == nil || !strings.Contains(err.Error(), "aelion-daemon not found") {
		t.Fatalf("expected missing binary error, got %v", err)
	}
}

func TestStopDaemon_NoProcessAndStalePID(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	st, err := StopDaemon(false)
	if err != nil || st.Running {
		t.Fatalf("missing pid: st=%+v err=%v", st, err)
	}

	writeTestPIDRecord(t, pidRecord{PID: 99999999})
	st, err = StopDaemon(false)
	if err != nil || st.Running {
		t.Fatalf("stale pid: st=%+v err=%v", st, err)
	}
	if _, statErr := os.Stat(pidFilePath()); !os.IsNotExist(statErr) {
		t.Fatal("expected stale PID file removed")
	}
}

func TestStopDaemon_ForceKillsHelperProcess(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	cmd := spawnHelperProcess(t)
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()

	writeTestPIDRecord(t, pidRecord{PID: cmd.Process.Pid, StartedAt: time.Now().UTC().Format(time.RFC3339)})
	st, err := StopDaemon(true)
	if err != nil {
		t.Fatalf("StopDaemon(true): %v", err)
	}
	if st.Running {
		t.Fatalf("expected Running=false, got %+v", st)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("helper process did not exit")
	}
	if _, statErr := os.Stat(pidFilePath()); !os.IsNotExist(statErr) {
		t.Fatal("expected pid file removed after force stop")
	}
}

func TestStopDaemon_GracefulViaAdminShutdown(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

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

	cmd := spawnHelperProcess(t)
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	srv.SetOnShutdown(func() {
		_ = cmd.Process.Kill()
	})

	writeTestPIDRecord(t, pidRecord{PID: cmd.Process.Pid, StartedAt: time.Now().UTC().Format(time.RFC3339)})
	st, err := StopDaemon(false)
	if err != nil {
		t.Fatalf("StopDaemon(false): %v", err)
	}
	if st.Running {
		t.Fatalf("expected Running=false after graceful stop, got %+v", st)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("helper process did not exit on graceful shutdown")
	}
}

func TestTailLogs(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())

	got, err := TailLogs(10)
	if err != nil || got != "(No logs available)" {
		t.Fatalf("missing log: got=%q err=%v", got, err)
	}

	if err := fsperm.MkdirAll(paths.LogsDir()); err != nil {
		t.Fatal(err)
	}
	lp, err := logFilePath()
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Join([]string{"line1", "line2", "line3", "line4", "line5"}, "\n")
	if err := fsperm.WriteFile(lp, []byte(content)); err != nil {
		t.Fatal(err)
	}

	got, err = TailLogs(2)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "line4") || !strings.Contains(got, "line5") || strings.Contains(got, "line1") {
		t.Fatalf("TailLogs(2) = %q", got)
	}

	// Non-positive lines defaults to 50 and returns all 5 lines.
	got, err = TailLogs(0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "line1") || !strings.Contains(got, "line5") {
		t.Fatalf("TailLogs(0) = %q", got)
	}
}

func TestFollowLogs(t *testing.T) {
	t.Setenv("AELION_DATA_DIR", t.TempDir())
	if err := fsperm.MkdirAll(paths.LogsDir()); err != nil {
		t.Fatal(err)
	}
	lp, err := logFilePath()
	if err != nil {
		t.Fatal(err)
	}

	// Start with no file, then create, append, and truncate while FollowLogs runs.
	ctx, cancel := context.WithTimeout(context.Background(), 900*time.Millisecond)
	defer cancel()

	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = fsperm.WriteFile(lp, []byte("first line\nsecond line\n"))
		time.Sleep(300 * time.Millisecond)
		// Truncate smaller to exercise size < offset reset branch.
		_ = fsperm.WriteFile(lp, []byte("a\n"))
	}()

	if err := FollowLogs(ctx, 0); err != nil {
		t.Fatalf("FollowLogs (created later): %v", err)
	}

	// Existing file with historyLines > 0 and fewer historyLines than total lines.
	if err := fsperm.WriteFile(lp, []byte("h1\nh2\nh3\nh4\n")); err != nil {
		t.Fatal(err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel2()
	if err := FollowLogs(ctx2, 2); err != nil {
		t.Fatalf("FollowLogs (with history): %v", err)
	}
}

func TestFormatUptime(t *testing.T) {
	if got := formatUptime("not-a-timestamp"); got != "" {
		t.Fatalf("invalid timestamp = %q, want empty", got)
	}
	secAgo := time.Now().Add(-95 * time.Second).UTC().Format(time.RFC3339)
	if got := formatUptime(secAgo); !strings.Contains(got, "m ") || !strings.HasSuffix(got, "s") {
		t.Fatalf("minute uptime = %q", got)
	}
	hrsAgo := time.Now().Add(-(3*time.Hour + 15*time.Minute)).UTC().Format(time.RFC3339)
	if got := formatUptime(hrsAgo); !strings.Contains(got, "3h ") {
		t.Fatalf("hour uptime = %q", got)
	}
	daysAgo := time.Now().Add(-(50 * time.Hour)).UTC().Format(time.RFC3339)
	if got := formatUptime(daysAgo); !strings.Contains(got, "2d ") {
		t.Fatalf("day uptime = %q", got)
	}
}

func TestFileSizeAndReadNewBytes(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.log")
	if sz := fileSize(missing); sz != 0 {
		t.Fatalf("missing fileSize = %d, want 0", sz)
	}
	if s := readNewBytes(missing, 0); s != "" {
		t.Fatalf("missing readNewBytes = %q, want empty", s)
	}

	f := filepath.Join(dir, "out.log")
	if err := fsperm.WriteFile(f, []byte("hello world")); err != nil {
		t.Fatal(err)
	}
	if sz := fileSize(f); sz != 11 {
		t.Fatalf("fileSize = %d, want 11", sz)
	}
	if got := readNewBytes(f, 6); got != "world" {
		t.Fatalf("readNewBytes(6) = %q, want world", got)
	}
	if got := readNewBytes(f, 11); got != "" {
		t.Fatalf("readNewBytes(11) = %q, want empty", got)
	}
}

func TestUnregister(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("AELION_DATA_DIR", dataRoot)
	dataDir := paths.DataDir()

	// Not registered -> returns false, nil.
	ok, err := Unregister(dataDir)
	if err != nil || ok {
		t.Fatalf("not registered: ok=%v err=%v", ok, err)
	}

	// Registered, daemon stopped -> deletes credentials and returns true, nil.
	if err := auth.SaveCredentials(dataDir, &auth.Credentials{NodeID: "n1"}); err != nil {
		t.Fatal(err)
	}
	ok, err = Unregister(dataDir)
	if err != nil || !ok {
		t.Fatalf("registered stopped: ok=%v err=%v", ok, err)
	}
	if auth.CredentialsExist(dataDir) {
		t.Fatal("expected credentials to be deleted")
	}
}

func TestProcessHelpersZeroPID(t *testing.T) {
	if err := stopProcessGraceful(0); err != nil {
		t.Fatalf("stopProcessGraceful(0): %v", err)
	}
	if err := terminateProcess(0); err != nil {
		t.Fatalf("terminateProcess(0): %v", err)
	}
	waitProcessExit(0, 10*time.Millisecond)
	cmd := exec.Command("echo", fmt.Sprintf("%d", 1))
	configureDetachedCommand(cmd)
}
