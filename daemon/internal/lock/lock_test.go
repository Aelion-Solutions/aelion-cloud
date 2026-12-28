package lock_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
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

func TestAcquireRecoversFromOSPIDReuseWithoutLock(t *testing.T) {
	dir := t.TempDir()
	// Write a stale PID file containing OUR OWN currently alive PID, simulating
	// OS PID reuse after host reboot when no OS lock is held.
	reused := `{"pid":` + strconv.Itoa(os.Getpid()) + `,"createdAt":"2020-01-01T00:00:00Z","command":"unrelated-service"}`
	if err := fsperm.WriteFile(filepath.Join(dir, "daemon.pid"), []byte(reused)); err != nil {
		t.Fatal(err)
	}
	h, err := lock.Acquire(dir)
	if err != nil {
		t.Fatalf("Acquire wedged on OS PID reuse without active lock: %v", err)
	}
	defer func() { _ = h.Release() }()
}

func TestAcquireDoesNotRecurseInfinitelyWhenLockPathBlocked(t *testing.T) {
	dir := t.TempDir()
	// Place a non-empty directory at daemon.pid so OpenFile fails cleanly without recursion.
	blockingDir := filepath.Join(dir, "daemon.pid")
	if err := os.MkdirAll(filepath.Join(blockingDir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Acquire(dir); err == nil {
		t.Fatal("expected error when daemon.pid is a directory")
	}
}

func TestAcquireConcurrentContentionExactlyOneWins(t *testing.T) {
	dir := t.TempDir()
	const workers = 16
	var wg sync.WaitGroup
	var wins atomic.Int32
	var winner *lock.Handle
	var mu sync.Mutex

	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			h, err := lock.Acquire(dir)
			if err == nil {
				wins.Add(1)
				mu.Lock()
				winner = h
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()

	if winner != nil {
		defer func() { _ = winner.Release() }()
	}
	if got := wins.Load(); got != 1 {
		t.Fatalf("expected exactly 1 lock winner among %d contenders, got %d", workers, got)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "daemon.pid"))
	if err != nil {
		t.Fatalf("winner PID file missing: %v", err)
	}
	var info lock.PIDFile
	if err := json.Unmarshal(raw, &info); err != nil || info.PID != os.Getpid() {
		t.Fatalf("winner PID file corrupted or deleted: info=%+v err=%v", info, err)
	}
}
