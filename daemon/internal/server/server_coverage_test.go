package server

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

// TestServerHelperSubprocess is a cross-platform helper subprocess used to
// exercise waitProcess, KillServer, and KillStaleRuntimeServers cleanly.
func TestServerHelperSubprocess(t *testing.T) {
	mode := os.Getenv("AELION_SERVER_TEST_HELPER")
	if mode == "" {
		return
	}
	switch mode {
	case "sleep":
		time.Sleep(30 * time.Second)
	case "exit0":
		os.Exit(0)
	case "exit2":
		os.Exit(2)
	}
}

func spawnServerHelper(t *testing.T, mode string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestServerHelperSubprocess$")
	cmd.Env = append(os.Environ(), "AELION_SERVER_TEST_HELPER="+mode)
	configureHiddenCommand(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server helper (%s): %v", mode, err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		}
	})
	return cmd
}

func TestReadOutputDetectsReadyAndEmitsConsole(t *testing.T) {
	setupServerTestConfig(t)
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-ready")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{servers: make(map[string]*runningServer)}
	var mu sync.Mutex
	var lines []ConsoleMessage
	var statuses []StatusEvent
	mgr.OnConsole = func(msg ConsoleMessage) {
		mu.Lock()
		lines = append(lines, msg)
		mu.Unlock()
	}
	mgr.OnStatus = func(ev StatusEvent) {
		mu.Lock()
		statuses = append(statuses, ev)
		mu.Unlock()
	}

	rs := &runningServer{
		info:      Info{ID: "srv-ready", Name: "Ready", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
		pid:       os.Getpid(),
		status:    cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		startedAt: time.Now(),
	}
	mgr.servers["srv-ready"] = rs

	output := strings.Join([]string{
		"",
		"   ",
		"[12:00:00 INFO]: Loading libraries...",
		`[12:00:01 INFO]: Done (1.234s)! For help, type "help"`,
		`[12:00:02 INFO]: Done (2.000s)! For help, type "help"`,
	}, "\n")
	mgr.readOutput("srv-ready", strings.NewReader(output), cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rs)

	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 3 {
		t.Fatalf("expected 3 non-empty console lines, got %d", len(lines))
	}
	if len(statuses) != 1 || statuses[0].Status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
		t.Fatalf("expected single RUNNING status event, got %+v", statuses)
	}
	if statuses[0].BootDurationMs == nil || *statuses[0].BootDurationMs != 1234 {
		t.Fatalf("BootDurationMs = %v, want 1234", statuses[0].BootDurationMs)
	}
}

func TestWaitProcessExitAndCrashPaths(t *testing.T) {
	setupServerTestConfig(t)

	t.Run("normal exit emits STOPPED", func(t *testing.T) {
		mgr := &Manager{servers: make(map[string]*runningServer)}
		var got StatusEvent
		done := make(chan struct{}, 1)
		mgr.OnStatus = func(ev StatusEvent) {
			got = ev
			select {
			case done <- struct{}{}:
			default:
			}
		}
		cmd := spawnServerHelper(t, "exit0")
		rs := &runningServer{
			info:   Info{ID: "s-ok", Name: "OK"},
			cmd:    cmd,
			pid:    cmd.Process.Pid,
			status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		}
		mgr.servers["s-ok"] = rs
		mgr.waitProcess(rs.info, rs)

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("expected status event")
		}
		if got.Status != cloudv2.ServerStatus_SERVER_STATUS_STOPPED || got.ExitCode == nil || *got.ExitCode != 0 {
			t.Fatalf("unexpected status event: %+v", got)
		}
	})

	t.Run("non-zero exit emits CRASHED", func(t *testing.T) {
		mgr := &Manager{servers: make(map[string]*runningServer)}
		var got StatusEvent
		mgr.OnStatus = func(ev StatusEvent) { got = ev }

		cmd := spawnServerHelper(t, "exit2")
		rs := &runningServer{
			info:   Info{ID: "s-crash", Name: "Crash"},
			cmd:    cmd,
			pid:    cmd.Process.Pid,
			status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		}
		mgr.servers["s-crash"] = rs
		mgr.waitProcess(rs.info, rs)

		if got.Status != cloudv2.ServerStatus_SERVER_STATUS_CRASHED || got.ExitCode == nil || *got.ExitCode != 2 {
			t.Fatalf("unexpected crash event: %+v", got)
		}
	})

	t.Run("intentional stopping suppresses duplicate STOPPED", func(t *testing.T) {
		mgr := &Manager{servers: make(map[string]*runningServer)}
		called := false
		mgr.OnStatus = func(_ StatusEvent) { called = true }

		cmd := spawnServerHelper(t, "exit0")
		rs := &runningServer{
			info:     Info{ID: "s-stopping"},
			cmd:      cmd,
			pid:      cmd.Process.Pid,
			stopping: true,
			status:   cloudv2.ServerStatus_SERVER_STATUS_STOPPING,
		}
		mgr.servers["s-stopping"] = rs
		mgr.waitProcess(rs.info, rs)

		if called {
			t.Fatal("waitProcess must not emit status when stopping=true")
		}
	})
}

