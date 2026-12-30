// Package nodes ports backend/services/node-manager.ts, node.ts and
// nodes/*: the in-memory connected-node registry, node CRUD/auth/config
// services and the security enforcement loop.
package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/panelrelay"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// Heartbeat cadence constants (port HEARTBEAT_* from node-manager.ts).
const (
	HeartbeatInterval   = 30 * time.Second
	HeartbeatTimeout    = 2 * HeartbeatInterval
	MaxMissedHeartbeats = 3
	// ReconnectGrace is how long a node may be gone (after a disconnect or a
	// panel start) before its servers are treated as lost.
	ReconnectGrace = HeartbeatInterval * MaxMissedHeartbeats
)

// Connection mirrors the TS NodeConnection record.
type Connection struct {
	NodeID        string
	DaemonVersion string
	ConnectedAt   time.Time
	// SessionStartedAt is the start of the current session. ConnectedAt also
	// covers the ones it replaced.
	SessionStartedAt     time.Time
	LastHeartbeat        time.Time
	HeartbeatCount       int
	MissedHeartbeats     int
	LastHeartbeatData    *heartbeats.Snapshot
	LastHardwareSnapshot *types.DetectedHardware
}

// clone returns a copy safe to read outside the manager lock.
func (c *Connection) clone() *Connection {
	if c == nil {
		return nil
	}
	dup := *c
	return &dup
}

// Result mirrors DaemonActionResult (success, error?, data?).
type Result struct {
	Success bool
	Error   string
	Data    json.RawMessage
}

// txBeginner abstracts *pgxpool.Pool.Begin for transactional resource sync
// (and allows pure-Go unit tests without opening database sockets).
type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Manager ports the TS NodeManager singleton.
type Manager struct {
	mu          sync.Mutex
	connections map[string]*Connection
	loopWG      sync.WaitGroup
	// graceStart (panel start or takeover) and disconnectedAt feed InReconnectGrace.
	graceStart     time.Time
	disconnectedAt map[string]time.Time
	// sessionEndedAt tells a heartbeat stored by this panel from a peer's.
	sessionEndedAt map[string]time.Time
	now            func() time.Time

	registry sessionregistry.Registry
	// relay reaches nodes connected to other panels (nil-safe).
	relay  *panelrelay.Relay
	q      *db.Queries
	txPool txBeginner
	events events.Events
	// controlTimeout ports config.daemon.timeout (default requestNodeControl timeout).
	controlTimeout time.Duration
	log            *slog.Logger
}

func NewManager(registry sessionregistry.Registry, q *db.Queries, ev events.Events, controlTimeout time.Duration) *Manager {
	if ev == nil {
		ev = events.Nop{}
	}
	if controlTimeout <= 0 {
		controlTimeout = 30 * time.Second
	}
	return &Manager{
		connections:    make(map[string]*Connection),
		graceStart:     time.Now(),
		disconnectedAt: make(map[string]time.Time),
		sessionEndedAt: make(map[string]time.Time),
		now:            time.Now,
		registry:       registry,
		q:              q,
		events:         ev,
		controlTimeout: controlTimeout,
		log:            applog.With("nodes"),
	}
}

// SetPool attaches the Postgres pool so SyncAllocatedResourcesFromServers runs
// inside a FOR UPDATE transaction on node_resources.
func (m *Manager) SetPool(pool *pgxpool.Pool) {
	if m == nil {
		return
	}
	if pool == nil {
		m.txPool = nil
		return
	}
	m.txPool = pool
}

// SetEvents swaps the event sink (phases 3/4 provide the real implementation).
func (m *Manager) SetEvents(ev events.Events) {
	if ev == nil {
		ev = events.Nop{}
	}
	m.events = ev
}

// StartHeartbeatLoop runs checkHeartbeats every HeartbeatInterval until ctx ends.
func (m *Manager) StartHeartbeatLoop(ctx context.Context) {
	m.loopWG.Add(1)
	go func() {
		defer m.loopWG.Done()
		ticker := time.NewTicker(HeartbeatInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.checkHeartbeats()
			}
		}
	}()
}

