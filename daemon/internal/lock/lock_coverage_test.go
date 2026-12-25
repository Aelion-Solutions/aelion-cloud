package lock

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/fsperm"
)

func TestLockEdgeCases(t *testing.T) {
	dir := t.TempDir()

	// Corrupt PID file is removed and replaced on Acquire.
	pidPath := filepath.Join(dir, "daemon.pid")
	if err := fsperm.WriteFile(pidPath, []byte("{corrupt-json")); err != nil {
		t.Fatal(err)
	}
	h, err := Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire over corrupt lock: %v", err)
	}

	info, err := ReadPIDFile(dir)
	if err != nil || info.PID != os.Getpid() {
		t.Fatalf("ReadPIDFile = %+v err=%v", info, err)
	}

	// Release fails if lock file is owned by another PID.
	foreign := &Handle{path: pidPath, pid: os.Getpid() + 1}
	if err := foreign.Release(); err == nil {
		t.Fatal("expected error releasing lock owned by another process")
	}

	// Release succeeds for owner, then fails on second release.
	if err := h.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := h.Release(); err == nil {
		t.Fatal("expected error on second Release")
	}

	// Nil handle release returns error.
	var nilHandle *Handle
	if err := nilHandle.Release(); err == nil {
		t.Fatal("expected error on nil handle Release")
	}
}
