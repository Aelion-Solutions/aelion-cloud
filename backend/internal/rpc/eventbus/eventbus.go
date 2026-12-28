// Package eventbus ports backend/rpc/event-bus.ts: an in-process pub/sub
// hub fanning daemon/server events out to connected PanelService streams
// (panel dashboard events, per-server console lines, admin log tail).
//
// TS's RpcEventBus used a StreamingQueue per subscriber backed by an
// unbounded JS array - a slow consumer could grow without limit but would
// never lose events. Go channels are necessarily bounded, so each
// subscriber gets a buffered channel and, on overflow, the oldest queued
// event is dropped to make room for the new one ("drop-oldest"). This keeps
// the publisher non-blocking (matching TS's fire-and-forget `push`, which
// swallows any subscriber error so "one broken subscriber must not block
// jobs/status for everyone else") while bounding memory for stalled
// consumers instead of growing forever.
//
// Filtering (ACL scoping, log query filters) is deliberately NOT done here:
// TS's Subscription.push closure captured request-scoped ACL state and
// mutated it in place (e.g. adding newly created servers to the allow-list)
// as part of filtering. Porting that same closure-over-mutable-state pattern
// into a concurrent fan-out loop would require synchronizing each
// subscriber's ACL under the bus's publish lock. Instead, the bus hands
// every subscriber the raw event and internal/rpc/panelservice applies
// ACL/log filtering on the consumer side (see panelservice.Subscribe /
// SubscribeLogs), which keeps this package generic and reusable.
package eventbus

import (
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
	"sync"
)

// SubscriberBufferSize bounds each subscriber's per-event-type channel.
// TS's queue was unbounded; this is the drop-oldest backstop for consumers
// that stall or disconnect without unsubscribing promptly.
const SubscriberBufferSize = 256

// PanelSubscribeOpts carries per-subscriber metadata used by PublishJobToUser
// (ports RpcEventBus.Subscription in backend/rpc/event-bus.ts).
type PanelSubscribeOpts struct {
	UserID         string
	IncludeJobs    bool
	IncludeAllJobs bool
}

type panelSubscription struct {
	ch             chan *services.PanelEvent
	userID         string
	includeJobs    bool
	includeAllJobs bool
}

// Bus fans panel/console/log events out to subscribers (ports RpcEventBus).
// Zero value is not usable; construct with NewBus.
type Bus struct {
	mu     sync.RWMutex
	nextID uint64

	panelSubs   map[uint64]panelSubscription
	consoleSubs map[string]map[uint64]chan *types.ConsoleEvent
	logSubs     map[uint64]chan *types.LogEntry
}

// NewBus constructs an empty event bus.
func NewBus() *Bus {
	return &Bus{
		panelSubs:   make(map[uint64]panelSubscription),
		consoleSubs: make(map[string]map[uint64]chan *types.ConsoleEvent),
		logSubs:     make(map[uint64]chan *types.LogEntry),
	}
}

// SubscribePanel registers a broadcast panel-event listener (ports
// subscribePanel without job-user scoping). Prefer SubscribePanelForUser
// from PanelService streams.
func (b *Bus) SubscribePanel() (<-chan *services.PanelEvent, func()) {
	return b.SubscribePanelForUser(PanelSubscribeOpts{})
}

// SubscribePanelForUser registers a panel listener with job-delivery scope.
func (b *Bus) SubscribePanelForUser(opts PanelSubscribeOpts) (<-chan *services.PanelEvent, func()) {
	ch := make(chan *services.PanelEvent, SubscriberBufferSize)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.panelSubs[id] = panelSubscription{
		ch:             ch,
		userID:         opts.UserID,
		includeJobs:    opts.IncludeJobs,
		includeAllJobs: opts.IncludeAllJobs,
	}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		delete(b.panelSubs, id)
		b.mu.Unlock()
	}
}

// PublishPanel fans an event out to every panel subscriber (ports
// publishPanel). Never blocks: a full subscriber buffer drops its oldest
// queued event to make room.
func (b *Bus) PublishPanel(event *services.PanelEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.panelSubs {
		offerDropOldest(sub.ch, event)
	}
}

// PublishJobToUser delivers a jobUpdated event only to subscribers that
// opted into jobs and either own the job or have includeAllJobs.
func (b *Bus) PublishJobToUser(userID string, event *services.PanelEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, sub := range b.panelSubs {
		if !sub.includeJobs {
			continue
		}
		if sub.userID == userID || sub.includeAllJobs {
			offerDropOldest(sub.ch, event)
		}
	}
}

// SubscribeConsole registers a console-line listener scoped to the given
// servers (ports subscribeConsole). All of them share one channel whose buffer
// grows with the number of servers.
func (b *Bus) SubscribeConsole(serverIDs ...string) (<-chan *types.ConsoleEvent, func()) {
	ch := make(chan *types.ConsoleEvent, SubscriberBufferSize*max(1, len(serverIDs)))
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	for _, serverID := range serverIDs {
		subs := b.consoleSubs[serverID]
		if subs == nil {
			subs = make(map[uint64]chan *types.ConsoleEvent)
			b.consoleSubs[serverID] = subs
		}
		subs[id] = ch
	}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		for _, serverID := range serverIDs {
			if subs := b.consoleSubs[serverID]; subs != nil {
				delete(subs, id)
				if len(subs) == 0 {
					delete(b.consoleSubs, serverID)
				}
			}
		}
		b.mu.Unlock()
	}
}

// PublishConsole fans a console event out to serverID's subscribers only
// (ports publishConsole; a no-op when nobody has that server's console open).
func (b *Bus) PublishConsole(serverID string, event *types.ConsoleEvent) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.consoleSubs[serverID] {
		offerDropOldest(ch, event)
	}
}

// SubscribeLogs registers a system-log listener (ports subscribeLogs).
func (b *Bus) SubscribeLogs() (<-chan *types.LogEntry, func()) {
	ch := make(chan *types.LogEntry, SubscriberBufferSize)
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.logSubs[id] = ch
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		delete(b.logSubs, id)
		b.mu.Unlock()
	}
}

// PublishLog fans a persisted log entry out to every log subscriber (ports
// publishLog).
func (b *Bus) PublishLog(entry *types.LogEntry) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.logSubs {
		offerDropOldest(ch, entry)
	}
}

// offerDropOldest sends item on ch without blocking. If the buffer is full,
// the oldest queued item is discarded to make room, then the send is
// retried. Concurrent publishers on the same channel make this "best
// effort" (two publishers can race between the drop and the retry), which
// is an acceptable approximation of TS's single-threaded unbounded queue:
// the bus never blocks and a slow consumer only ever loses the oldest
// events, never the newest.
func offerDropOldest[T any](ch chan T, item T) {
	for {
		select {
		case ch <- item:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}
