package server

import (
	"context"
	"sync"
	"time"

	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/monitor"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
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

func (m *Manager) collectStats() {
	m.mu.RLock()
	servers := make([]*runningServer, 0, len(m.servers))
	for _, s := range m.servers {
		servers = append(servers, s)
	}
	m.mu.RUnlock()

	var wg sync.WaitGroup
	for _, s := range servers {
		if s.status != cloudv2.ServerStatus_SERVER_STATUS_RUNNING {
			continue
		}
		s := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			prof := profile.ForSoftware(s.info.Software)
			port := s.info.Port
			if port == 0 {
				meta := servermetadata.Load(s.info.ID, 0)
				port = meta.Port
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			online, max, err := prof.QueryPlayerCount(ctx, profile.RuntimeContext{
				ServerID: s.info.ID,
				Port:     port,
				Host:     "127.0.0.1",
			})
			if err == nil {
				m.UpdatePlayerCount(s.info.ID, online, max)
			}
			m.mu.RLock()
			players := s.players
			m.mu.RUnlock()
			metrics := monitor.Default.GetProcessMetrics(s.pid)
			uptime := int64(time.Since(s.startedAt).Seconds())
			st := Stats{
				ServerID: s.info.ID, Timestamp: time.Now(),
				CPU: metrics.CPUPercent, Memory: metrics.MemoryMB,
				MemoryMax: int32(s.info.Memory), Uptime: uptime, Players: players,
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
