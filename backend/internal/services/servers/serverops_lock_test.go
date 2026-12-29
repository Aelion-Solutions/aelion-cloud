package servers

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestServerOpLockSerializesSameServer verifies that operations for one server
// never run concurrently, so a version change and a concurrent lifecycle action
// are serialized rather than interleaved.
func TestServerOpLockSerializesSameServer(t *testing.T) {
	reg := &serverOpLockRegistry{locks: make(map[string]*serverLifecycleLock)}

	var inside int32
	var maxSeen int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reg.with("srv-1", func() {
				cur := atomic.AddInt32(&inside, 1)
				for {
					prev := atomic.LoadInt32(&maxSeen)
					if cur <= prev || atomic.CompareAndSwapInt32(&maxSeen, prev, cur) {
						break
					}
				}
				time.Sleep(time.Millisecond)
				atomic.AddInt32(&inside, -1)
			})
		}()
	}
	wg.Wait()

	if maxSeen != 1 {
		t.Fatalf("expected at most 1 concurrent op for one server, saw %d", maxSeen)
	}
	// The lock entry is released once no operation holds it.
	if got := len(reg.locks); got != 0 {
		t.Fatalf("expected lock map to be empty after use, got %d entries", got)
	}
}

// TestServerOpLockDistinctServersRunConcurrently verifies that operations for
// different servers are not blocked by one another.
func TestServerOpLockDistinctServersRunConcurrently(t *testing.T) {
	reg := &serverOpLockRegistry{locks: make(map[string]*serverLifecycleLock)}

	release := make(chan struct{})
	started := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for _, id := range []string{"a", "b"} {
		wg.Add(1)
		go func(serverID string) {
			defer wg.Done()
			reg.with(serverID, func() {
				started <- struct{}{}
				<-release
			})
		}(id)
	}

	// Both distinct-server operations must be able to start before either
	// releases; if they were serialized this would deadlock-timeout.
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			close(release)
			wg.Wait()
			t.Fatal("operations on distinct servers did not run concurrently")
		}
	}
	close(release)
	wg.Wait()
}

// TestServerOpLockEmptyIDNoBlock verifies an empty server id is never locked.
func TestServerOpLockEmptyIDNoBlock(t *testing.T) {
	reg := &serverOpLockRegistry{locks: make(map[string]*serverLifecycleLock)}
	ran := false
	reg.with("", func() { ran = true })
	if !ran {
		t.Fatal("fn did not run for empty server id")
	}
	if len(reg.locks) != 0 {
		t.Fatalf("empty id should not create a lock entry, got %d", len(reg.locks))
	}
}
