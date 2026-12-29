// reconciliation.go ports backend/services/reconciliation.ts's
// startReconciliationLoop. Most of that TS loop's body is already handled
// elsewhere in Go, on tighter feedback loops than the TS 30-minute poll:
//
//   - reconcileStaleSessions (force nodes with a stale heartbeat offline) is
//     done every heartbeat tick by nodes.Manager's own heartbeat sweep
//     (MaxMissedHeartbeats, see nodes/manager.go).
//   - sweepConnectedNodeOrphans (kill daemon-reported processes with no DB
//     row) runs debounced on every heartbeat via servers.Events'
//     scheduleOrphanSweep instead of waiting up to 30 minutes.
//
// Template orphan reconciliation runs here (phase 6a). Group ephemeral
// server purge stays phase 6b.
package loops

import (
	"context"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
)

// ReconciliationInterval matches TS's default intervalMs (30 minutes).
const ReconciliationInterval = 30 * time.Minute

// DefaultStartupReconnectGrace prevents offline-node ephemeral group server
// purging from firing immediately after panel boot before daemons have had a
// chance to reconnect and report their running JVMs.
const DefaultStartupReconnectGrace = 60 * time.Second

const templateReconcileMaxHeartbeatAge = 90 * time.Second

// Reconciliation ports the reconciliation.ts module's remaining
// (unported-domain) responsibilities.
type Reconciliation struct {
	nodes        *nodes.Manager
	templates    *templates.Service
	groups       *groups.Service
	groupLife    *groups.NodeLifecycle
	leader       *ha.Manager
	log          *slog.Logger
	startedAt    time.Time
	startupGrace time.Duration
	now          func() time.Time
}

func NewReconciliation(nodeManager *nodes.Manager, templatesSvc *templates.Service, groupsSvc *groups.Service, groupLife *groups.NodeLifecycle) *Reconciliation {
	now := time.Now
	return &Reconciliation{
		nodes:        nodeManager,
		templates:    templatesSvc,
		groups:       groupsSvc,
		groupLife:    groupLife,
		log:          applog.With("node"),
		startedAt:    now(),
		startupGrace: DefaultStartupReconnectGrace,
		now:          now,
	}
}

// SetLeader attaches an optional HA distributed leader manager.
func (r *Reconciliation) SetLeader(leader *ha.Manager) {
	if r != nil {
		r.leader = leader
	}
}

// SetStartupGrace overrides the startup reconnect grace window (primarily for tests).
func (r *Reconciliation) SetStartupGrace(grace time.Duration) {
	if r != nil {
		r.startupGrace = grace
	}
}

// StartLoop ports startReconciliationLoop.
func (r *Reconciliation) StartLoop(ctx context.Context) {
	r.startedAt = r.now()
	Start(ctx, ReconciliationInterval, r.tick)
	r.log.Info("Starting reconciliation loop",
		"source", "node",
		"intervalMs", ReconciliationInterval.Milliseconds(),
		"startupGraceMs", r.startupGrace.Milliseconds(),
	)
}

func (r *Reconciliation) withinStartupGrace() bool {
	if r.startupGrace <= 0 {
		return false
	}
	nowFn := r.now
	if nowFn == nil {
		nowFn = time.Now
	}
	return nowFn().Sub(r.startedAt) < r.startupGrace
}

// tick ports reconcileAllNodes, minus the pieces already covered elsewhere
// (see package doc comment above).
func (r *Reconciliation) tick(ctx context.Context) {
	defer recoverPanic(r.log, "reconciliation")
	leaseCtx, releaseLease, ok := r.leader.AcquireOrHoldContext(ctx, ha.LockReconciliation, ha.TTLReconciliation)
	if !ok {
		return
	}
	defer releaseLease()

	connected := r.nodes.ConnectedNodeIDs()

	// Ephemeral GROUP server purge on offline nodes (phase 6b).
	// Use cluster-wide liveness (local sessions + recent DB heartbeats) so a
	// panel replica never purges live ephemeral servers on nodes connected to
	// a peer panel replica. Fail closed on DB errors.
	if r.groups != nil {
		if r.withinStartupGrace() {
			r.log.Info("Skipping offline ephemeral group purge during startup reconnect grace period",
				"source", "node",
				"connectedNodes", len(connected),
			)
		} else {
			clusterOnline, err := r.nodes.ClusterConnectedNodeIDs(leaseCtx)
			if err != nil {
				r.log.Warn("Skipping offline ephemeral group purge: failed to resolve cluster-wide online nodes",
					"source", "node", "error", err)
			} else {
				result, err := r.groups.PurgeEphemeralGroupServersOnOfflineNodes(leaseCtx, clusterOnline, r.groupLife)
				if err != nil {
					r.log.Warn("Reconciliation group purge failed", "source", "node", "error", err)
				} else if result.Failed > 0 {
					r.log.Warn("Reconciliation group purge had failures",
						"source", "node",
						"purged", result.Purged,
						"failed", result.Failed,
						"nodeIds", result.NodeIDs,
						"failedServerIds", result.FailedServerIDs,
					)
				}
			}
		}
	}

	if r.groups != nil && r.templates != nil {
		r.groups.SaveDeployedVersions(leaseCtx)
	}

	if len(connected) == 0 || r.templates == nil {
		return
	}
	for _, nodeID := range connected {
		if leaseCtx.Err() != nil {
			return
		}
		conn := r.nodes.GetConnection(nodeID)
		if conn == nil {
			continue
		}
		if time.Since(conn.LastHeartbeat) > templateReconcileMaxHeartbeatAge {
			continue
		}
		r.templates.ReconcileNodeTemplates(leaseCtx, nodeID)
	}
}
