package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func TestParseReadinessGateFailureLine(t *testing.T) {
	if _, ok := parseReadinessGateFailureLine("[12:00:00 INFO]: Done (3.214s)! For help, type \"help\""); ok {
		t.Fatal("normal line should not match")
	}
	reason, ok := parseReadinessGateFailureLine("[12:00:05 ERROR]: [AelionAero] Readiness gate FAILED: missing required plugin: PluginA")
	if !ok || reason != "Readiness gate failed: missing required plugin: PluginA" {
		t.Fatalf("got (%q, %v)", reason, ok)
	}
	emptyReason, ok := parseReadinessGateFailureLine("[AelionAero] Readiness gate FAILED:   ")
	if !ok || emptyReason != "Readiness gate failed" {
		t.Fatalf("empty detail got (%q, %v)", emptyReason, ok)
	}
	longLine := "[AelionAero] Readiness gate FAILED: " + strings.Repeat("x", 400)
	capped, ok := parseReadinessGateFailureLine(longLine)
	if !ok || len(capped) > len("Readiness gate failed: ")+maxReadinessFailureLen {
		t.Fatalf("expected capped reason, got len=%d", len(capped))
	}
}

func TestReadOutput_CapturesReadinessGateFailureOnRuntimeRecord(t *testing.T) {
	tmp := t.TempDir()
	prevServers := config.C.Paths.Servers
	config.C.Paths.Servers = tmp
	t.Cleanup(func() { config.C.Paths.Servers = prevServers })

	m := &Manager{
		servers:      make(map[string]*runningServer),
		starting:     make(map[string]struct{}),
		crashTracker: make(map[string]*crashState),
	}

	const srvID = "srv-rg-log"
	rs := &runningServer{
		info:      Info{ID: srvID, Name: "lobby-1", Software: cloudv2.ServerSoftware_SERVER_SOFTWARE_PAPER},
		pid:       os.Getpid(),
		status:    cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		startedAt: time.Now(),
	}
	m.servers[srvID] = rs

	output := strings.Join([]string{
		"[12:00:01 INFO]: Starting minecraft server",
		"[12:00:03 ERROR]: [AelionAero] Readiness gate FAILED: timed out waiting for signal ready-signal",
	}, "\n") + "\n"

	m.readOutput(srvID, strings.NewReader(output), cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, rs)

	want := "Readiness gate failed: timed out waiting for signal ready-signal"
	if rs.readinessFailedReason != want {
		t.Fatalf("rs.readinessFailedReason = %q, want %q", rs.readinessFailedReason, want)
	}

	// Verify runtime record persisted the readiness failure reason on disk.
	raw, err := os.ReadFile(m.runtimeRecordPath(srvID))
	if err != nil {
		t.Fatalf("read runtime record: %v", err)
	}
	var rec runtimeRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("unmarshal runtime record: %v", err)
	}
	if rec.ReadinessFailedReason != want {
		t.Fatalf("runtimeRecord.ReadinessFailedReason = %q, want %q", rec.ReadinessFailedReason, want)
	}

	var gotEvent *StatusEvent
	m.OnStatus = func(ev StatusEvent) {
		cp := ev
		gotEvent = &cp
	}
	m.emitReadinessFailedExit(srvID, 0, rs.readinessFailedReason)
	if gotEvent == nil {
		t.Fatal("expected StatusEvent emitted on readiness failure exit")
	}
	if gotEvent.Status != cloudv2.ServerStatus_SERVER_STATUS_CRASHED || gotEvent.Reason != want {
		t.Fatalf("unexpected StatusEvent: %+v", gotEvent)
	}
	if gotEvent.ExitCode == nil || *gotEvent.ExitCode != 0 {
		t.Fatalf("expected ExitCode=0 preserved, got %v", gotEvent.ExitCode)
	}
}
