package panelrelay

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestMain(m *testing.M) {
	applog.InitTest()
	m.Run()
}

type fakeHost struct {
	mu      sync.Mutex
	nodes   []Node
	control func(nodeID string, event *services.ControlEvent) sessionregistry.Result
	revoked []string
}

func (h *fakeHost) LocalNodes() []Node {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Node(nil), h.nodes...)
}

func (h *fakeHost) setNodes(nodes ...Node) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.nodes = nodes
}

func (h *fakeHost) ControlLocalNode(_ context.Context, nodeID string, event *services.ControlEvent, _ time.Duration) sessionregistry.Result {
	return h.control(nodeID, event)
}

func (h *fakeHost) RevokeLocalNode(nodeID, _ string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.revoked = append(h.revoked, nodeID)
}

func startRelay(t *testing.T, mr *miniredis.Miniredis, id, secret string, host Host) *Relay {
	t.Helper()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	r, err := New(rdb, id, secret, host)
	require.NoError(t, err)
	r.Start(context.Background())
	t.Cleanup(func() {
		r.Close(context.Background())
		_ = rdb.Close()
	})
	return r
}

func waitForNode(t *testing.T, r *Relay, nodeID string) {
	t.Helper()
	require.Eventually(t, func() bool { _, ok := r.Node(nodeID); return ok }, 3*time.Second, 5*time.Millisecond)
}

func stopServer(id string) *services.ControlEvent {
	return &services.ControlEvent{Event: &services.ControlEvent_StopServer{StopServer: &services.ServerIdRequest{ServerId: id}}}
}

func TestControlReachesTheOwningPanel(t *testing.T) {
	mr := miniredis.RunT(t)
	got := make(chan string, 1)
	owner := &fakeHost{
		nodes: []Node{{NodeID: "node-1", ConnectedAge: time.Hour, HeartbeatCount: 7, Hardware: []byte("hw"),
			Heartbeat: &heartbeats.Snapshot{NodeID: "node-1", RunningServers: []string{"srv-1"}}}},
		control: func(nodeID string, event *services.ControlEvent) sessionregistry.Result {
			got <- nodeID + "/" + event.GetStopServer().GetServerId()
			return sessionregistry.Result{Success: true, Data: []byte(`{"ok":true}`)}
		},
	}
	startRelay(t, mr, "a", "secret", owner)
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	waitForNode(t, b, "node-1")

	node, _ := b.Node("node-1")
	assert.Equal(t, 7, node.HeartbeatCount)
	assert.Equal(t, []string{"srv-1"}, node.Heartbeat.RunningServers)
	assert.WithinDuration(t, time.Now().Add(-time.Hour), node.ConnectedAt(), 5*time.Second)

	res := b.Control(context.Background(), "node-1", stopServer("srv-1"), time.Second)
	assert.True(t, res.Success, res.Error)
	assert.JSONEq(t, `{"ok":true}`, string(res.Data))
	assert.Equal(t, "node-1/srv-1", <-got)

	require.NoError(t, b.Revoke(context.Background(), "node-1", "revoked"))
	assert.Equal(t, []string{"node-1"}, owner.revoked)

	assert.Equal(t, ErrNotConnected, b.Control(context.Background(), "node-2", stopServer("srv-1"), time.Second).Error)
}

func TestRefreshReturnsTheCurrentState(t *testing.T) {
	mr := miniredis.RunT(t)
	owner := &fakeHost{nodes: []Node{{NodeID: "node-1", Hardware: []byte("hw"), Heartbeat: &heartbeats.Snapshot{}}}}
	startRelay(t, mr, "a", "secret", owner)
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	waitForNode(t, b, "node-1")

	// The owner knows about the start but has not announced it.
	owner.setNodes(Node{NodeID: "node-1", Hardware: []byte("hw"), Heartbeat: &heartbeats.Snapshot{RunningServers: []string{"new"}}})
	require.NoError(t, b.Refresh(context.Background()))
	node, _ := b.Node("node-1")
	assert.Equal(t, []string{"new"}, node.Heartbeat.RunningServers)
	assert.Equal(t, []byte("hw"), node.Hardware, "a refresh keeps the announced hardware")
}

