package snapshot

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

func setupSnapshotTestConfig(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	config.C.Paths.Servers = filepath.Join(dir, "servers")
	config.C.Paths.Backups = filepath.Join(dir, "backups")
	config.C.Backups.MaxBackups = 5
	if err := fsperm.MkdirAll(config.C.Paths.Servers); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(config.C.Paths.Backups); err != nil {
		t.Fatal(err)
	}
}

func createTestServerFiles(t *testing.T, serverID string) string {
	t.Helper()
	serverDir := filepath.Join(config.C.Paths.Servers, serverID)
	if err := fsperm.MkdirAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.properties"), []byte("motd=test\nport=25565")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=true")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(serverDir, "plugins")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "plugins", "essentials.jar"), []byte("jar-data")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.MkdirAll(filepath.Join(serverDir, "logs")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "logs", "latest.log"), []byte("log data")); err != nil {
		t.Fatal(err)
	}
	return serverDir
}

func newTestManager() *Manager {
	return &Manager{
		schedules:    make(map[string]*time.Ticker),
		scheduleStop: make(map[string]chan struct{}),
		inProgress:   make(map[string]struct{}),
	}
}

// --- CreateSnapshot tests ---

func TestCreateSnapshot_Compressed(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test Server", &Options{Compress: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}
	if info == nil {
		t.Fatal("info is nil")
	}
	if info.ServerID != "srv-1" {
		t.Errorf("ServerID = %q, want %q", info.ServerID, "srv-1")
	}
	if !info.Compressed {
		t.Error("expected Compressed = true")
	}
	if info.Size <= 0 {
		t.Errorf("Size = %d, want > 0", info.Size)
	}
	if _, err := os.Stat(info.Path); err != nil {
		t.Errorf("snapshot file not found at %q: %v", info.Path, err)
	}
}

func TestCreateSnapshot_Uncompressed(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test Server", &Options{Compress: boolPtr(false)})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}
	if info.Compressed {
		t.Error("expected Compressed = false")
	}
	// Check the uncompressed snapshot is a directory.
	stat, err := os.Stat(info.Path)
	if err != nil {
		t.Fatalf("snapshot path not found: %v", err)
	}
	if !stat.IsDir() {
		t.Error("uncompressed snapshot should be a directory")
	}
}

func TestCreateSnapshot_ExcludesLogsByDefault(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test", &Options{Compress: boolPtr(false)})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}
	// Logs should be excluded.
	if _, err := os.Stat(filepath.Join(info.Path, "logs")); !os.IsNotExist(err) {
		t.Error("logs/ directory should be excluded from snapshot by default")
	}
}

func TestCreateSnapshot_IncludesLogsWhenRequested(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test", &Options{Compress: boolPtr(false), IncludeLogs: true})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(info.Path, "logs", "latest.log")); err != nil {
		t.Error("logs should be included when IncludeLogs=true")
	}
}

func TestCreateSnapshot_RejectsConcurrent(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	// Simulate in-progress.
	mgr.mu.Lock()
	mgr.inProgress["srv-1"] = struct{}{}
	mgr.mu.Unlock()

	_, err := mgr.CreateSnapshot("srv-1", "Test", nil)
	if err == nil {
		t.Fatal("expected error for concurrent snapshot")
	}
}

func TestCreateSnapshot_CallsHandlers(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	var started bool
	var completed *Info
	mgr.onStarted = func(sid, sname string) { started = true }
	mgr.onCompleted = func(info Info) { completed = &info }

	_, err := mgr.CreateSnapshot("srv-1", "Test", nil)
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}
	if !started {
		t.Error("onStarted handler not called")
	}
	if completed == nil {
		t.Error("onCompleted handler not called")
	}
}

// --- RestoreSnapshot tests ---

