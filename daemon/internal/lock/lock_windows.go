//go:build windows

package lock

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

// lockByteOffset locks a single byte far beyond the small JSON PID payload so
// Windows mandatory byte-range locking enforces mutual exclusion without
// blocking concurrent ReadPIDFile readers from reading offsets [0..N).
const lockByteOffset uint32 = 1 << 30

// tryLockFile acquires a non-blocking exclusive byte-range lock via LockFileEx.
// Returns (true, nil) on success, (false, nil) if already locked by another handle/process.
func tryLockFile(f *os.File) (bool, error) {
	ol := &windows.Overlapped{Offset: lockByteOffset}
	err := windows.LockFileEx(
		windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
		0,
		1,
		0,
		ol,
	)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return false, err
}

func unlockFile(f *os.File) error {
	if f == nil {
		return nil
	}
	ol := &windows.Overlapped{Offset: lockByteOffset}
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, ol)
}
