package monitor

import (
	"runtime"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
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

type Manager struct {
	mu              sync.Mutex
	ticker          *time.Ticker
	stopCh          chan struct{}
	prevProc        map[int]*processSample
	onSystemMetrics func(SystemMetrics)
}

var Default = &Manager{prevProc: make(map[int]*processSample)}

func (m *Manager) SetSystemHandler(h func(SystemMetrics)) {
	m.onSystemMetrics = h
}

func (m *Manager) Start(interval time.Duration) {
	m.mu.Lock()
	if m.ticker != nil {
		m.mu.Unlock()
		log.Warn("resource monitor already running")
		return
	}
	stopCh := make(chan struct{})
	ticker := time.NewTicker(interval)
	m.stopCh = stopCh
	m.ticker = ticker
	m.mu.Unlock()

	log.Info("resource monitor started", "interval", interval)
	go func(t *time.Ticker, stop <-chan struct{}) {
		m.emitSystem()
		for {
			select {
			case <-t.C:
				m.emitSystem()
			case <-stop:
				return
			}
		}
	}(ticker, stopCh)
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ticker != nil {
		m.ticker.Stop()
		m.ticker = nil
	}
	if m.stopCh != nil {
		close(m.stopCh)
		m.stopCh = nil
	}
	log.Info("resource monitor stopped")
}

func (m *Manager) emitSystem() {
	metrics := m.measureSystem()
	if m.onSystemMetrics != nil {
		m.onSystemMetrics(metrics)
	}
}

func (m *Manager) measureSystem() SystemMetrics {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return SystemMetrics{
		Timestamp:  time.Now(),
		CPUCores:   runtime.NumCPU(),
		CPUModel:   runtime.GOARCH,
		MemTotalMB: mem.Sys / (1024 * 1024),
		MemUsedMB:  mem.Alloc / (1024 * 1024),
		UptimeSec:  0,
	}
}

func (m *Manager) GetSystemSnapshot() SystemMetrics {
	return m.measureSystem()
}

func (m *Manager) GetProcessMetrics(pid int) *ProcessMetrics {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now().UnixMilli()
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

	return &ProcessMetrics{
		PID: pid, CPUPercent: cpuPercent, MemoryMB: rssMB, Uptime: 0,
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
