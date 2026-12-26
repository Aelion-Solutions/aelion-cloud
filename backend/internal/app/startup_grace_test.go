package app

import (
	"context"
	"testing"
	"time"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

func TestStartPanelEventCleanupReactsToServerDeleted(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	bus := eventbus.NewBus()
	stats := servers.NewStatsCache()
	stats.Remember(&types.ServerStats{ServerId: "srv-cleanup", Players: 4})
	ev := servers.NewEvents(nil, nil, stats, nil, nil, nil, nil, nil, nil, events.NopPublisher{})

	invalidated := make(chan struct{}, 4)
	ev.SetFleetCacheInvalidator(func() {
		select {
		case invalidated <- struct{}{}:
		default:
		}
	})

	startPanelEventCleanup(ctx, bus, ev, nil)

	bus.PublishPanel(&servicespb.PanelEvent{
		Event: &servicespb.PanelEvent_ServerDeleted{ServerDeleted: "srv-cleanup"},
	})

	deadline := time.Now().Add(2 * time.Second)
	for stats.Get("srv-cleanup") != nil && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if stats.Get("srv-cleanup") != nil {
		t.Fatal("expected StatsCache entry cleared by panel event cleanup subscriber")
	}

	select {
	case <-invalidated:
	case <-time.After(time.Second):
		t.Fatal("expected fleet cache invalidator called on ServerDeleted")
	}

	// Nil bus is a safe no-op.
	startPanelEventCleanup(ctx, nil, ev, nil)
}
