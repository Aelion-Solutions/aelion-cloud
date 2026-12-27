package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestKillServer_SetsStoppingAndClearsCrashState(t *testing.T) {
	log.InitTest()
	origPaths := config.C.Paths
	t.Cleanup(func() { config.C.Paths = origPaths })
	root := t.TempDir()
	config.C.Paths.Servers = filepath.Join(root, "servers")
	if err := fsperm.MkdirAll(config.C.Paths.Servers); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{
		servers:      make(map[string]*runningServer),
		starting:     make(map[string]struct{}),
		crashTracker: make(map[string]*crashState),
	}

	var mu sync.Mutex
	var events []StatusEvent
	mgr.SetEventHandlers(nil, func(ev StatusEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}, nil)

	// 1. KillServer cancels pending crash-restart backoff even when process already exited.
	cancelCh := make(chan struct{})
	mgr.crashTracker["srv-backoff"] = &crashState{
		consecutiveRestarts: 2,
		backoffCancel:       cancelCh,
	}
	if !mgr.KillServer("srv-backoff") {
		t.Fatal("expected KillServer to return true when cancelling pending crash backoff")
	}
	select {
	case <-cancelCh:
	default:
		t.Fatal("expected KillServer to close pending backoff cancel channel")
	}
	if _, exists := mgr.crashTracker["srv-backoff"]; exists {
		t.Fatal("expected crash state to be cleared on KillServer")
	}

	// 2. KillServer marks running server stopping=true, clears crash state, and emits STOPPING -> STOPPED.
	events = nil
	cancelCh2 := make(chan struct{})
	rs := &runningServer{
		info:   Info{ID: "srv-live", Name: "Live", RestartOnCrash: true, MaxRestarts: 5},
		pid:    9999999, // dead/nonexistent PID: exercises non-alive kill cleanup path safely
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}
	mgr.servers["srv-live"] = rs
	mgr.crashTracker["srv-live"] = &crashState{
		consecutiveRestarts: 1,
		backoffCancel:       cancelCh2,
	}
	if !mgr.KillServer("srv-live") {
		t.Fatal("expected KillServer to succeed for tracked server")
	}
	if !rs.stopping {
		t.Fatal("expected KillServer to mark rs.stopping = true")
	}
	if _, exists := mgr.servers["srv-live"]; exists {
		t.Fatal("expected killed server removed from m.servers")
	}
	if _, exists := mgr.crashTracker["srv-live"]; exists {
		t.Fatal("expected crash state cleared for killed server")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) < 2 ||
		events[0].Status != cloudv2.ServerStatus_SERVER_STATUS_STOPPING ||
		events[len(events)-1].Status != cloudv2.ServerStatus_SERVER_STATUS_STOPPED {
		t.Fatalf("expected STOPPING -> STOPPED events, got %+v", events)
	}
	for _, ev := range events {
		if ev.Status == cloudv2.ServerStatus_SERVER_STATUS_CRASHED || ev.Status == cloudv2.ServerStatus_SERVER_STATUS_RESTARTING {
			t.Fatalf("KillServer must never emit CRASHED/RESTARTING, got %+v", ev)
		}
	}
}

func TestReadOutput_IgnoresReadyLineWhenStoppingOrRemoved(t *testing.T) {
	log.InitTest()
	origPaths := config.C.Paths
	t.Cleanup(func() { config.C.Paths = origPaths })
	root := t.TempDir()
	config.C.Paths.Servers = filepath.Join(root, "servers")
	t.Setenv("AELION_DATA_DIR", root)

	mgr := &Manager{
		servers:      make(map[string]*runningServer),
		starting:     make(map[string]struct{}),
		crashTracker: make(map[string]*crashState),
	}

	var mu sync.Mutex
	var statuses []cloudv2.ServerStatus
	mgr.SetEventHandlers(nil, func(ev StatusEvent) {
		mu.Lock()
		statuses = append(statuses, ev.Status)
		mu.Unlock()
	}, nil)

	// Case 1: Server is STOPPING when ready line flushes -> must NOT flip to RUNNING or create runtime record.
	rsStopping := &runningServer{
		info:      Info{ID: "srv-stopping", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
		pid:       12345,
		status:    cloudv2.ServerStatus_SERVER_STATUS_STOPPING,
		stopping:  true,
		startedAt: time.Now(),
	}
	mgr.servers["srv-stopping"] = rsStopping
	mgr.readOutput("srv-stopping", strings.NewReader("[12:00:00 INFO]: Done (1.234s)! For help, type \"help\"\n"), cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rsStopping)

	if rsStopping.status != cloudv2.ServerStatus_SERVER_STATUS_STOPPING {
		t.Fatalf("expected status to remain STOPPING, got %v", rsStopping.status)
	}
	if _, err := os.Stat(mgr.runtimeRecordPath("srv-stopping")); !os.IsNotExist(err) {
		t.Fatalf("readOutput must not re-create runtime record for stopping server")
	}

	// Case 2: Server already removed from m.servers (STOPPED) when ready line flushes.
	rsRemoved := &runningServer{
		info:      Info{ID: "srv-removed", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
		pid:       12346,
		status:    cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		startedAt: time.Now(),
	}
	mgr.readOutput("srv-removed", strings.NewReader("[12:00:00 INFO]: Done (0.500s)! For help, type \"help\"\n"), cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rsRemoved)

	if rsRemoved.status != cloudv2.ServerStatus_SERVER_STATUS_STARTING {
		t.Fatalf("expected removed server status unchanged, got %v", rsRemoved.status)
	}
	if _, err := os.Stat(mgr.runtimeRecordPath("srv-removed")); !os.IsNotExist(err) {
		t.Fatalf("readOutput must not re-create runtime record for removed server")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(statuses) != 0 {
		t.Fatalf("expected zero RUNNING status emissions for stopping/removed servers, got %v", statuses)
	}
}

func TestStopAll_RespectsContextCancellation(t *testing.T) {
	log.InitTest()
	mgr := &Manager{
		servers:      make(map[string]*runningServer),
		starting:     make(map[string]struct{}),
		crashTracker: make(map[string]*crashState),
	}
	mgr.servers["srv-a"] = &runningServer{
		info:   Info{ID: "srv-a", Name: "A"},
		pid:    9999998,
		status: cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	done := make(chan struct{})
	go func() {
		mgr.StopAll(ctx)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StopAll blocked past cancelled context")
	}
}

func TestIsValidJavaPath_WindowsBackslashPaths(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		valid bool
	}{
		{"windows adoptium backslash", `C:\Program Files\Eclipse Adoptium\jdk-21\bin\java.exe`, true},
		{"windows java backslash", `C:\Program Files\Java\jdk-21\bin\java.exe`, true},
		{"windows UNC path rejected", `\\evil-server\share\java.exe`, false},
		{"windows backslash traversal rejected", `C:\Program Files\..\Windows\java.exe`, false},
		{"windows backslash shell injection rejected", `C:\Program Files\Java\bin\java.exe;calc`, false},
		{"unix backslash still rejected", `/usr/bin\java`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isValidJavaPath(tc.path); got != tc.valid {
				t.Fatalf("isValidJavaPath(%q) = %v, want %v", tc.path, got, tc.valid)
			}
		})
	}
	if !isAllowedJavaLocation(`C:\Program Files\Eclipse Adoptium\jdk-21\bin\java.exe`) {
		t.Fatal("expected standard Windows Adoptium backslash path to pass isAllowedJavaLocation")
	}
}
