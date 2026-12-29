// Package panelrelay connects panel replicas over Redis pub/sub. A daemon holds
// one session to one panel. The relay tells every panel which nodes the others
// hold and forwards control requests to the panel that has the session.
package panelrelay

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

const (
	channelPrefix = "aelion:ha:relay:"
	allChannel    = channelPrefix + "all"

	announceInterval = 10 * time.Second
	announceDebounce = 100 * time.Millisecond
	// peerTTL is how long a silent panel's nodes still count as reachable.
	peerTTL = 3 * announceInterval
	// refreshTimeout bounds how long Refresh waits for the other panels.
	refreshTimeout = 3 * time.Second
	publishTimeout = 5 * time.Second
	// maxMessageAge rejects replayed messages. It has to allow for clock drift.
	maxMessageAge = time.Minute
	// replyMargin lets the owner's own timeout answer before the caller gives up.
	replyMargin = 2 * time.Second
	// maxMessageBytes stays below Redis' default pub/sub output buffer limit
	// (8 MB soft, 32 MB hard), above which Redis drops the subscriber.
	maxMessageBytes = 6 << 20
	maxConcurrent   = 128
)

// Errors in a Result that callers treat as "could not reach the node".
const (
	ErrNotConnected = "Node not connected"
	ErrTimedOut     = "Request timed out"
)

type messageKind string

const (
	kindHello    messageKind = "hello"    // broadcast: a panel started, announce yourselves
	kindPresence messageKind = "presence" // broadcast or reply to refresh: the sender's nodes
	kindBye      messageKind = "bye"      // broadcast: the sender shuts down
	kindRefresh  messageKind = "refresh"
	kindControl  messageKind = "control"
	kindRevoke   messageKind = "revoke"
	kindReply    messageKind = "reply"
)

// Node is a daemon session held by a panel. Times travel as ages, so clock
// drift between panels does not shift them.
type Node struct {
	NodeID           string               `json:"nodeId"`
	DaemonVersion    string               `json:"daemonVersion,omitempty"`
	ConnectedAge     time.Duration        `json:"connectedAge"`
	HeartbeatAge     time.Duration        `json:"heartbeatAge"`
	HeartbeatCount   int                  `json:"heartbeatCount"`
	MissedHeartbeats int                  `json:"missedHeartbeats"`
	Heartbeat        *heartbeats.Snapshot `json:"heartbeat,omitempty"`
	// Hardware is an encoded types.DetectedHardware.
	Hardware []byte `json:"hardware,omitempty"`
}

// PeerNode is a node held by another panel, as of ReceivedAt.
type PeerNode struct {
	Node
	PanelID    string
	ReceivedAt time.Time
}

type message struct {
	Kind   messageKind `json:"kind"`
	ID     string      `json:"id"`
	From   string      `json:"from"`
	SentAt time.Time   `json:"sentAt"`
	// Seq orders the presence messages of one panel.
	Seq     uint64                  `json:"seq,omitempty"`
	ReplyTo string                  `json:"replyTo,omitempty"`
	Nodes   []Node                  `json:"nodes,omitempty"`
	NodeID  string                  `json:"nodeId,omitempty"`
	Event   []byte                  `json:"event,omitempty"`
	Timeout time.Duration           `json:"timeout,omitempty"`
	Reason  string                  `json:"reason,omitempty"`
	Result  *sessionregistry.Result `json:"result,omitempty"`
}

// Host is the local side: the sessions this panel holds.
type Host interface {
	LocalNodes() []Node
	ControlLocalNode(ctx context.Context, nodeID string, event *services.ControlEvent, timeout time.Duration) sessionregistry.Result
	RevokeLocalNode(nodeID, reason string)
}

type peer struct {
	seq        uint64
	receivedAt time.Time
	nodes      map[string]Node
}