func TestClosedPanelIsForgottenAtOnce(t *testing.T) {
	mr := miniredis.RunT(t)
	a := startRelay(t, mr, "a", "secret", &fakeHost{nodes: []Node{{NodeID: "node-1"}}})
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	waitForNode(t, b, "node-1")

	a.Close(context.Background())
	require.Eventually(t, func() bool { _, ok := b.Node("node-1"); return !ok }, 3*time.Second, 5*time.Millisecond)
	assert.Equal(t, ErrNotConnected, b.Control(context.Background(), "node-1", stopServer("s"), time.Second).Error)
}

func TestSilentPanelExpires(t *testing.T) {
	mr := miniredis.RunT(t)
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	b.storePresence(&message{Kind: kindPresence, From: "a", Seq: 1, Nodes: []Node{{NodeID: "node-1"}}})
	assert.Len(t, b.Nodes(), 1)

	b.mu.Lock()
	b.peers["a"].receivedAt = time.Now().Add(-peerTTL)
	b.mu.Unlock()
	assert.Empty(t, b.Nodes())
}

// A crashed panel is still listed for a while, but nobody listens on its channel.
func TestCrashedPanelIsForgottenOnFirstUse(t *testing.T) {
	mr := miniredis.RunT(t)
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	b.storePresence(&message{Kind: kindPresence, From: "a", Seq: 1, Nodes: []Node{{NodeID: "node-1"}}})

	start := time.Now()
	res := b.Control(context.Background(), "node-1", stopServer("s"), 30*time.Second)
	assert.Equal(t, ErrNotConnected, res.Error)
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Empty(t, b.Nodes())
	assert.True(t, b.SawPeerWithin(time.Minute), "its nodes may still come back")
}

func TestHungPanelFailsRefreshAndControl(t *testing.T) {
	mr := miniredis.RunT(t)
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	sub := rdb.Subscribe(context.Background(), panelChannel("a"))
	_, err := sub.Receive(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Close() })
	b.storePresence(&message{Kind: kindPresence, From: "a", Seq: 1, Nodes: []Node{{NodeID: "node-1"}}})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	require.Error(t, b.Refresh(ctx))
	assert.Equal(t, ErrTimedOut, b.Control(ctx, "node-1", stopServer("s"), time.Second).Error)
	assert.Len(t, b.Nodes(), 1)
}

func TestOtherInstallationOnTheSameRedisIsIgnored(t *testing.T) {
	mr := miniredis.RunT(t)
	a := startRelay(t, mr, "a", "one", &fakeHost{nodes: []Node{{NodeID: "node-1"}}})
	b := startRelay(t, mr, "b", "two", &fakeHost{})
	a.Announce()
	require.Eventually(t, func() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.warnedSeal }, 3*time.Second, 5*time.Millisecond)
	assert.False(t, b.SawPeerWithin(time.Hour))
}

func TestReceiveRejectsReplayedOldAndRedirectedMessages(t *testing.T) {
	mr := miniredis.RunT(t)
	calls := make(chan struct{}, 10)
	b := startRelay(t, mr, "b", "secret", &fakeHost{control: func(string, *services.ControlEvent) sessionregistry.Result {
		calls <- struct{}{}
		return sessionregistry.Result{Success: true}
	}})
	sealed := func(channel string, sentAt time.Time, id string) []byte {
		plain := []byte(`{"kind":"control","id":"` + id + `","from":"a","nodeId":"n","sentAt":"` + sentAt.Format(time.RFC3339Nano) + `"}`)
		msg, err := b.sealer.seal(channel, plain)
		require.NoError(t, err)
		return msg
	}
	ctx := context.Background()
	own := panelChannel("b")

	valid := sealed(own, time.Now(), "1")
	assert.False(t, bytes.Contains(valid, []byte("control")), "messages are encrypted")
	b.receive(ctx, own, valid)
	b.receive(ctx, own, valid)                                              // replayed
	b.receive(ctx, own, sealed(own, time.Now().Add(-2*maxMessageAge), "2")) // old
	b.receive(ctx, own, sealed(panelChannel("c"), time.Now(), "3"))         // for another panel
	b.receive(ctx, own, []byte(`{"kind":"control","id":"4","from":"a"}`))   // not sealed

	require.Eventually(t, func() bool { return len(calls) == 1 }, time.Second, 5*time.Millisecond)
	assert.Never(t, func() bool { return len(calls) > 1 }, 100*time.Millisecond, 10*time.Millisecond)
}