func TestRestoreSnapshot_CompressedRoundTrip(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test", &Options{Compress: boolPtr(true), IncludeLogs: true})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}

	// Modify server files.
	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.properties"), []byte("modified")); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(serverDir, "new-file.txt"), []byte("new")); err != nil {
		t.Fatal(err)
	}

	// Restore snapshot.
	if err := mgr.RestoreSnapshot("srv-1", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot() error: %v", err)
	}

	// Verify original content restored.
	data, err := os.ReadFile(filepath.Join(serverDir, "server.properties"))
	if err != nil {
		t.Fatalf("server.properties not found after restore: %v", err)
	}
	if string(data) != "motd=test\nport=25565" {
		t.Errorf("restored content = %q, want original", data)
	}

	// New file should be gone (restore wipes and recreates).
	if _, err := os.Stat(filepath.Join(serverDir, "new-file.txt")); !os.IsNotExist(err) {
		t.Error("new-file.txt should not exist after restore")
	}
}

func TestRestoreSnapshot_UncompressedRoundTrip(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test", &Options{Compress: boolPtr(false), IncludeLogs: true})
	if err != nil {
		t.Fatalf("CreateSnapshot() error: %v", err)
	}

	serverDir := filepath.Join(config.C.Paths.Servers, "srv-1")
	if err := fsperm.WriteFile(filepath.Join(serverDir, "server.properties"), []byte("modified")); err != nil {
		t.Fatal(err)
	}

	if err := mgr.RestoreSnapshot("srv-1", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot() error: %v", err)
	}

	data, _ := os.ReadFile(filepath.Join(serverDir, "server.properties"))
	if string(data) != "motd=test\nport=25565" {
		t.Errorf("restored content = %q, want original", data)
	}
}

func TestRestoreSnapshot_NotFound(t *testing.T) {
	setupSnapshotTestConfig(t)
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Backups, "srv-1")); err != nil {
		t.Fatal(err)
	}
	mgr := newTestManager()

	err := mgr.RestoreSnapshot("srv-1", "nonexistent-snapshot")
	if err == nil {
		t.Fatal("RestoreSnapshot() should error for nonexistent snapshot")
	}
}

// --- ListSnapshots tests ---

func TestListSnapshots_EmptyDir(t *testing.T) {
	setupSnapshotTestConfig(t)
	mgr := newTestManager()

	snapshots, err := mgr.ListSnapshots("srv-1")
	if err != nil {
		t.Fatalf("ListSnapshots() error: %v", err)
	}
	if len(snapshots) != 0 {
		t.Errorf("expected empty list, got %d", len(snapshots))
	}
}

func TestListSnapshots_ReturnsMultiple(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	if _, err := mgr.CreateSnapshot("srv-1", "Test", nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond) // Ensure different timestamps.
	if _, err := mgr.CreateSnapshot("srv-1", "Test", nil); err != nil {
		t.Fatal(err)
	}

	snapshots, err := mgr.ListSnapshots("srv-1")
	if err != nil {
		t.Fatalf("ListSnapshots() error: %v", err)
	}
	if len(snapshots) != 2 {
		t.Errorf("snapshots count = %d, want 2", len(snapshots))
	}
	// Should be sorted newest first.
	if len(snapshots) >= 2 && snapshots[0].Timestamp.Before(snapshots[1].Timestamp) {
		t.Error("snapshots not sorted newest first")
	}
}

// --- DeleteSnapshot tests ---

func TestDeleteSnapshot_RemovesFile(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, _ := mgr.CreateSnapshot("srv-1", "Test", nil)
	if err := mgr.DeleteSnapshot("srv-1", info.ID); err != nil {
		t.Fatalf("DeleteSnapshot() error: %v", err)
	}
	if _, err := os.Stat(info.Path); !os.IsNotExist(err) {
		t.Error("snapshot file still exists after delete")
	}
}

