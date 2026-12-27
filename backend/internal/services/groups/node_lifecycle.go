// node_lifecycle.go ports backend/services/groups/node-lifecycle.ts.
package groups

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
)

const (
	ephemeralPurgeGrace   = nodes.HeartbeatInterval * nodes.MaxMissedHeartbeats
	ephemeralPurgeTimeout = 60 * time.Second
)

// PurgeOptions configures offline ephemeral group server purging.
type PurgeOptions struct {
	Force bool
}

// PurgeResult mirrors PurgeResult from TS.
type PurgeResult struct {
	Purged          int
	Failed          int
	SkippedOccupied int
	NodeIDs         []string
	FailedServerIDs []string
}

// NodeLifecycle manages ephemeral GROUP server purge timers on node disconnect.
type NodeLifecycle struct {
	svc          *Service
	leader       *ha.Manager
	log          *slog.Logger
	purgeGrace   time.Duration
	bootGrace    time.Duration
	startedAt    time.Time
	nowFn        func() time.Time
	mu           sync.Mutex
	timers       map[string]*time.Timer
	offlineArmed map[string]struct{}
}

// SetLeader attaches an optional HA distributed leader manager.
func (l *NodeLifecycle) SetLeader(leader *ha.Manager) {
	if l != nil {
		l.leader = leader
	}
}

func NewNodeLifecycle(svc *Service) *NodeLifecycle {
	now := time.Now()
	return &NodeLifecycle{
		svc:          svc,
		log:          applog.With("groups"),
		purgeGrace:   ephemeralPurgeGrace,
		bootGrace:    ephemeralPurgeGrace,
		startedAt:    now,
		timers:       make(map[string]*time.Timer),
		offlineArmed: make(map[string]struct{}),
	}
}

func (l *NodeLifecycle) now() time.Time {
	if l.nowFn != nil {
		return l.nowFn()
	}
	return time.Now()
}

// IsWithinBootGrace reports whether the panel is still inside its startup
// reconnect grace window during which offline nodes must not be purged.
func (l *NodeLifecycle) IsWithinBootGrace() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	grace := l.bootGrace
	started := l.startedAt
	l.mu.Unlock()
	if grace <= 0 || started.IsZero() {
		return false
	}
	return l.now().Sub(started) < grace
}

// ScheduleEphemeralPurge ports scheduleEphemeralPurge.
func (l *NodeLifecycle) ScheduleEphemeralPurge(nodeID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.scheduleEphemeralPurgeLocked(nodeID)
}

func (l *NodeLifecycle) scheduleEphemeralPurgeLocked(nodeID string) {
	if l.timers == nil {
		l.timers = make(map[string]*time.Timer)
	}
	if l.offlineArmed == nil {
		l.offlineArmed = make(map[string]struct{})
	}
	if t, ok := l.timers[nodeID]; ok {
		t.Stop()
	}
	l.offlineArmed[nodeID] = struct{}{}
	grace := l.purgeGrace
	if grace <= 0 {
		grace = ephemeralPurgeGrace
	}
	var timer *time.Timer
	timer = time.AfterFunc(grace, func() {
		l.mu.Lock()
		if l.timers[nodeID] != timer {
			l.mu.Unlock()
			return
		}
		delete(l.timers, nodeID)
		l.mu.Unlock()

		if l.leader != nil && l.leader.Enabled() && !l.leader.IsLeader(ha.LockReconciliation) {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), ephemeralPurgeTimeout)
		defer cancel()
		result, err := l.svc.PurgeEphemeralGroupServersOnNode(ctx, nodeID)
		if err != nil {
			l.log.Warn("Ephemeral group server purge failed", "source", "groups", "nodeId", nodeID, "error", err)
			return
		}
		logPurgeResult(l.log, "Ephemeral group server purge after disconnect", result)
	})
	l.timers[nodeID] = timer
}

// CancelEphemeralPurge ports cancelEphemeralPurge.
func (l *NodeLifecycle) CancelEphemeralPurge(nodeID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, ok := l.timers[nodeID]; ok {
		t.Stop()
		delete(l.timers, nodeID)
	}
	delete(l.offlineArmed, nodeID)
}

// HasPendingPurge reports whether a purge timer is armed for nodeID.
func (l *NodeLifecycle) HasPendingPurge(nodeID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.timers[nodeID]
	return ok
}

// EnsureGraceArmed guarantees an offline node receives a full disconnect grace
// window before any reconciliation purge may delete its ephemeral servers.
// Returns true if the node is currently protected by an active/newly-armed timer.
func (l *NodeLifecycle) EnsureGraceArmed(nodeID string) bool {
	if l == nil || nodeID == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, pending := l.timers[nodeID]; pending {
		return true
	}
	if _, alreadyArmed := l.offlineArmed[nodeID]; !alreadyArmed {
		l.scheduleEphemeralPurgeLocked(nodeID)
		return true
	}
	return false
}

// PurgeEphemeralGroupServersOnNode purges unoccupied ephemeral GROUP servers on
// an offline node while guarding against active players and node reconnection.
func (s *Service) PurgeEphemeralGroupServersOnNode(ctx context.Context, nodeID string) (PurgeResult, error) {
	return s.PurgeEphemeralGroupServersOnNodeWithOptions(ctx, nodeID, PurgeOptions{})
}

