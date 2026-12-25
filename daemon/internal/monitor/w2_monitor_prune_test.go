package monitor

import (
	"os"
	"testing"
	"time"
)

func TestW2MonitorPrunesStalePrevProcAndRespectsCap(t *testing.T) {
	origStale := prevProcStaleAfter
	origWait := prevProcPruneMinWait
	origCap := maxPrevProcEntries
	prevProcStaleAfter = 50 * time.Millisecond
	prevProcPruneMinWait = 0
	maxPrevProcEntries = 3
	t.Cleanup(func() {
		prevProcStaleAfter = origStale
		prevProcPruneMinWait = origWait
		maxPrevProcEntries = origCap
	})

	mgr := newTestMonitor()
	now := time.Now().UnixMilli()

	// Seed stale entries and verify prune removes them automatically.
	mgr.mu.Lock()
	mgr.prevProc[1001] = &processSample{wallTimeMs: now - 500}
	mgr.prevProc[1002] = &processSample{wallTimeMs: now - 400}
	mgr.mu.Unlock()

	mgr.GetProcessMetrics(os.Getpid())

	mgr.mu.Lock()
	_, has1001 := mgr.prevProc[1001]
	_, has1002 := mgr.prevProc[1002]
	mgr.mu.Unlock()
	if has1001 || has1002 {
		t.Fatalf("expected stale prevProc entries pruned: 1001=%v 1002=%v", has1001, has1002)
	}

	// Verify ForgetProcess deletes an entry immediately.
	mgr.ForgetProcess(os.Getpid())
	mgr.mu.Lock()
	_, stillPresent := mgr.prevProc[os.Getpid()]
	mgr.mu.Unlock()
	if stillPresent {
		t.Fatal("ForgetProcess did not remove pid from prevProc")
	}

	// Verify maxPrevProcEntries hard cap evicts oldest entries.
	mgr.mu.Lock()
	for i := 1; i <= 6; i++ {
		mgr.prevProc[2000+i] = &processSample{wallTimeMs: now + int64(i)}
	}
	mgr.pruneStaleProcessesLocked(now+10, true)
	remaining := len(mgr.prevProc)
	_, hasOldest := mgr.prevProc[2001]
	_, hasNewest := mgr.prevProc[2006]
	mgr.mu.Unlock()

	if remaining != 3 {
		t.Fatalf("prevProc size after cap prune = %d, want 3", remaining)
	}
	if hasOldest || !hasNewest {
		t.Fatalf("expected oldest evicted and newest retained: oldest=%v newest=%v", hasOldest, hasNewest)
	}
}
