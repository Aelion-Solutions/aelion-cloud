//go:build !windows

package ctl

import (
	"syscall"
	"testing"
	"time"
)

// w3StartZombieReaper reaps exited child processes (such as children launched
// by StartDaemon and detached via Process.Release) so kill(pid, 0) observes
// their exit on Unix instead of seeing a zombie process.
func w3StartZombieReaper(t *testing.T) {
	t.Helper()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		reap := func() {
			for {
				var ws syscall.WaitStatus
				pid, err := syscall.Wait4(-1, &ws, syscall.WNOHANG, nil)
				if pid <= 0 || err != nil {
					return
				}
			}
		}
		for {
			select {
			case <-stop:
				reap()
				return
			case <-ticker.C:
				reap()
			}
		}
	}()
	t.Cleanup(func() {
		close(stop)
		<-done
	})
}
