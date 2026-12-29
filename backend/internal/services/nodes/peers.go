package nodes

import (
	"context"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelrelay"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

var _ panelrelay.Host = (*Manager)(nil)

// SetRelay connects the manager to the other panel replicas.
func (m *Manager) SetRelay(relay *panelrelay.Relay) { m.relay = relay }

// LocalNodes describes the sessions this panel holds, for the other panels.
func (m *Manager) LocalNodes() []panelrelay.Node {
	ids := m.registry.ConnectedNodeIDs()
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]panelrelay.Node, 0, len(ids))
	for _, id := range ids {
		conn := m.connections[id]
		if conn == nil {
			continue
		}
		node := panelrelay.Node{
			NodeID:           id,
			DaemonVersion:    conn.DaemonVersion,
			ConnectedAge:     now.Sub(conn.ConnectedAt),
			HeartbeatAge:     now.Sub(conn.LastHeartbeat),
			HeartbeatCount:   conn.HeartbeatCount,
			MissedHeartbeats: conn.MissedHeartbeats,
			Heartbeat:        conn.LastHeartbeatData,
		}
		if conn.LastHardwareSnapshot != nil {
			node.Hardware, _ = proto.Marshal(conn.LastHardwareSnapshot)
		}
		out = append(out, node)
	}
	return out
}

func connectionFromPeer(peer panelrelay.PeerNode) *Connection {
	conn := &Connection{
		NodeID:            peer.NodeID,
		DaemonVersion:     peer.DaemonVersion,
		ConnectedAt:       peer.ConnectedAt(),
		LastHeartbeat:     peer.LastHeartbeat(),
		HeartbeatCount:    peer.HeartbeatCount,
		MissedHeartbeats:  peer.MissedHeartbeats,
		LastHeartbeatData: peer.Heartbeat,
	}
	if len(peer.Hardware) > 0 {
		hardware := &types.DetectedHardware{}
		if proto.Unmarshal(peer.Hardware, hardware) == nil {
			conn.LastHardwareSnapshot = hardware
		}
	}
	return conn
}

// ControlLocalNode runs another panel's control request on a session held here.
func (m *Manager) ControlLocalNode(ctx context.Context, nodeID string, event *services.ControlEvent, timeout time.Duration) sessionregistry.Result {
	return m.registry.Request(ctx, nodeID, func(string) *services.ControlEvent { return event }, timeout)
}

// RefreshPeers updates what is known about nodes on other panels. Between two
// updates that is a few seconds old. Call it after reading servers from the
// database and before deciding to stop or delete one that looks dead: a server
// that just started may otherwise be missing from its node's running list.
func (m *Manager) RefreshPeers(ctx context.Context) error {
	return m.relay.Refresh(ctx)
}

// IsHeldByPeer reports whether another panel holds, or may still hold, the
// node's session. A failed lookup counts as yes.
func (m *Manager) IsHeldByPeer(ctx context.Context, nodeID string) bool {
	if m.registry.IsConnected(nodeID) || !m.relay.HasPeers() {
		return false
	}
	if _, ok := m.relay.Node(nodeID); ok {
		return true
	}
	held, err := m.IsOnPeerPanel(ctx, nodeID)
	return held || err != nil
}