// Wait blocks until all background loops owned by Manager exit or ctx expires.
func (m *Manager) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.loopWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RegisterNode ports registerNode (preserves connectedAt/heartbeatCount on re-arm).
func (m *Manager) RegisterNode(nodeID string) {
	now := time.Now()
	m.mu.Lock()
	existing := m.connections[nodeID]
	conn := &Connection{
		NodeID:           nodeID,
		ConnectedAt:      now,
		SessionStartedAt: now,
		LastHeartbeat:    now,
		MissedHeartbeats: 0,
	}
	if existing != nil {
		conn.DaemonVersion = existing.DaemonVersion
		conn.ConnectedAt = existing.ConnectedAt
		conn.HeartbeatCount = existing.HeartbeatCount
		conn.LastHeartbeatData = existing.LastHeartbeatData
		conn.LastHardwareSnapshot = existing.LastHardwareSnapshot
	}
	m.connections[nodeID] = conn
	m.mu.Unlock()

	m.log.Info(fmt.Sprintf("Node %s connected", nodeID), "source", "node", "nodeId", nodeID, "rearmed", existing != nil)

	// last_heartbeat is only written for real heartbeats: other panels take a
	// recent one as proof that the node is alive.
	m.relay.Announce()
	m.events.OnNodeConnected(nodeID)
}

// SetDaemonVersion records the authenticated daemon version on the live node connection.
func (m *Manager) SetDaemonVersion(nodeID, daemonVersion string) {
	if nodeID == "" || daemonVersion == "" {
		return
	}
	m.mu.Lock()
	if conn := m.connections[nodeID]; conn != nil {
		conn.DaemonVersion = daemonVersion
	}
	m.mu.Unlock()
}

// EnsureConnectionTracking ports ensureConnectionTracking (zombie recovery).
func (m *Manager) EnsureConnectionTracking(nodeID string) {
	m.mu.Lock()
	_, tracked := m.connections[nodeID]
	m.mu.Unlock()
	if tracked {
		return
	}
	if !m.registry.IsConnected(nodeID) {
		return
	}
	m.log.Warn(fmt.Sprintf("Re-arming connection tracking for live RPC session %s", nodeID), "source", "node", "nodeId", nodeID)
	m.RegisterNode(nodeID)
}

// ForceOffline ports forceOffline: close the bidi stream so the daemon reconnects.
func (m *Manager) ForceOffline(nodeID, reason string) {
	hadSession := m.registry.IsConnected(nodeID)
	m.log.Warn(fmt.Sprintf("Forcing node offline (%s)", reason), "source", "node", "nodeId", nodeID, "closeSession", hadSession)

	if hadSession {
		// Stream end runs the session cleanup -> generation-safe unregister.
		m.registry.CloseSession(nodeID)
		return
	}
	m.UnregisterNode(nodeID, nil)
}

// UnregisterNode ports unregisterNodeAsync. A generation mismatch (stale
// disconnect racing a newer reconnect) is a no-op and returns false.
func (m *Manager) UnregisterNode(nodeID string, generation *uint64) bool {
	removedSession := m.registry.Unregister(nodeID, generation)

	if generation != nil && !removedSession {
		if currentGen, ok := m.registry.Generation(nodeID); ok && currentGen != *generation {
			m.log.Debug(fmt.Sprintf("Skipping stale disconnect cleanup for %s (newer session active)", nodeID),
				"source", "node", "nodeId", nodeID, "generation", *generation, "currentGeneration", currentGen)
			return false
		}
	}

	m.mu.Lock()
	conn, tracked := m.connections[nodeID]
	if !tracked && !removedSession {
		m.mu.Unlock()
		return false
	}
	delete(m.connections, nodeID)
	m.sessionEndedAt[nodeID] = m.now()
	// Only a session that sent a heartbeat restarts the grace, so a node that
	// keeps connecting and dying cannot extend it forever.
	if conn != nil && conn.HeartbeatCount > 0 {
		m.disconnectedAt[nodeID] = m.now()
	}
	m.mu.Unlock()

	m.log.Info(fmt.Sprintf("Node %s disconnected", nodeID), "source", "node", "nodeId", nodeID)
	m.relay.Announce()
	m.events.OnNodeDisconnected(nodeID)
	return true
}

// UpdateHeartbeat ports updateHeartbeat.
// Database persistence of last_heartbeat is handled once by daemonservice.persistHeartbeatAsync
// to avoid duplicate concurrent writes on every heartbeat.
func (m *Manager) UpdateHeartbeat(nodeID string, data *heartbeats.Snapshot) {
	m.EnsureConnectionTracking(nodeID)
	m.mu.Lock()
	conn := m.connections[nodeID]
	if conn == nil {
		m.mu.Unlock()
		return
	}
	conn.LastHeartbeat = time.Now()
	conn.HeartbeatCount++
	conn.MissedHeartbeats = 0
	conn.LastHeartbeatData = data
	m.mu.Unlock()
}

