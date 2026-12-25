package snapshot

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestRestoreAndDeleteSnapshot_RequireExactIDMatch(t *testing.T) {
	setupSnapshotTestConfig(t)
	createTestServerFiles(t, "srv-1")
	mgr := newTestManager()

	info, err := mgr.CreateSnapshot("srv-1", "Test", &Options{Compress: boolPtr(true)})
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}

	// Prefix "srv-1" or empty string must NOT match info.ID ("srv-1_2026-...").
	for _, badID := range []string{"", "srv-1", info.ID[:len(info.ID)-2], "../srv-1"} {
		if err := mgr.RestoreSnapshot("srv-1", badID); err == nil {
			t.Errorf("RestoreSnapshot(%q) should reject non-exact prefix/invalid ID", badID)
		}
		if err := mgr.DeleteSnapshot("srv-1", badID); err == nil {
			t.Errorf("DeleteSnapshot(%q) should reject non-exact prefix/invalid ID", badID)
		}
	}

	// Exact ID still works.
	if err := mgr.RestoreSnapshot("srv-1", info.ID); err != nil {
		t.Fatalf("RestoreSnapshot exact ID failed: %v", err)
	}
}

func TestRestoreSnapshot_PreservesLiveServerOnCorruptOrMaliciousArchive(t *testing.T) {
	setupSnapshotTestConfig(t)
	serverDir := createTestServerFiles(t, "srv-safe")
	mgr := newTestManager()

	if err := fsperm.WriteFile(filepath.Join(serverDir, "world.dat"), []byte("live-world-data")); err != nil {
		t.Fatal(err)
	}

	snapDir := filepath.Join(config.C.Paths.Backups, "srv-safe")
	if err := fsperm.MkdirAll(snapDir); err != nil {
		t.Fatal(err)
	}

	// 1. Corrupt tar.gz must leave live server untouched.
	if err := fsperm.WriteFile(filepath.Join(snapDir, "bad-corrupt.tar.gz"), []byte("not-gzip-data")); err != nil {
		t.Fatal(err)
	}
	if err := mgr.RestoreSnapshot("srv-safe", "bad-corrupt"); err == nil {
		t.Fatal("expected error restoring corrupt archive")
	}
	data, err := os.ReadFile(filepath.Join(serverDir, "world.dat"))
	if err != nil || string(data) != "live-world-data" {
		t.Fatalf("corrupt restore wiped live server! data=%q err=%v", string(data), err)
	}

	// 2. Malicious tar.gz containing symlink after valid file must leave live server untouched.
	evilArchive := filepath.Join(snapDir, "bad-symlink.tar.gz")
	w3BuildTarGzFile(t, evilArchive, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{Name: "server.properties", Typeflag: tar.TypeReg, Mode: 0o644, Size: 2})
		_, _ = tw.Write([]byte("ok"))
		_ = tw.WriteHeader(&tar.Header{Name: "escape", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd", Mode: 0o777})
	})
	if err := mgr.RestoreSnapshot("srv-safe", "bad-symlink"); err == nil {
		t.Fatal("expected error restoring archive with symlink")
	}
	data, err = os.ReadFile(filepath.Join(serverDir, "world.dat"))
	if err != nil || string(data) != "live-world-data" {
		t.Fatalf("malicious restore wiped live server! data=%q err=%v", string(data), err)
	}
}

func TestCreateSnapshot_RejectsSymlinksAndCleansPartialArchives(t *testing.T) {
	setupSnapshotTestConfig(t)
	serverDir := createTestServerFiles(t, "srv-sym")
	mgr := newTestManager()

	outside := t.TempDir()
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("HOST-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretFile, filepath.Join(serverDir, "leak.txt")); err != nil {
		t.Skipf("symlinks unavailable in test environment: %v", err)
	}

	// Compressed snapshot must fail and leave ZERO partial .tar.gz or .tmp files.
	if _, err := mgr.CreateSnapshot("srv-sym", "Sym", &Options{Compress: boolPtr(true)}); err == nil {
		t.Fatal("expected compressed CreateSnapshot to reject symlink")
	}
	list, err := mgr.ListSnapshots("srv-sym")
	if err != nil {
		t.Fatalf("ListSnapshots: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 snapshots after failed archive, got %+v", list)
	}
	entries, _ := os.ReadDir(filepath.Join(config.C.Paths.Backups, "srv-sym"))
	if len(entries) != 0 {
		t.Fatalf("expected failed partial archive cleaned up, remaining entries=%d", len(entries))
	}

	// Uncompressed snapshot must also reject symlink and leave no partial directory.
	if _, err := mgr.CreateSnapshot("srv-sym", "Sym", &Options{Compress: boolPtr(false)}); err == nil {
		t.Fatal("expected uncompressed CreateSnapshot to reject symlink")
	}
	entries, _ = os.ReadDir(filepath.Join(config.C.Paths.Backups, "srv-sym"))
	if len(entries) != 0 {
		t.Fatalf("expected failed uncompressed snapshot cleaned up, remaining entries=%d", len(entries))
	}
}

func TestCreateSnapshot_HonorsIncludeWorldsOption(t *testing.T) {
	setupSnapshotTestConfig(t)
	serverDir := createTestServerFiles(t, "srv-worlds")
	for _, rel := range []string{
		"world/level.dat",
		"world/region/r.0.0.mca",
		"world_nether/DIM-1/region/r.0.0.mca",
		"world_the_end/DIM1/region/r.0.0.mca",
		"custom_arena/level.dat",
	} {
		p := filepath.Join(serverDir, filepath.FromSlash(rel))
		if err := fsperm.MkdirAll(filepath.Dir(p)); err != nil {
			t.Fatal(err)
		}
		if err := fsperm.WriteFile(p, []byte("world-bytes")); err != nil {
			t.Fatal(err)
		}
	}

	mgr := newTestManager()

	// IncludeWorlds=false excludes default world dirs and custom world dirs with level.dat.
	noWorlds, err := mgr.CreateSnapshot("srv-worlds", "NoWorlds", &Options{
		Compress:      boolPtr(false),
		IncludeWorlds: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("CreateSnapshot IncludeWorlds=false: %v", err)
	}
	for _, excluded := range []string{"world", "world_nether", "world_the_end", "custom_arena"} {
		if _, err := os.Stat(filepath.Join(noWorlds.Path, excluded)); !os.IsNotExist(err) {
			t.Errorf("expected %s excluded when IncludeWorlds=false", excluded)
		}
	}
	if _, err := os.Stat(filepath.Join(noWorlds.Path, "server.properties")); err != nil {
		t.Fatalf("server.properties missing when IncludeWorlds=false: %v", err)
	}

	// IncludeWorlds=true (or nil) includes world directories.
	withWorlds, err := mgr.CreateSnapshot("srv-worlds", "WithWorlds", &Options{
		Compress:      boolPtr(false),
		IncludeWorlds: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("CreateSnapshot IncludeWorlds=true: %v", err)
	}
	for _, included := range []string{"world/level.dat", "world_nether/DIM-1/region/r.0.0.mca", "custom_arena/level.dat"} {
		if _, err := os.Stat(filepath.Join(withWorlds.Path, filepath.FromSlash(included))); err != nil {
			t.Errorf("expected %s included when IncludeWorlds=true: %v", included, err)
		}
	}
}
