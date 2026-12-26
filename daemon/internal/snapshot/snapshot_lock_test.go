package snapshot

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func TestRestoreSnapshotInProgressLockAndConcurrentHandlers(t *testing.T) {
	log.Init()
	origServers := config.C.Paths.Servers
	origBackups := config.C.Paths.Backups
	origMaxBackups := config.C.Backups.MaxBackups
	tmp := t.TempDir()
	config.C.Paths.Servers = filepath.Join(tmp, "servers")
	config.C.Paths.Backups = filepath.Join(tmp, "backups")
	config.C.Backups.MaxBackups = 5
	t.Cleanup(func() {
		config.C.Paths.Servers = origServers
		config.C.Paths.Backups = origBackups
		config.C.Backups.MaxBackups = origMaxBackups
	})

	srvDir := filepath.Join(config.C.Paths.Servers, "srv-lock")
	if err := os.MkdirAll(srvDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srvDir, "server.properties"), []byte("motd=before\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{
		schedules:    make(map[string]*time.Ticker),
		scheduleStop: make(map[string]chan struct{}),
		inProgress:   make(map[string]struct{}),
	}

	// Concurrent SetHandlers is race-safe.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mgr.SetHandlers(
				func(string, string) {},
				func(Info) {},
				func(string, error) {},
			)
		}()
	}
	wg.Wait()

	info, err := mgr.CreateSnapshot("srv-lock", "LockSrv", &Options{Compress: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// While inProgress is held for srv-lock, RestoreSnapshot must reject immediately.
	mgr.mu.Lock()
	mgr.inProgress["srv-lock"] = struct{}{}
	mgr.mu.Unlock()

	if err := mgr.RestoreSnapshot("srv-lock", info.ID); err == nil || !strings.Contains(err.Error(), "already in progress") {
		t.Fatalf("expected in-progress conflict error, got %v", err)
	}

	// Releasing inProgress allows RestoreSnapshot to succeed and cleans up the lock afterward.
	mgr.mu.Lock()
	delete(mgr.inProgress, "srv-lock")
	mgr.mu.Unlock()

	if err := mgr.RestoreSnapshot("srv-lock", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot after release: %v", err)
	}
	mgr.mu.Lock()
	_, stillLocked := mgr.inProgress["srv-lock"]
	mgr.mu.Unlock()
	if stillLocked {
		t.Fatal("RestoreSnapshot leaked inProgress lock after completion")
	}
}