// UpdateHardwareSnapshot ports updateHardwareSnapshot.
func (m *Manager) UpdateHardwareSnapshot(nodeID string, hardware *types.DetectedHardware) {
	m.EnsureConnectionTracking(nodeID)
	m.mu.Lock()
	if conn := m.connections[nodeID]; conn != nil {
		conn.LastHardwareSnapshot = hardware
	}
	m.mu.Unlock()
}

// checkHeartbeats ports the private checkHeartbeats interval body.
func (m *Manager) checkHeartbeats() {
	now := time.Now()

	type offline struct {
		nodeID string
		missed int
	}
	var toForce []offline

	m.mu.Lock()
	for nodeID, conn := range m.connections {
		if now.Sub(conn.LastHeartbeat) > HeartbeatTimeout {
			conn.MissedHeartbeats++
			if conn.MissedHeartbeats >= MaxMissedHeartbeats {
				toForce = append(toForce, offline{nodeID, conn.MissedHeartbeats})
			}
		}
	}
	m.mu.Unlock()

	for _, item := range toForce {
		m.ForceOffline(item.nodeID, fmt.Sprintf("missed %d heartbeats", item.missed))
	}

	for _, nodeID := range m.registry.ConnectedNodeIDs() {
		// Live RPC without panel tracking - re-arm instead of leaving a zombie.
		m.EnsureConnectionTracking(nodeID)
	}
}

// GetConnection returns a copy of the node's connection to this or another
// panel (nil when it has none).
func (m *Manager) GetConnection(nodeID string) *Connection {
	peer, ok := m.relay.Node(nodeID)
	m.mu.Lock()
	conn := m.connections[nodeID].clone()
	m.mu.Unlock()
	if ok && (conn == nil || supersedes(peer, conn)) {
		return connectionFromPeer(peer)
	}
	return conn
}

// Connections returns a snapshot of the connections to all panels.
func (m *Manager) Connections() map[string]*Connection {
	peers := m.relay.Nodes()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]*Connection, len(m.connections)+len(peers))
	for id, peer := range peers {
		out[id] = connectionFromPeer(peer)
	}
	for id, conn := range m.connections {
		if peer, ok := peers[id]; !ok || !supersedes(peer, conn) {
			out[id] = conn.clone()
		}
	}
	return out
}

