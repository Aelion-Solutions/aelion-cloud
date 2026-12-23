// node_lifecycle.go ports backend/services/groups/node-lifecycle.ts.
package groups

import (
	"context"
	"log/slog"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
)

const ephemeralPurgeGrace = nodes.HeartbeatInterval * nodes.MaxMissedHeartbeats

// PurgeResult mirrors PurgeResult from TS.
type PurgeResult struct {
	Purged          int
	Failed          int
	NodeIDs         []string
	FailedServerIDs []string
}

// NodeLifecycle manages ephemeral GROUP server purge timers on node disconnect.
type NodeLifecycle struct {
	svc    *Service
	log    *slog.Logger
	mu     sync.Mutex
	timers map[string]*time.Timer
}

func NewNodeLifecycle(svc *Service) *NodeLifecycle {
	return &NodeLifecycle{svc: svc, log: applog.With("groups"), timers: make(map[string]*time.Timer)}
}

// ScheduleEphemeralPurge ports scheduleEphemeralPurge.
func (l *NodeLifecycle) ScheduleEphemeralPurge(nodeID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, ok := l.timers[nodeID]; ok {
		t.Stop()
	}
	l.timers[nodeID] = time.AfterFunc(ephemeralPurgeGrace, func() {
		l.mu.Lock()
		delete(l.timers, nodeID)
		l.mu.Unlock()
		result, err := l.svc.PurgeEphemeralGroupServersOnNode(context.Background(), nodeID)
		if err != nil {
			l.log.Warn("Ephemeral group server purge failed", "source", "groups", "nodeId", nodeID, "error", err)
			return
		}
		logPurgeResult(l.log, "Ephemeral group server purge after disconnect", result)
	})
}

// CancelEphemeralPurge ports cancelEphemeralPurge.
func (l *NodeLifecycle) CancelEphemeralPurge(nodeID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if t, ok := l.timers[nodeID]; ok {
		t.Stop()
		delete(l.timers, nodeID)
	}
}

// HasPendingPurge reports whether a purge timer is armed for nodeID.
func (l *NodeLifecycle) HasPendingPurge(nodeID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.timers[nodeID]
	return ok
}

// PurgeEphemeralGroupServersOnNode ports purgeEphemeralGroupServersOnNode.
func (s *Service) PurgeEphemeralGroupServersOnNode(ctx context.Context, nodeID string) (PurgeResult, error) {
	ids, err := s.q.ListGroupManagedServerIDsOnNode(ctx, nodeID)
	if err != nil {
		return PurgeResult{}, err
	}
	result := PurgeResult{NodeIDs: []string{nodeID}}
	for _, id := range ids {
		if err := s.servers.Delete(ctx, id, true); err != nil {
			s.log.Warn("Failed to purge ephemeral group server",
				"source", "groups", "nodeId", nodeID, "serverId", id, "error", err)
			result.Failed++
			result.FailedServerIDs = append(result.FailedServerIDs, id)
			continue
		}
		result.Purged++
	}
	if result.Purged > 0 || result.Failed > 0 {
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
	for _, nodeID := range offline {
		if lifecycle != nil && lifecycle.HasPendingPurge(nodeID) {
			continue
		}
		r, err := s.PurgeEphemeralGroupServersOnNode(ctx, nodeID)
		if err != nil {
			return aggregate, err
		}
		aggregate.Purged += r.Purged
		aggregate.Failed += r.Failed
		aggregate.NodeIDs = append(aggregate.NodeIDs, nodeID)
		aggregate.FailedServerIDs = append(aggregate.FailedServerIDs, r.FailedServerIDs...)
	}
	if aggregate.Purged > 0 || aggregate.Failed > 0 {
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
