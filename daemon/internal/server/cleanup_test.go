package server

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestCleanupOrphanServersRemovesDiskDirs(t *testing.T) {
	root := t.TempDir()
	config.C = config.AppConfig{
		Paths: config.PathsConfig{Servers: root},
	}

	orphanDir := filepath.Join(root, "orphan-1")
	if err := fsperm.MkdirAll(orphanDir); err != nil {
		t.Fatal(err)
	}
	activeDir := filepath.Join(root, "active-1")
	if err := fsperm.MkdirAll(activeDir); err != nil {
		t.Fatal(err)
	}

	mgr := &Manager{servers: make(map[string]*runningServer)}
	result, err := mgr.CleanupOrphanServers([]string{"active-1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Found) != 1 || result.Found[0] != "orphan-1" {
		t.Fatalf("Found = %#v, want [orphan-1]", result.Found)
	}
	if len(result.Removed) != 1 || result.Removed[0] != "orphan-1" {
		t.Fatalf("Removed = %#v, want [orphan-1]", result.Removed)
	}
	if _, err := os.Stat(orphanDir); !os.IsNotExist(err) {
		t.Fatal("orphan directory should be deleted")
	}
	if _, err := os.Stat(activeDir); err != nil {
		t.Fatal("active directory should remain")
	}
}

func TestRemoveEphemeralServerDataClearsGroupServers(t *testing.T) {
	root := t.TempDir()
	config.C = config.AppConfig{
		Paths: config.PathsConfig{Servers: root},
	}

	for _, id := range []string{"srv-a", "srv-b"} {
		if err := fsperm.MkdirAll(filepath.Join(root, id)); err != nil {
			t.Fatal(err)
		}
	}

	mgr := &Manager{servers: make(map[string]*runningServer)}
	if err := mgr.RemoveEphemeralServerData(); err != nil {
		t.Fatal(err)
	}

	// Non-ephemeral servers should remain (no metadata = not ephemeral)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected non-ephemeral servers to remain, got %d entries", len(entries))
	}
}