// Relay is this panel's end of the relay.
type Relay struct {
	rdb    *redis.Client
	id     string
	host   Host
	sealer *sealer
	log    *slog.Logger
	now    func() time.Time

	announceCh chan struct{}
	slots      chan struct{}

	mu         sync.Mutex
	seq        uint64
	peers      map[string]*peer
	pending    map[string]chan *message
	seen       map[string]time.Time
	prunedAt   time.Time
	warnedSeal bool
	warnedTime bool

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New returns a relay for the panel with the given instance ID. All panels of
// an installation must share the secret.
func New(rdb *redis.Client, instanceID, secret string, host Host) (*Relay, error) {
	if rdb == nil || instanceID == "" || host == nil {
		return nil, errors.New("panel relay needs redis, an instance ID and a host")
	}
	s, err := newSealer(secret)
	if err != nil {
		return nil, err
	}
	return &Relay{
		rdb:        rdb,
		id:         instanceID,
		host:       host,
		sealer:     s,
		log:        applog.With("ha"),
		now:        time.Now,
		announceCh: make(chan struct{}, 1),
		slots:      make(chan struct{}, maxConcurrent),
		peers:      make(map[string]*peer),
		pending:    make(map[string]chan *message),
		seen:       make(map[string]time.Time),
	}, nil
}

// Start subscribes and announces this panel until Close. If Redis is down, the
// subscription is made once it is back.
func (r *Relay) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	sub := r.rdb.Subscribe(ctx, allChannel, panelChannel(r.id))
	if _, err := sub.Receive(ctx); err != nil {
		r.log.Warn("Not connected to the other panels yet", "error", err)
	}
	r.cancel = cancel
	r.wg.Add(2)
	go func() {
		defer r.wg.Done()
		defer func() { _ = sub.Close() }()
		ch := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				r.receive(ctx, msg.Channel, []byte(msg.Payload))
			}
		}
	}()
	go func() {
		defer r.wg.Done()
		r.announceLoop(ctx)
	}()
	_, _ = r.publish(ctx, allChannel, &message{Kind: kindHello})
}

// Close tells the other panels that this one is gone and stops the relay.
func (r *Relay) Close(ctx context.Context) {
	if r == nil || r.cancel == nil {
		return
	}
	r.cancel()
	r.wg.Wait()
	_, _ = r.publish(ctx, allChannel, &message{Kind: kindBye})
}

// Announce sends this panel's nodes to the others soon.
func (r *Relay) Announce() {
	if r == nil {
		return
	}
	select {
	case r.announceCh <- struct{}{}:
	default:
	}
}

