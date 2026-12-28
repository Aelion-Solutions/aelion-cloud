package monitor

import (
	"os"
	"testing"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

func init() {
	log.InitTest()
}

func newTestMonitor() *Manager {
	return &Manager{prevProc: make(map[int]*processSample)}
}

// --- measureSystem tests ---

func TestMeasureSystem_ReturnsValidMetrics(t *testing.T) {
	mgr := newTestMonitor()
	m := mgr.measureSystem()

	if m.CPUCores <= 0 {
		t.Errorf("CPUCores = %d, want > 0", m.CPUCores)
	}
	if m.CPUModel == "" {
		t.Error("CPUModel is empty")
	}
	if m.Timestamp.IsZero() {
		t.Error("Timestamp is zero")
	}
}

// --- GetProcessMetrics tests ---

func TestGetProcessMetrics_ReturnsZeroCPUOnFirstCall(t *testing.T) {
	mgr := newTestMonitor()
	pid := os.Getpid()
	pm := mgr.GetProcessMetrics(pid)
	if pm == nil {
		t.Fatal("returned nil")
	}
	if pm.PID != pid {
		t.Errorf("PID = %d, want %d", pm.PID, pid)
	}
	if pm.CPUPercent != 0 {
		t.Errorf("CPUPercent = %f, want 0 on first call", pm.CPUPercent)
	}
}

func TestGetProcessMetrics_TracksSamples(t *testing.T) {
	mgr := newTestMonitor()
	pid := os.Getpid()
	first := mgr.GetProcessMetrics(pid)
	time.Sleep(20 * time.Millisecond)
	second := mgr.GetProcessMetrics(pid)

	mgr.mu.Lock()
	_, ok := mgr.prevProc[pid]
	mgr.mu.Unlock()
	if !ok {
		t.Errorf("sample not recorded for pid %d", pid)
	}
	if first.MemoryMB == 0 && second.MemoryMB == 0 {
		t.Error("expected non-zero RSS for current process")
	}
}

func TestGetProcessMetrics_MissingProcess(t *testing.T) {
	mgr := newTestMonitor()
	pm := mgr.GetProcessMetrics(999_999_999)
	if pm == nil {
		t.Fatal("returned nil")
	}
	if pm.CPUPercent != 0 || pm.MemoryMB != 0 {
		t.Errorf("expected zeros for missing pid, got cpu=%f mem=%d", pm.CPUPercent, pm.MemoryMB)
	}
}

// --- Start / Stop tests ---

func TestStartStop_DoesNotPanic(t *testing.T) {
	mgr := newTestMonitor()
	mgr.Start(50 * time.Millisecond)
	time.Sleep(80 * time.Millisecond)
	mgr.Stop()
	mgr.Stop() // Double stop should be safe.
}

func TestStart_Idempotent(t *testing.T) {
	mgr := newTestMonitor()
	mgr.Start(1 * time.Hour)
	mgr.Start(1 * time.Hour) // Should warn and not start second.
	mgr.Stop()
}
