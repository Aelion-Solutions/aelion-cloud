package lock_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/lock"
)

func TestAcquireCreatesRestrictivePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix permission bits are not enforced on windows")
	}

	dir := t.TempDir()
	h, err := lock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Release() }()

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != fsperm.Dir {
		t.Fatalf("directory mode = %o, want %o", dirInfo.Mode().Perm(), fsperm.Dir)
	}

	pidInfo, err := os.Stat(filepath.Join(dir, "daemon.pid"))
	if err != nil {
		t.Fatal(err)
	}
	if pidInfo.Mode().Perm() != fsperm.File {
		t.Fatalf("pid file mode = %o, want %o", pidInfo.Mode().Perm(), fsperm.File)
	}
}

func TestAcquireAndRelease(t *testing.T) {
	dir := t.TempDir()
	h, err := lock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestDoubleAcquireFails(t *testing.T) {
	dir := t.TempDir()
	h1, err := lock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h1.Release() }()

	_, err = lock.Acquire(dir)
	if err == nil {
		t.Fatal("expected error on double acquire")
	}
}

func TestStaleLockRemoved(t *testing.T) {
	dir := t.TempDir()
	// PID 99999999 unlikely to exist
	stale := `{"pid":99999999,"createdAt":"2020-01-01T00:00:00Z","command":"test"}`
	if err := fsperm.WriteFile(filepath.Join(dir, "daemon.pid"), []byte(stale)); err != nil {
		t.Fatal(err)
	}
	h, err := lock.Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Release() }()
}