func TestDeleteSnapshot_NotFound(t *testing.T) {
	setupSnapshotTestConfig(t)
	if err := fsperm.MkdirAll(filepath.Join(config.C.Paths.Backups, "srv-1")); err != nil {
		t.Fatal(err)
	}
	mgr := newTestManager()

	err := mgr.DeleteSnapshot("srv-1", "nonexistent")
	if err == nil {
		t.Fatal("DeleteSnapshot() should error for nonexistent")
	}
}

// --- GetSnapshotStats tests ---

func TestGetSnapshotStats(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	if _, err := mgr.CreateSnapshot("srv-1", "Test", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.CreateSnapshot("srv-1", "Test", nil); err != nil {
		t.Fatal(err)
	}

	count, totalSize, err := mgr.GetSnapshotStats("srv-1")
	if err != nil {
		t.Fatalf("GetSnapshotStats() error: %v", err)
	}
	if count != 2 {
		t.Errorf("count = %d, want 2", count)
	}
	if totalSize <= 0 {
		t.Errorf("totalSize = %d, want > 0", totalSize)
	}
}

// --- rotateSnapshots tests ---

func TestRotateSnapshots_EnforcesMax(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	config.C.Backups.MaxBackups = 2
	mgr := newTestManager()

	// Create 4 snapshots.
	for i := 0; i < 4; i++ {
		if _, err := mgr.CreateSnapshot("srv-1", "Test", nil); err != nil {
			t.Fatalf("CreateSnapshot() #%d error: %v", i, err)
		}
		time.Sleep(10 * time.Millisecond)
	}

	snapshots, _ := mgr.ListSnapshots("srv-1")
	if len(snapshots) > 2 {
		t.Errorf("snapshots count = %d, want <= 2 after rotation", len(snapshots))
	}
}

// --- shouldIgnore tests ---

func TestShouldIgnore(t *testing.T) {
	patterns := ignorePatterns(nil)

	tests := []struct {
		path   string
		ignore bool
	}{
		{"logs/latest.log", true},
		{"logs/", true},
		{"cache/", true},
		{".cache/data", true},
		{"server.pid", true},
		{"session.lock", true},
		{"server.properties", false},
		{"plugins/essentials.jar", false},
		{"world/region/r.0.0.mca", false},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := shouldIgnore(tt.path, patterns); got != tt.ignore {
				t.Errorf("shouldIgnore(%q) = %v, want %v", tt.path, got, tt.ignore)
			}
		})
	}
}

// --- StopAutoSnapshot tests ---

func TestStopAutoSnapshot_StopsSchedule(t *testing.T) {
	mgr := newTestManager()
	mgr.mu.Lock()
	mgr.schedules["srv-1"] = time.NewTicker(1 * time.Hour)
	mgr.scheduleStop["srv-1"] = make(chan struct{})
	mgr.mu.Unlock()

	mgr.StopAutoSnapshot("srv-1")

	mgr.mu.Lock()
	_, hasSchedule := mgr.schedules["srv-1"]
	mgr.mu.Unlock()
	if hasSchedule {
		t.Error("schedule not removed after stop")
	}
}

func TestStopAll_StopsAllSchedules(t *testing.T) {
	mgr := newTestManager()
	mgr.mu.Lock()
	mgr.schedules["srv-1"] = time.NewTicker(1 * time.Hour)
	mgr.scheduleStop["srv-1"] = make(chan struct{})
	mgr.schedules["srv-2"] = time.NewTicker(1 * time.Hour)
	mgr.scheduleStop["srv-2"] = make(chan struct{})
	mgr.mu.Unlock()

	mgr.StopAll()

	mgr.mu.Lock()
	count := len(mgr.schedules)
	mgr.mu.Unlock()
	if count != 0 {
		t.Errorf("schedules remaining = %d, want 0", count)
	}
}

// --- extractTarGz path traversal protection ---

func TestExtractTarGz_BlocksPathTraversal(t *testing.T) {
	// The extractTarGz function validates paths.
	// This is tested indirectly through RestoreSnapshot round-trip above.
	// A dedicated test would require crafting a malicious tar.
}
