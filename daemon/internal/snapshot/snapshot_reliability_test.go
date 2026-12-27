package snapshot

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestListSnapshots_SkipsVanishedEntriesAndGuardsRotateMaxZero(t *testing.T) {
	origBackups := config.C.Backups
	origPaths := config.C.Paths
	t.Cleanup(func() {
		config.C.Backups = origBackups
		config.C.Paths = origPaths
	})

	root := t.TempDir()
	config.C.Paths.Servers = filepath.Join(root, "servers")
	config.C.Paths.Backups = filepath.Join(root, "backups")
	config.C.Backups.MaxBackups = 0

	srvDir := filepath.Join(config.C.Paths.Servers, "srv-snap")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "server.properties"), []byte("motd=test\n")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{
		schedules:    make(map[string]*time.Ticker),
		scheduleStop: make(map[string]chan struct{}),
		inProgress:   make(map[string]struct{}),
	}

	info, err := mgr.CreateSnapshot("srv-snap", "Test", nil)
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	// MaxBackups <= 0 must not wipe or panic during rotation.
	list, err := mgr.ListSnapshots("srv-snap")
	if err != nil || len(list) != 1 || list[0].ID != info.ID {
		t.Fatalf("ListSnapshots after MaxBackups=0: list=%+v err=%v", list, err)
	}

	// Simulate concurrent deletion of snapshot archive while listing (exercises no-panic path).
	if err := os.Remove(info.Path); err != nil {
		t.Fatal(err)
	}
	listAfter, err := mgr.ListSnapshots("srv-snap")
	if err != nil || len(listAfter) != 0 {
		t.Fatalf("ListSnapshots after removal: list=%+v err=%v", listAfter, err)
	}
}

func TestRestoreSnapshot_BlocksWhenServerRunning(t *testing.T) {
	origPaths := config.C.Paths
	t.Cleanup(func() { config.C.Paths = origPaths })

	root := t.TempDir()
	config.C.Paths.Servers = filepath.Join(root, "servers")
	config.C.Paths.Backups = filepath.Join(root, "backups")

	srvDir := filepath.Join(config.C.Paths.Servers, "srv-live")
	if err := fsperm.MkdirAll(srvDir); err != nil {
		t.Fatal(err)
	}
	if err := fsperm.WriteFile(filepath.Join(srvDir, "eula.txt"), []byte("eula=true\n")); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{
		schedules:    make(map[string]*time.Ticker),
		scheduleStop: make(map[string]chan struct{}),
		inProgress:   make(map[string]struct{}),
	}
	info, err := mgr.CreateSnapshot("srv-live", "Live", nil)
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// Mutate live server and mark it running.
	if err := fsperm.WriteFile(filepath.Join(srvDir, "eula.txt"), []byte("live-state\n")); err != nil {
		t.Fatal(err)
	}
	mgr.SetServerRunningChecker(func(serverID string) bool { return serverID == "srv-live" })

	err = mgr.RestoreSnapshot("srv-live", info.ID)
	if err == nil || !strings.Contains(err.Error(), "while server is running") {
		t.Fatalf("expected running-server guard error, got %v", err)
	}
	got, _ := os.ReadFile(filepath.Join(srvDir, "eula.txt"))
	if string(got) != "live-state\n" {
		t.Fatalf("live server files must remain untouched, got %q", string(got))
	}

	// Stopping the server allows restore to succeed.
	mgr.SetServerRunningChecker(func(string) bool { return false })
	if err := mgr.RestoreSnapshot("srv-live", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot after stop: %v", err)
	}
	restored, _ := os.ReadFile(filepath.Join(srvDir, "eula.txt"))
	if string(restored) != "eula=true\n" {
		t.Fatalf("expected restored eula=true, got %q", string(restored))
	}
}

func TestWriteTarRegularFile_SkipsVanishedFile(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := writeTarRegularFile(tw, root, "vanished.mca", "vanished.mca"); err != nil {
		t.Fatalf("writeTarRegularFile(vanished) = %v, want nil", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar.Close: %v", err)
	}
}
