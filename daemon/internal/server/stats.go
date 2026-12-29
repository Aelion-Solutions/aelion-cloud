package server

import (
	"context"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/monitor"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func (m *Manager) StartStatsCollection(interval time.Duration) {
	m.mu.Lock()
	if m.statsTicker != nil {
		m.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	ticker := time.NewTicker(interval)
	m.statsStop = stopCh
	m.statsTicker = ticker
	m.mu.Unlock()
	go func(t *time.Ticker, stop <-chan struct{}) {
		for {
			select {
			case <-t.C:
				m.collectStats()
			case <-stop:
				return
			}
		}
	}(ticker, stopCh)
}

func (m *Manager) StopStatsCollection() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.statsTicker != nil {
		m.statsTicker.Stop()
		m.statsTicker = nil
	}
	if m.statsStop != nil {
		close(m.statsStop)
		m.statsStop = nil
	}
}

// readyPingDelay gives the console the first chance to report a ready server,
// because its line also tells how long the start took.
const readyPingDelay = 20 * time.Second

type statsTarget struct {
	server    *runningServer
	starting  bool
	id        string
	software  cloudv2.ServerSoftware
	port      int
	memory    int
	pid       int
	startedAt time.Time
}

func (m *Manager) collectStats() {
	m.mu.RLock()
	targets := make([]statsTarget, 0, len(m.servers))
	for _, s := range m.servers {
		starting := s.status == cloudv2.ServerStatus_SERVER_STATUS_STARTING
		if s.status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING && (!starting || time.Since(s.startedAt) < readyPingDelay) {
			continue
		}
		targets = append(targets, statsTarget{
			server:    s,
			starting:  starting,
			id:        s.info.ID,
			software:  s.info.Software,
			port:      s.info.Port,
			memory:    s.info.Memory,
			pid:       s.pid,
			startedAt: s.startedAt,
		})
	}
	m.mu.RUnlock()

	var wg sync.WaitGroup
	for _, target := range targets {
		target := target
		wg.Add(1)
		go func() {
			defer wg.Done()
			prof := profile.ForSoftware(target.software)
			port := target.port
			if port == 0 {
				meta := servermetadata.Load(target.id, 0)
				port = meta.Port
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			online, max, err := prof.QueryPlayerCount(ctx, profile.RuntimeContext{
				ServerID: target.id,
				Port:     port,
				Host:     "127.0.0.1",
			})
			// Software without a known ready line is ready once players can reach it.
			if target.starting && (err != nil || !m.markReady(target.id, target.server, time.Since(target.startedAt).Milliseconds())) {
				return
			}
			if err == nil {
				m.UpdatePlayerCount(target.id, online, max)
			}
			m.mu.RLock()
			var players *PlayerCount
			if cur, ok := m.servers[target.id]; ok && cur.players != nil {
				copied := *cur.players
				players = &copied
			}
			m.mu.RUnlock()
			metrics := monitor.Default.GetProcessMetrics(target.pid)
			uptime := int64(time.Since(target.startedAt).Seconds())
			st := Stats{
				ServerID: target.id, Timestamp: time.Now(),
				CPU: metrics.CPUPercent, Memory: metrics.MemoryMB,
				MemoryMax: int32(target.memory), Uptime: uptime, Players: players,
			}
			m.emitStats(st)
		}()
	}
	wg.Wait()
}

func (m *Manager) UpdatePlayerCount(serverID string, online, max int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.servers[serverID]; ok {
		s.players = &PlayerCount{Online: online, Max: max}
	}
}