func (r *Relay) announceLoop(ctx context.Context) {
	ticker := time.NewTicker(announceInterval)
	defer ticker.Stop()
	for {
		if _, err := r.publish(ctx, allChannel, r.presence()); err != nil && ctx.Err() == nil {
			r.log.Warn("Failed to announce nodes to other panels", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-r.announceCh:
			select {
			case <-ctx.Done():
				return
			case <-time.After(announceDebounce):
			}
			select {
			case <-r.announceCh:
			default:
			}
		}
	}
}

// presence takes the number before the snapshot: a higher number then never
// carries older nodes than a lower one that was already sent.
func (r *Relay) presence() *message {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	return &message{Kind: kindPresence, Seq: r.seq, Nodes: r.host.LocalNodes()}
}

// Nodes returns the nodes held by other panels.
func (r *Relay) Nodes() map[string]PeerNode {
	out := map[string]PeerNode{}
	if r == nil {
		return out
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for panelID, p := range r.livePeersLocked() {
		for id, n := range p.nodes {
			current, exists := out[id]
			out[id] = newer(current, exists, PeerNode{Node: n, PanelID: panelID, ReceivedAt: p.receivedAt})
		}
	}
	return out
}

// ConnectedAt is the start of the node's session.
func (n PeerNode) ConnectedAt() time.Time { return n.ReceivedAt.Add(-n.ConnectedAge) }

// LastHeartbeat is when the node's panel got its last heartbeat.
func (n PeerNode) LastHeartbeat() time.Time { return n.ReceivedAt.Add(-n.HeartbeatAge) }

// Node returns nodeID if another panel holds it.
func (r *Relay) Node(nodeID string) (found PeerNode, ok bool) {
	if r == nil {
		return PeerNode{}, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for panelID, p := range r.livePeersLocked() {
		if n, listed := p.nodes[nodeID]; listed {
			found, ok = newer(found, ok, PeerNode{Node: n, PanelID: panelID, ReceivedAt: p.receivedAt}), true
		}
	}
	return found, ok
}

// newer picks the later session: a node that moved may be listed twice.
func newer(current PeerNode, exists bool, candidate PeerNode) PeerNode {
	if exists && !candidate.ConnectedAt().After(current.ConnectedAt()) {
		return current
	}
	return candidate
}

// HasPeers reports whether another panel is running.
func (r *Relay) HasPeers() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.livePeersLocked()) > 0
}

func (r *Relay) livePeersLocked() map[string]*peer {
	now := r.now()
	for id, p := range r.peers {
		if now.Sub(p.receivedAt) >= peerTTL {
			delete(r.peers, id)
		}
	}
	return r.peers
}

// Refresh asks every other panel for its current nodes and waits for the
// answers. Without an error, Nodes is at least as recent as this call.
func (r *Relay) Refresh(ctx context.Context) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.peers))
	for id := range r.livePeersLocked() {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, refreshTimeout)
	defer cancel()
	errs := make(chan error, len(ids))
	for _, id := range ids {
		go func() {
			_, err := r.call(ctx, id, &message{Kind: kindRefresh})
			if errors.Is(err, errNoReceiver) {
				r.forget(id)
				err = nil
			}
			errs <- err
		}()
	}
	var firstErr error
	for range ids {
		if err := <-errs; err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// Control sends event to nodeID through the panel that holds its session.
func (r *Relay) Control(ctx context.Context, nodeID string, event *services.ControlEvent, timeout time.Duration) sessionregistry.Result {
	owner, ok := r.Node(nodeID)
	if !ok {
		return sessionregistry.Result{Error: ErrNotConnected}
	}
	raw, err := proto.Marshal(event)
	if err != nil {
		return sessionregistry.Result{Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout+replyMargin)
	defer cancel()
	reply, err := r.call(ctx, owner.PanelID, &message{Kind: kindControl, NodeID: nodeID, Event: raw, Timeout: timeout})
	switch {
	case errors.Is(err, errNoReceiver):
		r.forget(owner.PanelID)
		return sessionregistry.Result{Error: ErrNotConnected}
	case errors.Is(err, errTooLarge):
		return sessionregistry.Result{Error: err.Error()}
	case err != nil:
		if ctx.Err() == nil {
			r.log.Warn("Failed to reach the panel that holds a node", "nodeId", nodeID, "panel", owner.PanelID, "error", err)
		}
		return sessionregistry.Result{Error: ErrTimedOut}
	case reply.Result == nil:
		return sessionregistry.Result{Error: ErrNotConnected}
	}
	return *reply.Result
}

// Revoke makes the panel that holds nodeID close its session.
func (r *Relay) Revoke(ctx context.Context, nodeID, reason string) error {
	owner, ok := r.Node(nodeID)
	if !ok {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	_, err := r.call(ctx, owner.PanelID, &message{Kind: kindRevoke, NodeID: nodeID, Reason: reason})
	return err
}

func (r *Relay) forget(panelID string) {
	r.mu.Lock()
	delete(r.peers, panelID)
	r.mu.Unlock()
}

var (
	errNoReceiver = errors.New("panel is gone")
	errTooLarge   = errors.New("too large to send through another panel")
)

// call sends msg to one panel and waits for its reply.
func (r *Relay) call(ctx context.Context, panelID string, msg *message) (*message, error) {
	msg.ID = rand.Text()
	ch := make(chan *message, 1)
	r.mu.Lock()
	r.pending[msg.ID] = ch
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.pending, msg.ID)
		r.mu.Unlock()
	}()
	receivers, err := r.publish(ctx, panelChannel(panelID), msg)
	if err != nil {
		return nil, err
	}
	if receivers == 0 {
		return nil, errNoReceiver
	}
	select {
	case reply := <-ch:
		return reply, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (r *Relay) publish(ctx context.Context, channel string, msg *message) (int64, error) {
	if msg.ID == "" {
		msg.ID = rand.Text()
	}
	msg.From = r.id
	msg.SentAt = r.now()
	plain, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	sealed := r.sealer.seal(channel, plain)
	if len(sealed) > maxMessageBytes {
		return 0, errTooLarge
	}
	ctx, cancel := context.WithTimeout(ctx, publishTimeout)
	defer cancel()
	return r.rdb.Publish(ctx, channel, sealed).Result()
}

func (r *Relay) receive(ctx context.Context, channel string, sealed []byte) {
	plain, err := r.sealer.open(channel, sealed)
	if err != nil {
		r.mu.Lock()
		warned := r.warnedSeal
		r.warnedSeal = true
		r.mu.Unlock()
		if !warned {
			r.log.Warn("Ignoring messages of a panel with another JWT_SECRET on the same Redis. Panels of one installation must share it.")
		}
		return
	}
	var msg message
	if json.Unmarshal(plain, &msg) != nil || msg.From == r.id || !r.fresh(&msg) {
		return
	}
	switch msg.Kind {
	case kindHello:
		r.Announce()
	case kindPresence:
		r.storePresence(&msg)
	case kindBye:
		r.forget(msg.From)
	case kindReply:
		r.storePresence(&msg)
		r.mu.Lock()
		ch := r.pending[msg.ReplyTo]
		delete(r.pending, msg.ReplyTo)
		r.mu.Unlock()
		if ch != nil {
			ch <- &msg
		}
	case kindRefresh, kindControl, kindRevoke:
		select {
		case r.slots <- struct{}{}:
			go func() {
				defer func() { <-r.slots }()
				r.serve(ctx, &msg)
			}()
		default:
			r.log.Warn("Dropping a request of another panel: too many are running", "panel", msg.From)
		}
	}
}

// fresh rejects old and repeated messages.
func (r *Relay) fresh(msg *message) bool {
	now := r.now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if age := now.Sub(msg.SentAt); age > maxMessageAge || age < -maxMessageAge {
		if !r.warnedTime {
			r.warnedTime = true
			r.log.Warn("Ignoring messages of another panel: the clocks are not in sync", "panel", msg.From, "age", age)
		}
		return false
	}
	if now.Sub(r.prunedAt) >= announceInterval {
		r.prunedAt = now
		for id, until := range r.seen {
			if now.After(until) {
				delete(r.seen, id)
			}
		}
	}
	if _, dup := r.seen[msg.ID]; dup {
		return false
	}
	r.seen[msg.ID] = now.Add(2 * maxMessageAge)
	return true
}

func (r *Relay) storePresence(msg *message) {
	if msg.Seq == 0 {
		return
	}
	nodes := make(map[string]Node, len(msg.Nodes))
	for _, n := range msg.Nodes {
		nodes[n.NodeID] = n
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.peers[msg.From]; p != nil {
		if p.seq >= msg.Seq {
			return
		}
		if msg.Kind == kindReply {
			for id, n := range nodes {
				n.Hardware = p.nodes[id].Hardware
				nodes[id] = n
			}
		}
	}
	r.peers[msg.From] = &peer{seq: msg.Seq, receivedAt: r.now(), nodes: nodes}
}

func (r *Relay) serve(ctx context.Context, req *message) {
	reply := &message{}
	switch req.Kind {
	case kindRefresh:
		// Refreshes are frequent, so leave the hardware to the announcements.
		reply = r.presence()
		for i := range reply.Nodes {
			reply.Nodes[i].Hardware = nil
		}
	case kindRevoke:
		r.host.RevokeLocalNode(req.NodeID, req.Reason)
	case kindControl:
		event := &services.ControlEvent{}
		if err := proto.Unmarshal(req.Event, event); err != nil {
			reply.Result = &sessionregistry.Result{Error: "invalid control request"}
			break
		}
		// req.Timeout bounds the wait inside the registry.
		result := r.host.ControlLocalNode(ctx, req.NodeID, event, req.Timeout)
		reply.Result = &result
	}
	reply.Kind = kindReply
	reply.ReplyTo = req.ID
	_, err := r.publish(ctx, panelChannel(req.From), reply)
	if errors.Is(err, errTooLarge) {
		_, err = r.publish(ctx, panelChannel(req.From), &message{
			Kind: kindReply, ReplyTo: req.ID, Result: &sessionregistry.Result{Error: errTooLarge.Error()},
		})
	}
	if err != nil && ctx.Err() == nil {
		r.log.Warn("Failed to answer another panel", "panel", req.From, "error", err)
	}
}

func panelChannel(id string) string { return channelPrefix + "panel:" + id }