// PurgeEphemeralGroupServersOnNodeWithOptions purges ephemeral GROUP servers on
// an offline node under a per-node serialization lock, re-checking node
// connectivity before each delete and requiring CurrentPlayers == 0 unless
// opts.Force is true.
func (s *Service) PurgeEphemeralGroupServersOnNodeWithOptions(ctx context.Context, nodeID string, opts PurgeOptions) (PurgeResult, error) {
	var (
		result PurgeResult
		retErr error
	)
	s.withNodePurgeLock(nodeID, func() {
		result, retErr = s.purgeEphemeralGroupServersOnNodeLocked(ctx, nodeID, opts)
	})
	return result, retErr
}

func (s *Service) purgeEphemeralGroupServersOnNodeLocked(ctx context.Context, nodeID string, opts PurgeOptions) (PurgeResult, error) {
	safeNodeID := strings.ReplaceAll(strings.ReplaceAll(nodeID, "\r", ""), "\n", "")
	if s.nodes != nil {
		online, err := s.nodes.IsNodeConnectedClusterWide(ctx, nodeID)
		if err != nil {
			s.log.Warn("Skipping ephemeral group server purge: failed to verify cluster-wide node liveness",
				"source", "groups", "nodeId", safeNodeID, "error", err)
			return PurgeResult{NodeIDs: []string{nodeID}}, err
		}
		if online {
			s.log.Info("Skipping ephemeral group server purge: node is connected",
				"source", "groups", "nodeId", safeNodeID)
			return PurgeResult{NodeIDs: []string{nodeID}}, nil
		}
	}
	ids, err := s.q.ListGroupManagedServerIDsOnNode(ctx, nodeID)
	if err != nil {
		return PurgeResult{}, err
	}
	result := PurgeResult{NodeIDs: []string{nodeID}}
	for _, id := range ids {
		// Re-check cluster-wide connectivity before every delete so a mid-loop
		// reconnect (even to a peer HA replica) immediately aborts purging.
		if s.nodes != nil {
			online, err := s.nodes.IsNodeConnectedClusterWide(ctx, nodeID)
			if err != nil {
				s.log.Warn("Aborting ephemeral group server purge: failed to verify cluster-wide node liveness",
					"source", "groups", "nodeId", safeNodeID, "purgedSoFar", result.Purged, "error", err)
				return result, err
			}
			if online {
				s.log.Info("Aborting ephemeral group server purge: node reconnected mid-purge",
					"source", "groups", "nodeId", safeNodeID, "purgedSoFar", result.Purged)
				break
			}
		}
		if !opts.Force {
			if srv, lookupErr := s.q.GetServerByID(ctx, id); lookupErr == nil && srv.CurrentPlayers > 0 {
				s.log.Info("Skipping ephemeral group server purge: active players present",
					"source", "groups", "nodeId", safeNodeID, "serverId", id, "currentPlayers", srv.CurrentPlayers)
				result.SkippedOccupied++
				continue
			}
		}
		if err := s.servers.Delete(ctx, id, true); err != nil {
			s.log.Warn("Failed to purge ephemeral group server",
				"source", "groups", "nodeId", safeNodeID, "serverId", id, "error", err)
			result.Failed++
			result.FailedServerIDs = append(result.FailedServerIDs, id)
			continue
		}
		result.Purged++
	}
	if result.Purged > 0 || result.Failed > 0 || result.SkippedOccupied > 0 {
		logPurgeResult(s.log, "Purged ephemeral group servers on node", result)
	}
	return result, nil
}

// PurgeEphemeralGroupServersOnOfflineNodes ports purgeEphemeralGroupServersOnOfflineNodes.
func (s *Service) PurgeEphemeralGroupServersOnOfflineNodes(ctx context.Context, connected []string, lifecycle *NodeLifecycle) (PurgeResult, error) {
	aggregate := PurgeResult{}
	offline, err := s.q.ListDistinctOfflineGroupNodeIDs(ctx, connected)
	if err != nil {
		return aggregate, err
	}
	if lifecycle != nil && lifecycle.IsWithinBootGrace() {
		for _, nodeID := range offline {
			lifecycle.EnsureGraceArmed(nodeID)
		}
		if len(offline) > 0 {
			s.log.Info("Deferring offline ephemeral group server purge during panel startup grace window",
				"source", "groups", "offlineNodes", len(offline))
		}
		return aggregate, nil
	}
	for _, nodeID := range offline {
		if lifecycle != nil && (lifecycle.HasPendingPurge(nodeID) || lifecycle.EnsureGraceArmed(nodeID)) {
			continue
		}
		r, err := s.PurgeEphemeralGroupServersOnNode(ctx, nodeID)
		if err != nil {
			return aggregate, err
		}
		aggregate.Purged += r.Purged
		aggregate.Failed += r.Failed
		aggregate.SkippedOccupied += r.SkippedOccupied
		aggregate.NodeIDs = append(aggregate.NodeIDs, nodeID)
		aggregate.FailedServerIDs = append(aggregate.FailedServerIDs, r.FailedServerIDs...)
	}
	if aggregate.Purged > 0 || aggregate.Failed > 0 || aggregate.SkippedOccupied > 0 {
		logPurgeResult(s.log, "Purged ephemeral group servers on offline nodes", aggregate)
	}
	return aggregate, nil
}

func logPurgeResult(log *slog.Logger, msg string, result PurgeResult) {
	if result.Failed > 0 {
		log.Warn(msg,
			"source", "groups",
			"purged", result.Purged,
			"failed", result.Failed,
			"nodeIds", result.NodeIDs,
			"failedServerIds", result.FailedServerIDs,
		)
		return
	}
	log.Info(msg, "source", "groups", "purged", result.Purged, "nodeIds", result.NodeIDs)
}
