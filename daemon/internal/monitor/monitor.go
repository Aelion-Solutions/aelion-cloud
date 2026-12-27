package monitor

import (
	"runtime"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
)

// Tunable process sample pruning thresholds (overridable in tests).
var (
	prevProcStaleAfter   = 5 * time.Minute
	prevProcPruneMinWait = 1 * time.Minute
	maxPrevProcEntries   = 2048
)

type SystemMetrics struct {
	Timestamp  time.Time
	CPUPercent float64
	CPUCores   int
	CPUModel   string
	MemTotalMB uint64
	MemUsedMB  uint64
	MemFreeMB  uint64
	MemPercent float64
	UptimeSec  float64
}

type ProcessMetrics struct {
	PID        int
	CPUPercent float64
	MemoryMB   uint64
	Uptime     float64
}

type processSample struct {
	userMicro  int64
	sysMicro   int64
	wallTimeMs int64
}

type HostUsage struct {
	CPUPercent    float64
	MemoryUsedMB  int32
	MemoryTotalMB int32
	DiskUsedMB    int32
	DiskTotalMB   int32
}

type Manager struct {
	mu              sync.Mutex
	ticker          *time.Ticker
	stopCh          chan struct{}
	loopDone        chan struct{}
	prevProc        map[int]*processSample
	lastPruneMs     int64
	prevHostIdle    uint64
	prevHostTotal   uint64
	hasPrevHostCPU  bool
	onSystemMetrics func(SystemMetrics)
}

var Default = &Manager{prevProc: make(map[int]*processSample)}

func (m *Manager) SetSystemHandler(h func(SystemMetrics)) {
	m.mu.Lock()
	m.onSystemMetrics = h
	m.mu.Unlock()
}

func (m *Manager) Start(interval time.Duration) {
	m.mu.Lock()
	if m.ticker != nil {
		m.mu.Unlock()
		log.Warn("resource monitor already running")
		return
	}
	stopCh := make(chan struct{})
	loopDone := make(chan struct{})
	ticker := time.NewTicker(interval)
	m.stopCh = stopCh
	m.loopDone = loopDone
	m.ticker = ticker
	m.mu.Unlock()

	log.Info("resource monitor started", "interval", interval)
	go func(t *time.Ticker, stop <-chan struct{}, done chan struct{}) {
		defer close(done)
		m.emitSystem()
		for {
			select {
			case <-t.C:
				m.emitSystem()
			case <-stop:
				return
			}
		}
	}(ticker, stopCh, loopDone)
}

func (m *Manager) Stop() {
	m.mu.Lock()
	ticker := m.ticker
	stopCh := m.stopCh
	loopDone := m.loopDone
	m.ticker = nil
	m.stopCh = nil
	m.loopDone = nil
	clear(m.prevProc)
	m.lastPruneMs = 0
	m.mu.Unlock()

	if ticker != nil {
		ticker.Stop()
	}
	if stopCh != nil {
		close(stopCh)
	}
	if loopDone != nil {
		<-loopDone
	}
	log.Info("resource monitor stopped")
}

// ForgetProcess removes cached CPU delta state for an exited PID.
func (m *Manager) ForgetProcess(pid int) {
	m.mu.Lock()
	delete(m.prevProc, pid)
	m.mu.Unlock()
}

func (m *Manager) emitSystem() {
	metrics := m.measureSystem()
	m.mu.Lock()
	m.pruneStaleProcessesLocked(time.Now().UnixMilli(), false)
	fn := m.onSystemMetrics
	m.mu.Unlock()
	if fn != nil {
		fn(metrics)
	}
}

