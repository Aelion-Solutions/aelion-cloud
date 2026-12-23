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
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
)

// ReconciliationInterval matches TS's default intervalMs (30 minutes).
const ReconciliationInterval = 30 * time.Minute

const templateReconcileMaxHeartbeatAge = 90 * time.Second

// Reconciliation ports the reconciliation.ts module's remaining
// (unported-domain) responsibilities.
type Reconciliation struct {
	nodes     *nodes.Manager
	templates *templates.Service
	groups    *groups.Service
	groupLife *groups.NodeLifecycle
	log       *slog.Logger
}

func NewReconciliation(nodeManager *nodes.Manager, templatesSvc *templates.Service, groupsSvc *groups.Service, groupLife *groups.NodeLifecycle) *Reconciliation {
	return &Reconciliation{nodes: nodeManager, templates: templatesSvc, groups: groupsSvc, groupLife: groupLife, log: applog.With("node")}
}

// StartLoop ports startReconciliationLoop.
func (r *Reconciliation) StartLoop(ctx context.Context) {
	Start(ctx, ReconciliationInterval, r.tick)
	r.log.Info("Starting reconciliation loop", "source", "node", "intervalMs", ReconciliationInterval.Milliseconds())
}

// tick ports reconcileAllNodes, minus the pieces already covered elsewhere
// (see package doc comment above).
func (r *Reconciliation) tick(ctx context.Context) {
	defer recoverPanic(r.log, "reconciliation")

	connected := r.nodes.ConnectedNodeIDs()

	// Ephemeral GROUP server purge on offline nodes (phase 6b).
	if r.groups != nil {
		result, err := r.groups.PurgeEphemeralGroupServersOnOfflineNodes(ctx, connected, r.groupLife)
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

	if len(connected) == 0 || r.templates == nil {
		return
	}
	for _, nodeID := range connected {
		conn := r.nodes.GetConnection(nodeID)
		if conn == nil {
			continue
		}
		if time.Since(conn.LastHeartbeat) > templateReconcileMaxHeartbeatAge {
			continue
		}
		r.templates.ReconcileNodeTemplates(ctx, nodeID)
	}
}
