// recovery.go ports backend/services/servers/provisioning-recovery.ts:
// a periodic sweep that marks servers stuck in PROVISIONING past a stale
// threshold as ERROR, releases their booked node resources, and fails any
// in-flight jobs.tracking SERVER_DEPLOY row for the recovered server.
package servers

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// serverResourceType matches the TS `resourceType: 'server'` tag used on
// SERVER_DEPLOY tracking rows.
const serverResourceType = "server"

// DefaultStaleProvisioningMinutes ports DEFAULT_STALE_MINUTES.
const DefaultStaleProvisioningMinutes = 5

// ProvisioningRecoveryInterval ports the 60_000ms default intervalMs.
const ProvisioningRecoveryInterval = 60 * time.Second

// ProvisioningRecovery runs the stale-provisioning sweep.
type ProvisioningRecovery struct {
	q            *db.Queries
	nodes        *nodes.Manager
	leader       *ha.Manager
	staleMinutes int
	log          *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (r *ProvisioningRecovery) SetLeader(leader *ha.Manager) {
	if r != nil {
		r.leader = leader
	}
}

func NewProvisioningRecovery(q *db.Queries, nodeManager *nodes.Manager, staleMinutes int) *ProvisioningRecovery {
	if staleMinutes <= 0 {
		staleMinutes = DefaultStaleProvisioningMinutes
	}
	return &ProvisioningRecovery{q: q, nodes: nodeManager, staleMinutes: staleMinutes, log: applog.With("server")}
}

// recoverStaleProvisioningServers ports recoverStaleProvisioningServers.
func (r *ProvisioningRecovery) recoverStaleProvisioningServers(ctx context.Context) int {
	leaseCtx, releaseLease, ok := r.leader.AcquireOrHoldContext(ctx, ha.LockProvisioningRecovery, ha.TTLProvisioningRecovery)
	if !ok {
		return 0
	}
	defer releaseLease()
	ctx = leaseCtx

	cutoff := time.Now().Add(-time.Duration(r.staleMinutes) * time.Minute)

	stale, err := r.q.ListStaleProvisioningServers(ctx, cutoff)
	if err != nil {
		r.log.Error("Failed to list stale provisioning servers", "source", "server", "error", err)
		return 0
	}

	recovered := 0
	for _, server := range stale {
		nodeID, err := r.q.MarkServerErrorIfProvisioning(ctx, server.ID)
		if err != nil {
			// NotFound / no-longer-PROVISIONING (race with a real completion) is
			// expected and silently skipped, matching the TS `if (!server ...) return;`.
			continue
		}
		if err := r.nodes.SyncAllocatedResourcesFromServers(ctx, nodeID, server.ID); err != nil {
			r.log.Error("Failed to recover stale provisioning server:", "source", "server", "serverId", server.ID, "nodeId", nodeID, "staleMinutes", r.staleMinutes, "error", err)
			continue
		}

		deployFailError := fmt.Sprintf("[PROVISION_STALE] Provisioning exceeded %d minute(s) and was auto-recovered", r.staleMinutes)
		resourceID := server.ID
		resourceType := serverResourceType
		if _, err := r.q.FailTrackingJobsByResource(ctx, db.FailTrackingJobsByResourceParams{
			Type:         db.JobTypeSERVERDEPLOY,
			ResourceType: &resourceType,
			ResourceID:   &resourceID,
			Error:        &deployFailError,
		}); err != nil {
			r.log.Error("Failed to fail in-flight deploy tracking job", "source", "server", "serverId", server.ID, "error", err)
		}

		recovered++
	}

	if recovered > 0 {
		r.log.Warn("Recovered stale provisioning servers", "source", "server", "staleMinutes", r.staleMinutes, "recoveredCount", recovered)
	}
	return recovered
}

// StartLoop ports startProvisioningRecoveryLoop: runs once immediately, then
// every ProvisioningRecoveryInterval inside a single goroutine so initial and
// periodic sweeps never overlap.
func (r *ProvisioningRecovery) StartLoop(ctx context.Context) {
	go func() {
		if ctx.Err() != nil {
			return
		}
		r.recoverStaleProvisioningServers(ctx)
		if ctx.Err() != nil {
			return
		}
		ticker := time.NewTicker(ProvisioningRecoveryInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				r.recoverStaleProvisioningServers(ctx)
			}
		}
	}()

	r.log.Info("Provisioning recovery loop started", "source", "server", "intervalMs", ProvisioningRecoveryInterval.Milliseconds(), "staleMinutes", r.staleMinutes)
}