func (m *Manager) sampleHostCPUPercent() float64 {
	idle, total, ok := sampleHostCPUTimes()
	if !ok {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.hasPrevHostCPU {
		m.prevHostIdle = idle
		m.prevHostTotal = total
		m.hasPrevHostCPU = true
		return 0
	}
	pct := computeHostCPUPercent(m.prevHostIdle, m.prevHostTotal, idle, total)
	m.prevHostIdle = idle
	m.prevHostTotal = total
	return pct
}

// CollectHostUsage measures live host CPU %, used/total RAM (MiB), and used/total disk (MiB).
func (m *Manager) CollectHostUsage(diskPath string) HostUsage {
	memTotal, memAvail := hostMemoryMb()
	memUsed := memTotal - memAvail
	if memUsed < 0 {
		memUsed = 0
	}
	diskTotal, diskAvail := hostDiskMb(diskPath)
	diskUsed := diskTotal - diskAvail
	if diskUsed < 0 {
		diskUsed = 0
	}
	return HostUsage{
		CPUPercent:    m.sampleHostCPUPercent(),
		MemoryUsedMB:  memUsed,
		MemoryTotalMB: memTotal,
		DiskUsedMB:    diskUsed,
		DiskTotalMB:   diskTotal,
	}
}

func (m *Manager) measureSystem() SystemMetrics {
	memTotal, memAvail := hostMemoryMb()
	var totalMB, usedMB, freeMB uint64
	var memPct float64
	if memTotal > 0 {
		totalMB = uint64(memTotal)
		if memAvail > 0 {
			freeMB = uint64(memAvail)
		}
		if totalMB > freeMB {
			usedMB = totalMB - freeMB
		}
		memPct = float64(usedMB) / float64(totalMB) * 100.0
	} else {
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		totalMB = mem.Sys / (1024 * 1024)
		usedMB = mem.Alloc / (1024 * 1024)
	}
	return SystemMetrics{
		Timestamp:  time.Now(),
		CPUPercent: m.sampleHostCPUPercent(),
		CPUCores:   runtime.NumCPU(),
		CPUModel:   cpuModel(),
		MemTotalMB: totalMB,
		MemUsedMB:  usedMB,
		MemFreeMB:  freeMB,
		MemPercent: memPct,
		UptimeSec:  float64(hostUptimeSec()),
	}
}

func (m *Manager) GetSystemSnapshot() SystemMetrics {
	return m.measureSystem()
}

func (m *Manager) GetProcessMetrics(pid int) *ProcessMetrics {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.prevProc == nil {
		m.prevProc = make(map[int]*processSample)
	}
	now := time.Now().UnixMilli()
	m.pruneStaleProcessesLocked(now, false)

	userMicro, sysMicro, rssMB, ok := sampleProcess(pid)
	if !ok {
		delete(m.prevProc, pid)
		return &ProcessMetrics{PID: pid}
	}

	cpuPercent := 0.0
	prev := m.prevProc[pid]
	if prev != nil {
		elapsedWallMicro := (now - prev.wallTimeMs) * 1000
		deltaCPU := (userMicro + sysMicro) - (prev.userMicro + prev.sysMicro)
		if elapsedWallMicro > 0 && deltaCPU >= 0 {
			cpuPercent = float64(deltaCPU) / float64(elapsedWallMicro) * 100
		}
	}
	m.prevProc[pid] = &processSample{
		userMicro:  userMicro,
		sysMicro:   sysMicro,
		wallTimeMs: now,
	}
	if len(m.prevProc) > maxPrevProcEntries {
		m.pruneStaleProcessesLocked(now, true)
	}

	return &ProcessMetrics{
		PID: pid, CPUPercent: cpuPercent, MemoryMB: rssMB, Uptime: 0,
	}
}

func (m *Manager) pruneStaleProcessesLocked(nowMs int64, force bool) {
	if len(m.prevProc) == 0 {
		return
	}
	if !force && m.lastPruneMs > 0 && nowMs-m.lastPruneMs < prevProcPruneMinWait.Milliseconds() {
		return
	}
	m.lastPruneMs = nowMs
	cutoff := nowMs - prevProcStaleAfter.Milliseconds()
	for pid, sample := range m.prevProc {
		if sample == nil || sample.wallTimeMs < cutoff {
			delete(m.prevProc, pid)
		}
	}
	for len(m.prevProc) > maxPrevProcEntries {
		oldestPID := 0
		var oldestTime int64
		first := true
		for pid, sample := range m.prevProc {
			t := int64(0)
			if sample != nil {
				t = sample.wallTimeMs
			}
			if first || t < oldestTime {
				first = false
				oldestPID = pid
				oldestTime = t
			}
		}
		if first {
			break
		}
		delete(m.prevProc, oldestPID)
	}
}

func (m *Manager) CheckThresholds(cpuThreshold, memoryThreshold float64) (bool, []string) {
	metrics := m.measureSystem()
	var warnings []string
	if metrics.MemPercent > memoryThreshold {
		warnings = append(warnings, "memory usage exceeds threshold")
	}
	return len(warnings) == 0, warnings
}