func TestKillServerAndKillStaleRuntimeLiveProcess(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	// KillServer terminates a live helper process.
	cmd := spawnServerHelper(t, "sleep")
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	mgr.servers["srv-kill"] = &runningServer{info: Info{ID: "srv-kill"}, pid: cmd.Process.Pid}
	if !mgr.KillServer("srv-kill") {
		t.Fatal("expected KillServer to succeed")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("killed process did not exit")
	}

	// KillStaleRuntimeServers kills a live stale helper PID recorded on disk.
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-stale-live")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	cmd2 := spawnServerHelper(t, "sleep")
	done2 := make(chan struct{})
	go func() {
		_ = cmd2.Wait()
		close(done2)
	}()
	rec := runtimeRecord{
		ServerID:  "srv-stale-live",
		PID:       cmd2.Process.Pid,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	raw, _ := json.Marshal(rec)
	if err := fsperm.WriteFile(mgr.runtimeRecordPath("srv-stale-live"), raw); err != nil {
		t.Fatal(err)
	}
	killed, err := mgr.KillStaleRuntimeServers()
	if err != nil || killed != 1 {
		t.Fatalf("KillStaleRuntimeServers: killed=%d err=%v", killed, err)
	}
	select {
	case <-done2:
	case <-time.After(5 * time.Second):
		t.Fatal("stale process did not exit")
	}

	// Corrupt runtime record is cleaned up cleanly.
	corruptDir := filepath.Join(config.C.Paths.Servers, "srv-corrupt-rec")
	if err := fsperm.MkdirAll(corruptDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(mgr.runtimeRecordPath("srv-corrupt-rec"), []byte("{bad")); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.KillStaleRuntimeServers(); err != nil {
		t.Fatalf("KillStaleRuntimeServers corrupt: %v", err)
	}
	if _, err := os.Stat(mgr.runtimeRecordPath("srv-corrupt-rec")); !os.IsNotExist(err) {
		t.Fatal("expected corrupt runtime record removed")
	}
}

func TestStatsCollectionAndPlayerCount(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}
	mgr.BeginShutdown()

	var mu sync.Mutex
	var gotStats []Stats
	ticked := make(chan struct{}, 4)
	mgr.OnStats = func(st Stats) {
		mu.Lock()
		gotStats = append(gotStats, st)
		mu.Unlock()
		select {
		case ticked <- struct{}{}:
		default:
		}
	}

	mgr.servers["srv-stats"] = &runningServer{
		info:      Info{ID: "srv-stats", Memory: 1024, Port: 1},
		pid:       os.Getpid(),
		status:    cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		startedAt: time.Now().Add(-10 * time.Second),
	}
	mgr.servers["srv-starting"] = &runningServer{
		info:   Info{ID: "srv-starting"},
		status: cloudv2.ServerStatus_SERVER_STATUS_STARTING,
	}

	mgr.UpdatePlayerCount("srv-stats", 4, 20)
	mgr.collectStats()

	mu.Lock()
	n := len(gotStats)
	mu.Unlock()
	if n != 1 || gotStats[0].Players == nil || gotStats[0].Players.Online != 4 {
		t.Fatalf("unexpected collected stats: %+v", gotStats)
	}
	// Drain initial collectStats signal.
	select {
	case <-ticked:
	default:
	}

	// StartStatsCollection idempotency + StopStatsCollection (also exercises
	// concurrent stop while ticker loop is active).
	mgr.StartStatsCollection(15 * time.Millisecond)
	mgr.StartStatsCollection(15 * time.Millisecond)
	select {
	case <-ticked:
	case <-time.After(3 * time.Second):
		t.Fatal("stats ticker did not fire")
	}
	mgr.StopStatsCollection()
	mgr.StopStatsCollection()
}

func TestTryAeroPluginShutdownAndSendCommandSuccess(t *testing.T) {
	setupServerTestConfig(t)

	// Missing sidecar -> no-op.
	tryAeroPluginShutdown("missing-srv")

	// Disabled control -> no-op.
	srvDir := filepath.Join(config.C.Paths.Servers, "srv-aero-off")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := aero.WriteConfig(srvDir, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, aero.Config{
		ServerID: "srv-aero-off", Token: "t", Control: aero.Control{Enabled: false},
	}); err != nil {
		t.Fatal(err)
	}
	tryAeroPluginShutdown("srv-aero-off")

	// Enabled control hitting mock 500 server exercises NotifyShutdown error log path without 2s sleep.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()
	_, portStr, _ := net.SplitHostPort(ts.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	srvDir2 := filepath.Join(config.C.Paths.Servers, "srv-aero-on")
	if err := fsperm.MkdirAll(srvDir2); err != nil {
		t.Fatal(err)
	}
	if err := aero.WriteConfig(srvDir2, cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER, aero.Config{
		ServerID: "srv-aero-on", Token: "t",
		Control: aero.Control{Enabled: true, Bind: "127.0.0.1", Port: port, Token: "ctrl"},
	}); err != nil {
		t.Fatal(err)
	}
	tryAeroPluginShutdown("srv-aero-on")

	// SendCommand writes sanitized command to stdin.
	var buf bytes.Buffer
	mgr := &Manager{servers: make(map[string]*runningServer)}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	mgr.servers["srv-cmd"] = &runningServer{info: Info{ID: "srv-cmd"}, stdin: w}
	if !mgr.SendCommand("srv-cmd", "say hello\nworld") {
		t.Fatal("expected SendCommand success")
	}
	_ = w.Close()
	_, _ = buf.ReadFrom(r)
	if buf.String() != "say helloworld\n" {
		t.Fatalf("stdin received = %q, want %q", buf.String(), "say helloworld\n")
	}
}

func TestRemoveEphemeralAndCleanupOrphansAndDelete(t *testing.T) {
	setupServerTestConfig(t)
	mgr := &Manager{servers: make(map[string]*runningServer)}

	// Create one ephemeral (group) server and one standalone server.
	for _, tc := range []struct {
		id   string
		mgmt cloudv2.ServerManagementType
	}{
		{"srv-ephemeral", cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_GROUP},
		{"srv-standalone", cloudv2.ServerManagementType_SERVER_MANAGEMENT_TYPE_STANDALONE},
	} {
		dir := filepath.Join(config.C.Paths.Servers, tc.id)
		if err := fsperm.MkdirAll(dir); err != nil {
			t.Fatal(err)
		}
		if err := servermetadata.Write(tc.id, servermetadata.Record{
			Software:       cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER,
			Port:           25565,
			ManagementType: tc.mgmt,
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := mgr.RemoveEphemeralServerData(); err != nil {
		t.Fatalf("RemoveEphemeralServerData: %v", err)
	}
	if _, err := os.Stat(filepath.Join(config.C.Paths.Servers, "srv-ephemeral")); !os.IsNotExist(err) {
		t.Fatal("ephemeral server dir should be removed")
	}
	if _, err := os.Stat(filepath.Join(config.C.Paths.Servers, "srv-standalone")); err != nil {
		t.Fatal("standalone server dir should be preserved")
	}

	// DeleteServer nonexistent returns (false, nil).
	if ok, err := mgr.DeleteServer("does-not-exist", false); err != nil || ok {
		t.Fatalf("DeleteServer missing: ok=%v err=%v", ok, err)
	}

	// CleanupOrphanServers dryRun + actual removal (with tracked dead server).
	mgr.servers["srv-standalone"] = &runningServer{
		info:   Info{ID: "srv-standalone"},
		pid:    99999997,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	dryRes, err := mgr.CleanupOrphanServers([]string{"srv-active"}, true)
	if err != nil || len(dryRes.Found) != 1 || len(dryRes.Removed) != 0 {
		t.Fatalf("dryRun CleanupOrphanServers: res=%+v err=%v", dryRes, err)
	}
	res, err := mgr.CleanupOrphanServers([]string{"srv-active"}, false)
	if err != nil || len(res.Removed) != 1 {
		t.Fatalf("CleanupOrphanServers: res=%+v err=%v", res, err)
	}

	// RemoveEphemeralServerData when servers dir does not exist returns nil.
	config.C.Paths.Servers = filepath.Join(t.TempDir(), "nonexistent")
	if err := mgr.RemoveEphemeralServerData(); err != nil {
		t.Fatalf("RemoveEphemeralServerData missing root: %v", err)
	}
}
