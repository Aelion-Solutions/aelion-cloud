package eventbus

import (
	"testing"
	"time"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
)

func recvTimeout[T any](t *testing.T, ch <-chan T, d time.Duration) (T, bool) {
	t.Helper()
	select {
	case v := <-ch:
		return v, true
	case <-time.After(d):
		var zero T
		return zero, false
	}
}

func TestBus_PublishJobToUserScopesDelivery(t *testing.T) {
	bus := NewBus()
	ownerCh, unsubOwner := bus.SubscribePanelForUser(PanelSubscribeOpts{UserID: "user-a", IncludeJobs: true})
	defer unsubOwner()
	otherCh, unsubOther := bus.SubscribePanelForUser(PanelSubscribeOpts{UserID: "user-b", IncludeJobs: true})
	defer unsubOther()
	allJobsCh, unsubAll := bus.SubscribePanelForUser(PanelSubscribeOpts{UserID: "user-b", IncludeJobs: true, IncludeAllJobs: true})
	defer unsubAll()

	event := &services.PanelEvent{Event: &services.PanelEvent_JobUpdated{JobUpdated: &types.Job{Id: "job-1"}}}
	bus.PublishJobToUser("user-a", event)

	if _, ok := recvTimeout(t, ownerCh, time.Second); !ok {
		t.Fatalf("owner subscriber must receive jobUpdated")
	}
	if _, ok := recvTimeout(t, otherCh, 50*time.Millisecond); ok {
		t.Fatalf("other subscriber must not receive scoped jobUpdated")
	}
	if _, ok := recvTimeout(t, allJobsCh, time.Second); !ok {
		t.Fatalf("includeAllJobs subscriber must receive jobUpdated")
	}
}

func TestBus_PanelFanOut(t *testing.T) {
	bus := NewBus()
	ch1, unsub1 := bus.SubscribePanel()
	defer unsub1()
	ch2, unsub2 := bus.SubscribePanel()
	defer unsub2()

	event := &services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: "srv-1"}}
	bus.PublishPanel(event)

	got1, ok := recvTimeout(t, ch1, time.Second)
	if !ok || got1 != event {
		t.Fatalf("subscriber 1 did not receive published event")
	}
	got2, ok := recvTimeout(t, ch2, time.Second)
	if !ok || got2 != event {
		t.Fatalf("subscriber 2 did not receive published event")
	}
}

func TestBus_PanelUnsubscribeStopsDelivery(t *testing.T) {
	bus := NewBus()
	ch, unsub := bus.SubscribePanel()
	unsub()

	bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: "srv-1"}})

	if _, ok := recvTimeout(t, ch, 50*time.Millisecond); ok {
		t.Fatalf("expected no delivery after unsubscribe")
	}
}

func TestBus_ConsoleScopedByServerID(t *testing.T) {
	bus := NewBus()
	chA, unsubA := bus.SubscribeConsole("srv-a")
	defer unsubA()
	chB, unsubB := bus.SubscribeConsole("srv-b")
	defer unsubB()

	event := &types.ConsoleEvent{Event: &types.ConsoleEvent_Line{Line: &types.ConsoleLine{ServerId: "srv-a", Content: "hi"}}}
	bus.PublishConsole("srv-a", event)

	if _, ok := recvTimeout(t, chA, time.Second); !ok {
		t.Fatalf("srv-a subscriber did not receive its console event")
	}
	if _, ok := recvTimeout(t, chB, 50*time.Millisecond); ok {
		t.Fatalf("srv-b subscriber must not receive srv-a's console event")
	}
}

func TestBus_ConsoleUnsubscribeCleansUpEmptyServerEntry(t *testing.T) {
	bus := NewBus()
	_, unsub := bus.SubscribeConsole("srv-a")
	unsub()

	bus.mu.RLock()
	_, exists := bus.consoleSubs["srv-a"]
	bus.mu.RUnlock()
	if exists {
		t.Fatalf("expected the per-server subscriber map to be removed once empty")
	}
}

func TestBus_LogFanOut(t *testing.T) {
	bus := NewBus()
	ch, unsub := bus.SubscribeLogs()
	defer unsub()

	entry := &types.LogEntry{Id: "log-1", Message: "hello"}
	bus.PublishLog(entry)

	got, ok := recvTimeout(t, ch, time.Second)
	if !ok || got != entry {
		t.Fatalf("log subscriber did not receive published entry")
	}
}

func TestBus_PublishNeverBlocksOnFullBuffer(t *testing.T) {
	bus := NewBus()
	ch, unsub := bus.SubscribePanel()
	defer unsub()

	// Fill the buffer well past capacity without ever reading it; PublishPanel
	// must never block (drop-oldest keeps the channel writable).
	done := make(chan struct{})
	go func() {
		for i := 0; i < SubscriberBufferSize*4; i++ {
			bus.PublishPanel(&services.PanelEvent{Event: &services.PanelEvent_ServerDeleted{ServerDeleted: "srv-1"}})
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("PublishPanel blocked on a full subscriber buffer")
	}

	if len(ch) != SubscriberBufferSize {
		t.Fatalf("expected the buffer to be saturated at %d, got %d", SubscriberBufferSize, len(ch))
	}
}

func TestBus_DropOldestKeepsNewestEvent(t *testing.T) {
	bus := NewBus()
	ch, unsub := bus.SubscribePanel()
	defer unsub()

	var last *services.PanelEvent
	for i := 0; i < SubscriberBufferSize+10; i++ {
		last = &services.PanelEvent{Event: &services.PanelEvent_ServerCreated{ServerCreated: &types.Server{Id: "srv-1"}}}
		bus.PublishPanel(last)
	}

	// Drain the whole buffer; the final event we published must still be
	// present (drop-oldest never evicts the newest item).
	var sawLast bool
	for i := 0; i < SubscriberBufferSize; i++ {
		v, ok := recvTimeout(t, ch, time.Second)
		if !ok {
			t.Fatalf("expected %d buffered events, ran out after %d", SubscriberBufferSize, i)
		}
		if v == last {
			sawLast = true
		}
	}
	if !sawLast {
		t.Fatalf("expected the most recently published event to survive drop-oldest eviction")
	}
}
