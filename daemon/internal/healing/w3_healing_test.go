package healing

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestW3HealingEdgeAndErrorBranches(t *testing.T) {
	log.InitTest()
	origPaths := config.C.Paths
	t.Cleanup(func() { config.C.Paths = origPaths })

	root := t.TempDir()
	t.Setenv("AELION_DATA_DIR", root)
	config.C.Paths.Servers = filepath.Join(root, "servers")
	config.C.Paths.Logs = filepath.Join(root, "logs")
	_ = fsperm.MkdirAll(config.C.Paths.Servers)
	_ = fsperm.MkdirAll(config.C.Paths.Logs)
	_ = fsperm.MkdirAll(filepath.Join(root, "daemon"))

	// Plain file in servers dir and logs dir are skipped cleanly.
	_ = os.WriteFile(filepath.Join(config.C.Paths.Servers, "plain.txt"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(config.C.Paths.Logs, "notes.txt"), []byte("x"), 0o600)

	// Server with live PID (current process) is NOT treated as orphan.
	liveSrv := filepath.Join(config.C.Paths.Servers, "live-srv")
	_ = fsperm.MkdirAll(liveSrv)
	_ = fsperm.WriteFile(filepath.Join(liveSrv, "server.pid"), []byte(strconv.Itoa(os.Getpid())))

	// Server without server.pid is skipped cleanly.
	_ = fsperm.MkdirAll(filepath.Join(config.C.Paths.Servers, "no-pid-srv"))

	// Manager with empty dataDir uses paths.DataRootDir() / paths.DataDir().
	m := &Manager{status: Status{Healthy: true, LastCheck: time.Now()}}
	if issue := m.checkDisk(); issue != nil {
		t.Fatalf("checkDisk default dataDir failed: %+v", issue)
	}
	if issues := m.checkStateFiles(); len(issues) != 0 {
		t.Fatalf("expected 0 state issues for live pid, got %+v", issues)
	}
	if m.healDisk() {
		t.Fatal("expected healDisk false with no old .log files")
	}
	if m.healOrphanedProcesses() {
		t.Fatal("expected healOrphanedProcesses false for live pid")
	}

	// Unwritable dataDir produces a disk warning issue in PerformHealthCheck.
	m2 := &Manager{status: Status{Healthy: true}}
	blocker := filepath.Join(root, "file-blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	m2.SetDataDir(blocker)
	st, err := m2.PerformHealthCheck()
	if err != nil {
		t.Fatalf("PerformHealthCheck: %v", err)
	}
	if len(st.Issues) == 0 || st.Issues[0].Type != IssueDisk {
		t.Fatalf("expected disk issue, got %+v", st.Issues)
	}

	// Missing serversDir returns cleanly from checkStateFiles and false from healOrphanedProcesses.
	config.C.Paths.Servers = filepath.Join(root, "missing-servers")
	if issues := m.checkStateFiles(); len(issues) != 0 {
		t.Fatalf("expected 0 issues for missing serversDir, got %+v", issues)
	}
	if m.healOrphanedProcesses() {
		t.Fatal("expected false for missing serversDir")
	}

	// Start ticker loop fires PerformHealthCheck repeatedly; use empty servers dir so
	// Windows does not shell out to tasklist on every tick.
	emptyServers := filepath.Join(root, "empty-servers")
	_ = fsperm.MkdirAll(emptyServers)
	config.C.Paths.Servers = emptyServers
	m3 := &Manager{status: Status{Healthy: true}}
	m3.SetDataDir(root)
	tickCount := 0
	secondTick := make(chan struct{}, 1)
	m3.SetHandlers(func(_ Status) {
		tickCount++
		if tickCount >= 2 {
			select {
			case secondTick <- struct{}{}:
			default:
			}
		}
	}, nil)
	m3.Start(15 * time.Millisecond)
	select {
	case <-secondTick:
	case <-time.After(3 * time.Second):
		m3.Stop()
		t.Fatal("timed out waiting for healing ticker")
	}
	m3.Stop()
}
