package rpc

import (
	"sync"
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
)

func TestTelemetryBuffer_BatchesConsoleLines(t *testing.T) {
	prevFlush := config.C.Console.FlushInterval
	prevStats := config.C.Servers.StatsIntervalMs
	config.C.Console.FlushInterval = 30
	config.C.Servers.StatsIntervalMs = 1000
	t.Cleanup(func() {
		config.C.Console.FlushInterval = prevFlush
		config.C.Servers.StatsIntervalMs = prevStats
	})

	var mu sync.Mutex
	var events []*services.DaemonEvent
	tb := newTelemetryBuffer(func(ev *services.DaemonEvent) {
		mu.Lock()
		events = append(events, ev)
		mu.Unlock()
	})
	defer tb.stop()

	tb.onConsole(server.ConsoleMessage{
		ServerID: "srv-1", Timestamp: time.Now(), Type: cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, Content: "a",
	})
	tb.onConsole(server.ConsoleMessage{
		ServerID: "srv-1", Timestamp: time.Now(), Type: cloudv2.ConsoleLineType_CONSOLE_LINE_STDOUT, Content: "b",
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(events)
		mu.Unlock()
		if n >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(events) != 1 {
		t.Fatalf("expected 1 batched event, got %d", len(events))
	}
	batch := events[0].GetConsoleOutputBatch()
	if batch == nil || len(batch.GetLines()) != 2 {
		t.Fatalf("expected console batch with 2 lines, got %#v", events[0].Event)
	}
}

func TestTelemetryBuffer_ThrottlesStats(t *testing.T) {
	prevFlush := config.C.Console.FlushInterval
	prevStats := config.C.Servers.StatsIntervalMs
	config.C.Console.FlushInterval = 20
	config.C.Servers.StatsIntervalMs = 200
	t.Cleanup(func() {
		config.C.Console.FlushInterval = prevFlush
		config.C.Servers.StatsIntervalMs = prevStats
	})

	var mu sync.Mutex
	var statsEvents int
	tb := newTelemetryBuffer(func(ev *services.DaemonEvent) {
		if ev.GetServerStats() != nil {
			mu.Lock()
			statsEvents++
			mu.Unlock()
		}
	})
	defer tb.stop()

	tb.onStats(server.Stats{ServerID: "srv-1", Timestamp: time.Now(), CPU: 1})
	tb.onStats(server.Stats{ServerID: "srv-1", Timestamp: time.Now(), CPU: 2})
	tb.onStats(server.Stats{ServerID: "srv-1", Timestamp: time.Now(), CPU: 3})

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	first := statsEvents
	mu.Unlock()
	if first != 1 {
		t.Fatalf("expected first stats sample only, got %d", first)
	}

	time.Sleep(250 * time.Millisecond)
	tb.flushAll()

	mu.Lock()
	defer mu.Unlock()
	if statsEvents < 2 {
		t.Fatalf("expected pending stats to flush after interval, got %d", statsEvents)
	}
}
