package groups

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelrelay"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

// peerPanel is a second panel that holds the session of node "n-peer".
type peerPanel struct {
	mu      sync.Mutex
	running []string
	stopped []string
	deleted []string
	// hung makes the node ignore requests.
	hung bool
}

func (p *peerPanel) LocalNodes() []panelrelay.Node {
	p.mu.Lock()
	defer p.mu.Unlock()
	return []panelrelay.Node{{
		NodeID: "n-peer", ConnectedAge: time.Hour, SessionAge: time.Hour, HeartbeatCount: 100,
		Heartbeat: &heartbeats.Snapshot{NodeID: "n-peer", RunningServers: append([]string(nil), p.running...)},
	}}
}

func (p *peerPanel) ControlLocalNode(_ context.Context, _ string, ev *servicespb.ControlEvent, _ time.Duration) sessionregistry.Result {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.hung {
		return sessionregistry.Result{Error: panelrelay.ErrTimedOut}
	}
	if id := ev.GetStopServer().GetServerId(); id != "" {
		p.stopped = append(p.stopped, id)
	}
	if id := ev.GetDeleteServer().GetServerId(); id != "" {
		p.deleted = append(p.deleted, id)
	}
	return sessionregistry.Result{Success: true}
}

func (p *peerPanel) RevokeLocalNode(string, string) {}

func (p *peerPanel) setRunning(ids ...string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running = ids
}

func (p *peerPanel) calls() (stopped, deleted []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.stopped...), append([]string(nil), p.deleted...)
}

// addPeerPanel returns once this panel knows the other one's node and no
// announcement is due for some seconds.
func (f *graceFixture) addPeerPanel(t *testing.T, running ...string) *peerPanel {
	t.Helper()
	mr := miniredis.RunT(t)
	link := func(id string, host panelrelay.Host) *panelrelay.Relay {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
		relay, err := panelrelay.New(rdb, id, "secret", host)
		if err != nil {
			t.Fatal(err)
		}
		relay.Start(context.Background())
		t.Cleanup(func() { relay.Close(context.Background()); _ = rdb.Close() })
		return relay
	}
	p := &peerPanel{running: running}
	link("peer", p)
	f.mgr.SetRelay(link("leader", f.mgr))

	deadline := time.Now().Add(3 * time.Second)
	for !f.mgr.IsNodeConnected("n-peer") {
		if time.Now().After(deadline) {
			t.Fatal("the peer's node did not show up")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	return p
}

func TestScalerStopsSurplusOnPeerPanel(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-peer", Status: db.ServerStatusRUNNING},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING, CurrentPlayers: 1})
	f.endGrace()
	peer := f.addPeerPanel(t, "s-peer")

	if ev := f.evaluate(t); ev.Action != "scale_down" {
		t.Fatalf("expected scale_down, got %+v", ev)
	}
	if stopped, _ := peer.calls(); len(stopped) != 1 || stopped[0] != "s-peer" {
		t.Fatalf("expected the empty server on the other panel to stop, got %v", stopped)
	}
}

func TestScalerRemovesDeadMemberOnPeerPanel(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-dead", NodeID: "n-peer", Status: db.ServerStatusSTOPPED},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING})
	peer := f.addPeerPanel(t)

	f.evaluate(t)
	if _, deleted := peer.calls(); len(deleted) != 1 || deleted[0] != "s-dead" {
		t.Fatalf("expected the stopped server to be deleted on its node, got %v", deleted)
	}
}

// A server that just started is RUNNING in the database before the periodic
// announcement lists it. It must not look crashed.
func TestScalerKeepsMemberThatJustStartedOnPeerPanel(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-new", NodeID: "n-peer", Status: db.ServerStatusRUNNING})
	peer := f.addPeerPanel(t)
	peer.setRunning("s-new")

	ev := f.evaluate(t)
	f.wantUntouched(t)
	if ev.Action != "hold" {
		t.Fatalf("expected hold, got %+v", ev)
	}
}

// Every pass would otherwise add a server until the group is full, and then
// trip the heal circuit breaker.
func TestScalerWaitsWhenCrashedMemberCannotBeRemoved(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-crashed", NodeID: "n-peer", Status: db.ServerStatusCRASHED},
		db.ListGroupServersForScalerRow{ID: "s-near", NodeID: "n-on", Status: db.ServerStatusRUNNING, CurrentPlayers: 1})
	peer := f.addPeerPanel(t)
	peer.mu.Lock()
	peer.hung = true
	peer.mu.Unlock()

	for range 5 {
		if ev := f.evaluate(t); ev.Action == "error" {
			t.Fatalf("expected no replacement attempt, got %+v", ev)
		}
	}
	f.wantUntouched(t)
	if f.scaler.IsHealCircuitOpen("g1") || len(f.scaler.healHistory["g1"]) != 0 {
		t.Fatal("waiting must not use up heal attempts")
	}

	peer.mu.Lock()
	peer.hung = false
	peer.mu.Unlock()
	f.evaluate(t)
	if _, deleted := peer.calls(); len(deleted) != 1 || deleted[0] != "s-crashed" {
		t.Fatalf("expected the crashed server to be removed once its node answers, got %v", deleted)
	}
}

func TestForceDeleteKeepsRowWhilePeerNodeMayBeAlive(t *testing.T) {
	f := newGraceFixture(t, db.GroupStatusACTIVE, graceScaling, "",
		db.ListGroupServersForScalerRow{ID: "s-peer", NodeID: "n-other", Status: db.ServerStatusRUNNING})
	f.addPeerPanel(t)
	f.peerHeartbeat("n-other", 20*time.Second)

	if err := f.scaler.svc.servers.Delete(context.Background(), "s-peer", true); err == nil || err.Code != "DELETE_NODE_UNAVAILABLE" {
		t.Fatalf("expected DELETE_NODE_UNAVAILABLE, got %v", err)
	}
	f.wantUntouched(t)

	f.peerHeartbeat("n-other", nodes.ReconnectGrace)
	if err := f.scaler.svc.servers.Delete(context.Background(), "s-peer", true); err != nil {
		t.Fatalf("a dead node must not block a forced delete: %v", err)
	}
}
