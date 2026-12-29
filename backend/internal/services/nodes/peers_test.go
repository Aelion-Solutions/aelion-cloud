package nodes

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelrelay"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func newLinkedPanel(t *testing.T, mr *miniredis.Miniredis, id string) (*Manager, sessionregistry.Registry) {
	t.Helper()
	reg := sessionregistry.New()
	mgr := NewManager(reg, nil, nil, 0)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	relay, err := panelrelay.New(rdb, id, "secret", mgr)
	require.NoError(t, err)
	mgr.SetRelay(relay)
	relay.Start(context.Background())
	t.Cleanup(func() { relay.Close(context.Background()); _ = rdb.Close() })
	return mgr, reg
}

func (m *Manager) backdateSession(nodeID string, age time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.connections[nodeID].SessionStartedAt = time.Now().Add(-age)
}

// A node that moved can leave its old session half-open for minutes.
func TestLaterSessionWinsAfterANodeMoved(t *testing.T) {
	mr := miniredis.RunT(t)
	a, regA := newLinkedPanel(t, mr, "a")
	b, regB := newLinkedPanel(t, mr, "b")
	c, _ := newLinkedPanel(t, mr, "c")
	connect := func(m *Manager, reg sessionregistry.Registry, server string) {
		reg.Register("node-1", func(ev *services.ControlEvent) error {
			go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", server),
			}})
			return nil
		}, func() {})
		m.RegisterNode("node-1")
		m.UpdateHeartbeat("node-1", &heartbeats.Snapshot{NodeID: "node-1", RunningServers: []string{server},
			Allocated: heartbeats.Resources{Cpu: math.NaN()}})
	}
	wantOn := func(server string) {
		t.Helper()
		for _, m := range []*Manager{a, b, c} {
			require.Eventually(t, func() bool {
				_ = m.RefreshPeers(context.Background())
				hb := m.LastHeartbeat("node-1")
				return hb != nil && len(hb.RunningServers) == 1 && hb.RunningServers[0] == server &&
					m.Connections()["node-1"].LastHeartbeatData.RunningServers[0] == server
			}, 3*time.Second, 10*time.Millisecond)
			res := m.RequestNodeControl(context.Background(), "node-1", controls.StopServer("s"), time.Second, false)
			require.NotNil(t, res)
			assert.JSONEq(t, `"`+server+`"`, string(res.Data))
		}
	}

	connect(a, regA, "first")
	wantOn("first")
	a.backdateSession("node-1", time.Hour)
	connect(b, regB, "moved")
	wantOn("moved")
	b.backdateSession("node-1", time.Minute)
	connect(a, regA, "back")
	wantOn("back")
}

func TestManagerReachesNodesOfOtherPanels(t *testing.T) {
	mr := miniredis.RunT(t)
	owner, reg := newLinkedPanel(t, mr, "a")
	other, _ := newLinkedPanel(t, mr, "b")

	closed := make(chan struct{})
	reg.Register("node-1", func(ev *services.ControlEvent) error {
		if ev.GetAuthRevoked() == nil {
			go reg.HandleDaemonEvent("node-1", &services.DaemonEvent{Event: &services.DaemonEvent_ControlResponse{
				ControlResponse: sessionregistry.NewControlResponse(ev.GetCorrelationId(), ev.GetStopServer() != nil, "", ev.GetStopServer().GetServerId()),
			}})
		}
		return nil
	}, func() { close(closed) })
	owner.RegisterNode("node-1")
	owner.UpdateHardwareSnapshot("node-1", &types.DetectedHardware{Memory: &types.MemoryInfo{Total: 4096}})
	owner.UpdateHeartbeat("node-1", &heartbeats.Snapshot{NodeID: "node-1", RunningServers: []string{"srv-1"}})
	owner.AddServerToHeartbeat("node-1", "srv-2")
	require.Eventually(t, func() bool {
		hb := other.LastHeartbeat("node-1")
		return hb != nil && len(hb.RunningServers) == 2
	}, 3*time.Second, 5*time.Millisecond)

	assert.Equal(t, []string{"node-1"}, other.ConnectedNodeIDs())
	assert.Contains(t, other.Connections(), "node-1")
	assert.EqualValues(t, 4096, other.GetConnection("node-1").LastHardwareSnapshot.GetMemory().GetTotal())
	assert.Empty(t, other.LocalNodes(), "a panel announces only its own sessions")

	res := other.RequestNodeControl(context.Background(), "node-1", controls.StopServer("srv-1"), time.Second, false)
	require.NotNil(t, res)
	assert.True(t, res.Success)
	assert.JSONEq(t, `"srv-1"`, string(res.Data))
	assert.Nil(t, other.RequestNodeControl(context.Background(), "node-2", controls.StopServer("srv-1"), time.Second, true))

	other.RevokeConnection("node-1", "Node revoked")
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("the session on the other panel was not closed")
	}

	owner.UnregisterNode("node-1", nil)
	require.Eventually(t, func() bool { return !other.IsNodeConnected("node-1") }, 3*time.Second, 5*time.Millisecond)
}
