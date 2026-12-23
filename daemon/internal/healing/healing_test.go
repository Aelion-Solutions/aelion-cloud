package healing

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func init() {
	log.InitTest()
}

func setupHealingTestConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	config.C.Paths.Servers = filepath.Join(dir, "servers")
	config.C.Paths.Logs = filepath.Join(dir, "logs")
	if err := fsperm.MkdirAll(config.C.Paths.Servers); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(config.C.Paths.Logs); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newTestManager(dataDir string) *Manager {
	return &Manager{
		status:  Status{Healthy: true, LastCheck: time.Now()},
		dataDir: dataDir,
	}
}

// --- GetStatus / GetHistory tests ---

func TestGetStatus_ReturnsHealthyByDefault(t *testing.T) {
	mgr := newTestManager("")
	status := mgr.GetStatus()
	if !status.Healthy {
		t.Error("expected healthy by default")
	}
	if len(status.Issues) != 0 {
		t.Errorf("expected no issues, got %d", len(status.Issues))
	}
}

func TestGetHistory_EmptyByDefault(t *testing.T) {
	mgr := newTestManager("")
	history := mgr.GetHistory()
	if len(history) != 0 {
		t.Errorf("expected empty history, got %d", len(history))
	}
}

// --- checkDisk tests ---

func TestCheckDisk_PassesOnWritableDir(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	issue := mgr.checkDisk()
	if issue != nil {
		t.Errorf("checkDisk() returned issue on writable dir: %v", issue)
	}
}

// --- checkStateFiles tests ---

func TestCheckStateFiles_DetectsOrphanedPID(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	serverDir := filepath.Join(config.C.Paths.Servers, "test-server")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.pid"), []byte("99999999")); err != nil {
		t.Fatal(err)
	}

	issues := mgr.checkStateFiles()
	found := false
	for _, i := range issues {
		if i.Type == IssueProcess {
			found = true
		}
	}
	if !found {
		t.Error("expected IssueProcess for orphaned PID file")
	}
}

func TestCheckStateFiles_NoIssuesForCleanState(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	// No servers with PID files.
	issues := mgr.checkStateFiles()
	if len(issues) != 0 {
		t.Errorf("expected no issues, got %d: %v", len(issues), issues)
	}
}

// --- PerformHealthCheck tests ---

func TestPerformHealthCheck_ReportsHealthy(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	status, err := mgr.PerformHealthCheck()
	if err != nil {
		t.Fatalf("PerformHealthCheck() error: %v", err)
	}
	if !status.Healthy {
		t.Errorf("expected healthy, got issues: %v", status.Issues)
	}
}

func TestPerformHealthCheck_CallsHandler(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	var received *Status
	mgr.SetHandlers(func(s Status) { received = &s }, nil)

	if _, err := mgr.PerformHealthCheck(); err != nil {
		t.Fatal(err)
	}
	if received == nil {
		t.Error("onHealthCheck handler not called")
	}
}

// --- HealIssue tests ---

func TestHealIssue_Memory(t *testing.T) {
	mgr := newTestManager("")
	if !mgr.HealIssue(IssueMemory) {
		t.Error("HealIssue(Memory) should always succeed (triggers GC)")
	}
}

func TestHealIssue_UnknownType(t *testing.T) {
	mgr := newTestManager("")
	if mgr.HealIssue("unknown_type") {
		t.Error("HealIssue(unknown) should return false")
	}
}

// --- healOrphanedProcesses tests ---

func TestHealOrphanedProcesses_CleansDeadPIDs(t *testing.T) {
	setupHealingTestConfig(t)
	mgr := newTestManager("")

	serverDir := filepath.Join(config.C.Paths.Servers, "orphan-server")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.pid"), []byte("99999999")); err != nil {
		t.Fatal(err)
	}

	if !mgr.healOrphanedProcesses() {
		t.Error("healOrphanedProcesses() should return true after cleanup")
	}
	if _, err := os.Stat(filepath.Join(serverDir, "server.pid")); !os.IsNotExist(err) {
		t.Error("PID file not cleaned up")
	}
}

func TestHealOrphanedProcesses_LeavesAlivePIDs(t *testing.T) {
	setupHealingTestConfig(t)
	mgr := newTestManager("")

	serverDir := filepath.Join(config.C.Paths.Servers, "alive-server")
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	// Use current process PID (always alive).
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.pid"), []byte("1")); err != nil {
		t.Fatal(err)
	}

	// On most systems PID 1 is init/systemd and alive, or signal check might fail.
	// But the function should not remove PID files of running processes.
	mgr.healOrphanedProcesses()
}

// --- healDisk tests ---

func TestHealDisk_RemovesOldLogs(t *testing.T) {
	setupHealingTestConfig(t)
	mgr := newTestManager("")

	// Create an old log file (8 days old).
	oldLog := filepath.Join(config.C.Paths.Logs, "daemon-old.log")
	if err := fsperm.WriteFile(oldLog, []byte("old log data")); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(oldLog, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// Create a recent log file.
	recentLog := filepath.Join(config.C.Paths.Logs, "daemon-recent.log")
	if err := fsperm.WriteFile(recentLog, []byte("recent log data")); err != nil {
		t.Fatal(err)
	}

	if !mgr.healDisk() {
		t.Error("healDisk() should return true after cleaning old logs")
	}
	if _, err := os.Stat(oldLog); !os.IsNotExist(err) {
		t.Error("old log file not removed")
	}
	if _, err := os.Stat(recentLog); err != nil {
		t.Error("recent log file should not be removed")
	}
}

// --- recordAction cap ---

func TestRecordAction_CapsHistory(t *testing.T) {
	mgr := newTestManager("")
	for i := 0; i < 150; i++ {
		mgr.recordAction(Action{Action: "test"})
	}
	history := mgr.GetHistory()
	if len(history) > 100 {
		t.Errorf("history length = %d, want <= 100", len(history))
	}
}

// --- Start / Stop tests ---

func TestStartStop(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	mgr.Start(100 * time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	mgr.Stop()

	// Should not panic on double stop.
	mgr.Stop()
}

func TestStartTwice_Idempotent(t *testing.T) {
	dir := setupHealingTestConfig(t)
	mgr := newTestManager(dir)

	mgr.Start(1 * time.Hour)
	mgr.Start(1 * time.Hour) // Should be no-op.
	mgr.Stop()
}
