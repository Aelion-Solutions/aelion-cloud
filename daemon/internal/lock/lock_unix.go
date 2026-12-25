//go:build !windows

package lock

import (
	"errors"
	"os"
	"syscall"
)

// tryLockFile acquires a non-blocking exclusive advisory lock via flock(2).
// Returns (true, nil) on success, (false, nil) if already locked by another handle/process.
func tryLockFile(f *os.File) (bool, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return false, nil
	}
	return false, err
}

func unlockFile(f *os.File) error {
	if f == nil {
		return nil
	}
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