func TestTooLargeMessagesFailClearly(t *testing.T) {
	mr := miniredis.RunT(t)
	startRelay(t, mr, "a", "secret", &fakeHost{
		nodes: []Node{{NodeID: "node-1"}},
		control: func(string, *services.ControlEvent) sessionregistry.Result {
			return sessionregistry.Result{Success: true, Data: append(append([]byte{'"'}, bytes.Repeat([]byte("x"), maxMessageBytes)...), '"')}
		},
	})
	b := startRelay(t, mr, "b", "secret", &fakeHost{})
	waitForNode(t, b, "node-1")

	reply := b.Control(context.Background(), "node-1", stopServer("s"), 5*time.Second)
	assert.Equal(t, errTooLarge.Error(), reply.Error)
	request := b.Control(context.Background(), "node-1", stopServer(string(bytes.Repeat([]byte("x"), maxMessageBytes))), 5*time.Second)
	assert.Equal(t, errTooLarge.Error(), request.Error)
}

func TestNewerSessionWinsWhenANodeIsListedTwice(t *testing.T) {
	mr := miniredis.RunT(t)
	c := startRelay(t, mr, "c", "secret", &fakeHost{})
	c.storePresence(&message{Kind: kindPresence, From: "a", Seq: 1, Nodes: []Node{{NodeID: "node-1", SessionAge: time.Hour}}})
	c.storePresence(&message{Kind: kindPresence, From: "b", Seq: 1, Nodes: []Node{{NodeID: "node-1", ConnectedAge: 2 * time.Hour, SessionAge: time.Minute}}})
	node, ok := c.Node("node-1")
	require.True(t, ok)
	assert.Equal(t, "b", node.PanelID)
	assert.Equal(t, "b", c.Nodes()["node-1"].PanelID)

	// Sent before b's session began, but delivered after it.
	c.storePresence(&message{Kind: kindPresence, From: "d", Seq: 1, SentAt: time.Now().Add(-5 * time.Minute),
		Nodes: []Node{{NodeID: "node-1", SessionAge: time.Second}}})
	node, _ = c.Node("node-1")
	assert.Equal(t, "b", node.PanelID)
}

// The caller has given up by then, and a server it believes to be running may
// have players again.
func TestLateControlRequestIsDropped(t *testing.T) {
	mr := miniredis.RunT(t)
	calls := make(chan string, 2)
	b := startRelay(t, mr, "b", "secret", &fakeHost{control: func(nodeID string, _ *services.ControlEvent) sessionregistry.Result {
		calls <- nodeID
		return sessionregistry.Result{Success: true}
	}})
	request := func(nodeID string, age time.Duration) {
		b.serve(context.Background(), &message{Kind: kindControl, From: "a", NodeID: nodeID, Timeout: 5 * time.Second, SentAt: time.Now().Add(-age)})
	}
	request("late", 25*time.Second)
	request("in-time", 4*time.Second)
	assert.Equal(t, "in-time", <-calls)
	assert.Empty(t, calls)
}

func TestStartAndCloseDoNotWaitForAHungRedis(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	rdb := redis.NewClient(&redis.Options{Addr: ln.Addr().String()})
	t.Cleanup(func() { _ = rdb.Close() })
	r, err := New(rdb, "a", "secret", &fakeHost{})
	require.NoError(t, err)

	start := time.Now()
	r.Start(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	r.Close(ctx)
	assert.Less(t, time.Since(start), time.Second)
}
