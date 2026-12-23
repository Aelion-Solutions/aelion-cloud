package server

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
)

func TestStartQueue_LimitsConcurrency(t *testing.T) {
	prev := config.C.Servers.MaxConcurrentStarts
	config.C.Servers.MaxConcurrentStarts = 2
	t.Cleanup(func() { config.C.Servers.MaxConcurrentStarts = prev })

	m := &Manager{servers: make(map[string]*runningServer)}
	m.ensureStartQueue()

	var inFlight atomic.Int32
	var maxSeen atomic.Int32

	started := make(chan struct{}, 4)
	release := make(chan struct{})

	run := func() {
		m.startQueue.sem <- struct{}{}
		defer func() { <-m.startQueue.sem }()
		n := inFlight.Add(1)
		for {
			cur := maxSeen.Load()
			if n <= cur || maxSeen.CompareAndSwap(cur, n) {
				break
			}
		}
		started <- struct{}{}
		<-release
		inFlight.Add(-1)
	}

	for i := 0; i < 4; i++ {
		go run()
	}

	deadline := time.After(2 * time.Second)
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-deadline:
			t.Fatal("timed out waiting for first two start slots")
		}
	}

	select {
	case <-started:
		t.Fatal("third start should wait for a free slot")
	case <-time.After(50 * time.Millisecond):
	}

	close(release)
	for i := 0; i < 2; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for remaining starts")
		}
	}

	if maxSeen.Load() > 2 {
		t.Fatalf("max concurrent starts = %d, want <= 2", maxSeen.Load())
	}
}

func TestEnqueueStart_EmitsErrorWhenJarMissing(t *testing.T) {
	prevPaths := config.C.Paths.Servers
	prevStarts := config.C.Servers.MaxConcurrentStarts
	root := t.TempDir()
	config.C.Paths.Servers = root
	config.C.Servers.MaxConcurrentStarts = 2
	t.Cleanup(func() {
		config.C.Paths.Servers = prevPaths
		config.C.Servers.MaxConcurrentStarts = prevStarts
	})

	serverID := "srv-missing-jar"
	if err := os.MkdirAll(filepath.Join(root, serverID), 0o755); err != nil {
		t.Fatal(err)
	}

	m := &Manager{servers: make(map[string]*runningServer)}
	var (
		mu     sync.Mutex
		events []StatusEvent
	)
	m.OnStatus = func(ev StatusEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	m.EnqueueStart(Info{
		ID:       serverID,
		Name:     "lobby",
		JavaPath: "java",
		Memory:   1024,
	})

	deadline := time.After(2 * time.Second)
	for {
		mu.Lock()
		n := len(events)
		mu.Unlock()
		if n > 0 {
			break
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for ERROR status event")
		case <-time.After(10 * time.Millisecond):
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 {
		t.Fatalf("events = %d, want 1", len(events))
	}
	if events[0].Status != cloudv2.ServerStatus_SERVER_STATUS_ERROR {
		t.Fatalf("status = %v, want ERROR", events[0].Status)
	}
	if events[0].ServerID != serverID {
		t.Fatalf("serverId = %q, want %q", events[0].ServerID, serverID)
	}
	if events[0].Reason == "" {
		t.Fatal("expected non-empty reason")
	}
}

func TestEnqueueStart_SoftRejectDoesNotEmitError(t *testing.T) {
	prevStarts := config.C.Servers.MaxConcurrentStarts
	config.C.Servers.MaxConcurrentStarts = 2
	t.Cleanup(func() { config.C.Servers.MaxConcurrentStarts = prevStarts })

	m := &Manager{servers: make(map[string]*runningServer)}
	m.servers["srv-1"] = &runningServer{
		info: Info{ID: "srv-1"},
		pid:  os.Getpid(),
	}

	var (
		mu     sync.Mutex
		events []StatusEvent
	)
	m.OnStatus = func(ev StatusEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		m.EnqueueStart(Info{ID: "srv-1", JavaPath: "java", Memory: 1024})
		// Allow the goroutine inside EnqueueStart to finish.
		time.Sleep(50 * time.Millisecond)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for EnqueueStart soft reject")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 0 {
		t.Fatalf("soft reject must not emit ERROR, got %#v", events)
	}
}