// ConnectedNodeIDs returns the nodes that RequestNodeControl can reach,
// directly or through another panel.
func (m *Manager) ConnectedNodeIDs() []string {
	ids := m.registry.ConnectedNodeIDs()
	for id := range m.relay.Nodes() {
		if !m.registry.IsConnected(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// IsNodeConnected reports whether RequestNodeControl can reach the node,
// directly or through another panel.
func (m *Manager) IsNodeConnected(nodeID string) bool {
	if m.registry.IsConnected(nodeID) {
		return true
	}
	_, ok := m.relay.Node(nodeID)
	return ok
}

// SessionGeneration identifies the node's current session on this panel.
func (m *Manager) SessionGeneration(nodeID string) (uint64, bool) {
	return m.registry.Generation(nodeID)
}

// StartReconnectGrace gives every offline node a new grace beginning at t. It
// is used when this panel takes over from another one, whose nodes still have
// to reconnect here.
func (m *Manager) StartReconnectGrace(t time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.graceStart = t
}

// InReconnectGrace reports whether nodeID is connected or may still come back:
// it disconnected, or the panel started or took over, less than ReconnectGrace
// ago. Sessions live in memory, so right after a start every node looks offline.
func (m *Manager) InReconnectGrace(nodeID string) bool {
	if nodeID == "" {
		return false
	}
	connected := m.registry.IsConnected(nodeID)
	m.mu.Lock()
	defer m.mu.Unlock()
	if connected || m.connections[nodeID] != nil {
		return true
	}
	goneSince := m.graceStart
	if at := m.disconnectedAt[nodeID]; at.After(goneSince) {
		goneSince = at
	}
	return m.now().Sub(goneSince) < ReconnectGrace
}

// IsOnPeerPanel reports whether nodeID, which has no session here, is connected
// to another panel replica: its last stored heartbeat is recent and newer than
// anything this panel can have stored for it.
func (m *Manager) IsOnPeerPanel(ctx context.Context, nodeID string) (bool, error) {
	node, err := m.q.GetNodeByID(ctx, nodeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if node.LastHeartbeat == nil {
		return false, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.now().Sub(*node.LastHeartbeat) < ReconnectGrace &&
		node.LastHeartbeat.After(m.sessionEndedAt[nodeID]), nil
}

// clusterHeartbeatLivenessWindow matches the disconnect grace window so a node
// connected to a peer panel replica in multi-panel HA is recognized as online.
const clusterHeartbeatLivenessWindow = ReconnectGrace

// ClusterConnectedNodeIDs returns the union of locally connected nodes and
// nodes with a recent heartbeat persisted in Postgres (including nodes
// connected to peer panel replicas). Fails closed by returning an error on DB
// query failure so callers never treat live cluster nodes as offline.
func (m *Manager) ClusterConnectedNodeIDs(ctx context.Context) ([]string, error) {
	local := m.ConnectedNodeIDs()
	seen := make(map[string]struct{}, len(local))
	out := make([]string, 0, len(local))
	for _, id := range local {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	if m.q == nil {
		return out, nil
	}
	cutoff := time.Now().Add(-clusterHeartbeatLivenessWindow)
	recent, err := m.q.ListRecentlyActiveNodeIDs(ctx, &cutoff)
	if err != nil {
		return nil, err
	}
	for _, id := range recent {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

// IsNodeConnectedClusterWide reports whether nodeID is connected locally OR
// has a recent heartbeat in Postgres from any panel replica.
func (m *Manager) IsNodeConnectedClusterWide(ctx context.Context, nodeID string) (bool, error) {
	if nodeID == "" {
		return false, nil
	}
	if m.IsNodeConnected(nodeID) {
		return true, nil
	}
	if m.q == nil {
		return false, nil
	}
	cutoff := time.Now().Add(-clusterHeartbeatLivenessWindow)
	return m.q.IsNodeRecentlyActive(ctx, db.IsNodeRecentlyActiveParams{
		ID:            nodeID,
		LastHeartbeat: &cutoff,
	})
}

// LastHeartbeat ports getLastHeartbeat.
func (m *Manager) LastHeartbeat(nodeID string) *heartbeats.Snapshot {
	if conn := m.GetConnection(nodeID); conn != nil {
		return conn.LastHeartbeatData
	}
	return nil
}

// RemoveServerFromHeartbeat drops a server from the cached heartbeat list so
// live status does not stay Running until the next beat.
func (m *Manager) RemoveServerFromHeartbeat(nodeID, serverID string) {
	defer m.relay.Announce()
	m.mu.Lock()
	defer m.mu.Unlock()
	conn := m.connections[nodeID]
	if conn == nil || conn.LastHeartbeatData == nil {
		return
	}
	data := conn.LastHeartbeatData
	found := false
	filtered := make([]string, 0, len(data.RunningServers))
	for _, id := range data.RunningServers {
		if id == serverID {
			found = true
			continue
		}
		filtered = append(filtered, id)
	}
	if !found {
		return
	}
	next := *data
	next.RunningServers = filtered
	conn.LastHeartbeatData = &next
}

// AddServerToHeartbeat optimistically marks a server as running (next real
// beat replaces the list).
func (m *Manager) AddServerToHeartbeat(nodeID, serverID string) {
	defer m.relay.Announce()
	m.mu.Lock()
	defer m.mu.Unlock()
	conn := m.connections[nodeID]
	if conn == nil {
		return
	}
	if data := conn.LastHeartbeatData; data != nil {
		next := *data
		next.StartingServers = slices.DeleteFunc(slices.Clone(data.StartingServers), func(id string) bool { return id == serverID })
		if !slices.Contains(data.RunningServers, serverID) {
			next.RunningServers = append(append([]string{}, data.RunningServers...), serverID)
		}
		conn.LastHeartbeatData = &next
		return
	}
	conn.LastHeartbeatData = &heartbeats.Snapshot{
		NodeID:         nodeID,
		Timestamp:      time.Now(),
		RunningServers: []string{serverID},
	}
}

// SyncAllocatedResourcesFromServers ports syncAllocatedResourcesFromServers:
// recompute booked resources from live server rows (ERROR excluded).
// When a database pool is attached, acquires a FOR UPDATE row lock on
// node_resources inside a single transaction so concurrent server creates,
// updates, and deletes across replicas cannot drift allocated totals.
func (m *Manager) SyncAllocatedResourcesFromServers(ctx context.Context, nodeID, excludeServerID string) error {
	if m.txPool != nil {
		tx, err := m.txPool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "SELECT id FROM node_resources WHERE node_id = $1 FOR UPDATE", nodeID); err != nil {
			return err
		}
		qtx := m.q.WithTx(tx)
		sums, err := qtx.SumServerResourcesForNode(ctx, db.SumServerResourcesForNodeParams{
			NodeID:          nodeID,
			ExcludeServerID: excludeServerID,
		})
		if err != nil {
			return err
		}
		if err := qtx.UpdateNodeAllocatedResources(ctx, db.UpdateNodeAllocatedResourcesParams{
			NodeID:            nodeID,
			AllocatedCpuCores: sums.Cores,
			AllocatedMemoryMb: int32(sums.Memory),
			AllocatedDiskMb:   sums.Disk,
		}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	sums, err := m.q.SumServerResourcesForNode(ctx, db.SumServerResourcesForNodeParams{
		NodeID:          nodeID,
		ExcludeServerID: excludeServerID,
	})
	if err != nil {
		return err
	}
	return m.q.UpdateNodeAllocatedResources(ctx, db.UpdateNodeAllocatedResourcesParams{
		NodeID:            nodeID,
		AllocatedCpuCores: sums.Cores,
		AllocatedMemoryMb: int32(sums.Memory),
		AllocatedDiskMb:   sums.Disk,
	})
}

// request sends a control request to the node, directly or through the panel
// that holds its session.
func (m *Manager) request(ctx context.Context, nodeID string, build controls.Builder, timeout time.Duration) sessionregistry.Result {
	if _, ok := m.peerNode(nodeID); !ok {
		return m.registry.Request(ctx, nodeID, build, timeout)
	}
	// The other panel sets its own correlation ID.
	return m.relay.Control(ctx, nodeID, build(""), timeout)
}

// RequestNodeControl ports requestNodeControl. Returns nil on "not connected"
// and transient failures ("Node not connected" / "Request timed out"), and a
// Result otherwise.
func (m *Manager) RequestNodeControl(ctx context.Context, nodeID string, build controls.Builder, timeout time.Duration, quiet bool) *Result {
	safeNodeID := sanitizeDrainLog(nodeID)
	if !m.IsNodeConnected(nodeID) {
		if !quiet {
			m.log.Error(fmt.Sprintf("No connection to node %s", safeNodeID))
		}
		return nil
	}
	if timeout <= 0 {
		timeout = m.controlTimeout
	}

	result := m.request(ctx, nodeID, build, timeout)

	if !result.Success {
		transient := result.Error == "Node not connected" || result.Error == "Request timed out"
		if transient {
			safeErr := sanitizeDrainLog(result.Error)
			if quiet {
				m.log.Debug(fmt.Sprintf("Node control failed for node %s: %s", safeNodeID, safeErr))
			} else {
				m.log.Error(fmt.Sprintf("Failed to send control request to node %s: %s", safeNodeID, safeErr))
			}
			return nil
		}
		errMsg := result.Error
		if errMsg == "" {
			errMsg = "Request failed"
		}
		return &Result{Success: false, Error: errMsg}
	}

	return &Result{Success: true, Error: result.Error, Data: result.Data}
}

// SendConsoleCommand ports sendConsoleCommand (fire with 5s timeout).
func (m *Manager) SendConsoleCommand(ctx context.Context, nodeID, serverID, command string) bool {
	if !m.IsNodeConnected(nodeID) {
		m.log.Error(fmt.Sprintf("No connection to node %s", nodeID))
		return false
	}
	res := m.request(ctx, nodeID, controls.ConsoleCommandFromPayload(serverID, command, ""), 5*time.Second)
	return res.Success
}

// PushConfigUpdate ports pushConfigUpdate.
func (m *Manager) PushConfigUpdate(ctx context.Context, nodeID string, configJSON []byte) bool {
	cfg, err := controls.NodeRemoteConfigFromJSON(configJSON)
	if err != nil {
		m.log.Error("Invalid node remote config payload", "nodeId", nodeID, "error", err)
		return false
	}
	result := m.RequestNodeControl(ctx, nodeID, controls.UpdateConfig(cfg), 0, false)
	return result != nil && result.Success
}

// RevokeConnection ports revokeConnection: best-effort auth_revoked control,
// then close the stream so the session cleanup runs generation-safe.
func (m *Manager) RevokeConnection(nodeID, reason string) {
	m.RevokeLocalNode(nodeID, reason)
	if err := m.relay.Revoke(context.Background(), nodeID, reason); err != nil {
		m.log.Warn("Failed to close the node's session on another panel", "nodeId", sanitizeDrainLog(nodeID), "error", sanitizeDrainLog(err.Error()))
	}
}

// RevokeLocalNode closes the node's session if this panel holds it.
func (m *Manager) RevokeLocalNode(nodeID, reason string) {
	session := m.registry.Get(nodeID)
	if session == nil {
		m.UnregisterNode(nodeID, nil)
		return
	}
	_ = session.SendControl(controls.AuthRevoked(reason))
	if session.Close != nil {
		session.Close()
	}
}
