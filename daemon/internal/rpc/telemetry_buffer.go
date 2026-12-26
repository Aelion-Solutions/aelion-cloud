package rpc

import (
	"sync"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/strutil"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// telemetryBuffer coalesces console lines and throttles stats pushes.
type telemetryBuffer struct {
	mu            sync.Mutex
	push          func(*services.DaemonEvent)
	consoleBySrv  map[string][]*cloudv2.ConsoleLine
	flushInterval time.Duration
	maxBatch      int
	statsInterval time.Duration
	lastStats     map[string]time.Time
	pendingStats  map[string]server.Stats
	suppressed    map[string]struct{}
	stopOnce      sync.Once
	stopCh        chan struct{}
	wg            sync.WaitGroup
}

func newTelemetryBuffer(push func(*services.DaemonEvent)) *telemetryBuffer {
	flushMs := config.C.Console.FlushInterval
	if flushMs < 10 {
		flushMs = 100
	}
	statsMs := config.C.Servers.StatsIntervalMs
	if statsMs < 100 {
		statsMs = 1000
	}
	maxBatch := config.C.Console.BufferSize
	if maxBatch < 1 {
		maxBatch = 100
	}
	if maxBatch > 200 {
		maxBatch = 200
	}

	tb := &telemetryBuffer{
		push:          push,
		consoleBySrv:  make(map[string][]*cloudv2.ConsoleLine),
		flushInterval: time.Duration(flushMs) * time.Millisecond,
		maxBatch:      maxBatch,
		statsInterval: time.Duration(statsMs) * time.Millisecond,
		lastStats:     make(map[string]time.Time),
		pendingStats:  make(map[string]server.Stats),
		suppressed:    make(map[string]struct{}),
		stopCh:        make(chan struct{}),
	}
	tb.wg.Add(1)
	go tb.loop()
	return tb
}

func (tb *telemetryBuffer) stop() {
	tb.stopOnce.Do(func() {
		close(tb.stopCh)
		tb.wg.Wait()
		tb.flushAll()
	})
}

func (tb *telemetryBuffer) loop() {
	defer tb.wg.Done()
	ticker := time.NewTicker(tb.flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-tb.stopCh:
			return
		case <-ticker.C:
			tb.flushAll()
		}
	}
}

const maxSuppressedServers = 1024

func (tb *telemetryBuffer) clearServer(serverID string) {
	tb.mu.Lock()
	delete(tb.consoleBySrv, serverID)
	delete(tb.lastStats, serverID)
	delete(tb.pendingStats, serverID)
	if len(tb.suppressed) >= maxSuppressedServers {
		clear(tb.suppressed)
	}
	tb.suppressed[serverID] = struct{}{}
	tb.mu.Unlock()
}

func (tb *telemetryBuffer) unsuppressServer(serverID string) {
	tb.mu.Lock()
	delete(tb.suppressed, serverID)
	tb.mu.Unlock()
}

func (tb *telemetryBuffer) isSuppressed(serverID string) bool {
	_, ok := tb.suppressed[serverID]
	return ok
}

func (tb *telemetryBuffer) onConsole(msg server.ConsoleMessage) {
	tb.mu.Lock()
	if tb.isSuppressed(msg.ServerID) {
		tb.mu.Unlock()
		return
	}
	line := &cloudv2.ConsoleLine{
		ServerId:  msg.ServerID,
		Timestamp: timestamppb.New(msg.Timestamp),
		Type:      msg.Type,
		Content:   strutil.ToValidUTF8(msg.Content),
	}
	tb.consoleBySrv[msg.ServerID] = append(tb.consoleBySrv[msg.ServerID], line)
	overflow := len(tb.consoleBySrv[msg.ServerID]) >= tb.maxBatch
	tb.mu.Unlock()
	if overflow {
		tb.flushServer(msg.ServerID)
	}
}

func (tb *telemetryBuffer) onStats(st server.Stats) {
	now := time.Now()
	tb.mu.Lock()
	if tb.isSuppressed(st.ServerID) {
		tb.mu.Unlock()
		return
	}
	last := tb.lastStats[st.ServerID]
	if now.Sub(last) >= tb.statsInterval {
		tb.lastStats[st.ServerID] = now
		delete(tb.pendingStats, st.ServerID)
		tb.mu.Unlock()
		tb.emitStats(st)
		return
	}
	tb.pendingStats[st.ServerID] = st
	tb.mu.Unlock()
}

func (tb *telemetryBuffer) flushAll() {
	tb.mu.Lock()
	servers := make([]string, 0, len(tb.consoleBySrv))
	for id := range tb.consoleBySrv {
		servers = append(servers, id)
	}
	pending := make([]server.Stats, 0, len(tb.pendingStats))
	now := time.Now()
	for id, st := range tb.pendingStats {
		if now.Sub(tb.lastStats[id]) >= tb.statsInterval {
			pending = append(pending, st)
			tb.lastStats[id] = now
			delete(tb.pendingStats, id)
		}
	}
	tb.mu.Unlock()

	for _, id := range servers {
		tb.flushServer(id)
	}
	for _, st := range pending {
		tb.emitStats(st)
	}
}

func (tb *telemetryBuffer) flushServer(serverID string) {
	tb.mu.Lock()
	lines := tb.consoleBySrv[serverID]
	if len(lines) == 0 {
		tb.mu.Unlock()
		return
	}
	delete(tb.consoleBySrv, serverID)
	tb.mu.Unlock()

	if len(lines) == 1 {
		tb.push(&services.DaemonEvent{
			Event: &services.DaemonEvent_ConsoleOutput{ConsoleOutput: lines[0]},
		})
		return
	}
	tb.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ConsoleOutputBatch{
			ConsoleOutputBatch: &cloudv2.ConsoleHistory{Lines: lines},
		},
	})
}

func (tb *telemetryBuffer) emitStats(st server.Stats) {
	players := int32(0)
	if st.Players != nil {
		players = int32(st.Players.Online)
	}
	tb.push(&services.DaemonEvent{
		Event: &services.DaemonEvent_ServerStats{
			ServerStats: &cloudv2.ServerStats{
				ServerId: st.ServerID, Cpu: st.CPU, Memory: int32(st.Memory),
				MemoryMax: st.MemoryMax, Players: players, Uptime: int32(st.Uptime),
				Timestamp: timestamppb.New(st.Timestamp),
			},
		},
	})
}
