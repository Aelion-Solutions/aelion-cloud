package nodes

import (
	"context"
	"fmt"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// DefaultRotationGraceDays ports DEFAULT_ROTATION_GRACE_DAYS.
const DefaultRotationGraceDays = 7

// DefaultEnforcementInterval ports the 5-minute default loop interval.
const DefaultEnforcementInterval = 5 * time.Minute

// enforceKeyRotationOverdue ports enforceNodeKeyRotationOverdue: revokes node
// registrations that remain overdue for key rotation past the grace window.
func (s *Service) enforceKeyRotationOverdue(ctx context.Context) int {
	leaseCtx, releaseLease, ok := s.leader.AcquireOrHoldContext(ctx, ha.LockNodeSecurityEnforcer, ha.TTLNodeSecurityEnforcer)
	if !ok {
		return 0
	}
	defer releaseLease()
	ctx = leaseCtx

	enforcementEnabled := s.settings.GetBool(ctx, "node.enforceKeyRotation", true)
	if !enforcementEnabled {
		return 0
	}

	graceDays := s.settings.GetNumber(ctx, "node.keyRotationGraceDays", DefaultRotationGraceDays)
	if graceDays < 0 {
		graceDays = 0
	}
	cutoff := time.Now().Add(-time.Duration(graceDays) * 24 * time.Hour)

	overdue, err := s.q.ListOverdueNodeSecurity(ctx, &cutoff)
	if err != nil {
		s.log.Error("Failed to enforce node key rotation", "source", "system", "error", err)
		return 0
	}
	if len(overdue) == 0 {
		return 0
	}

	revoked := 0
	for _, row := range overdue {
		if s.manager.GetConnection(row.NodeID) != nil {
			s.manager.RevokeConnection(row.NodeID, "Key rotation overdue beyond grace window")
		}

		tx, err := s.st.Pool.Begin(ctx)
		if err != nil {
			s.log.Error("Failed to enforce node key rotation", "source", "system", "error", err)
			continue
		}
		qtx := s.q.WithTx(tx)
		if err := qtx.RevokeNodeSecurity(ctx, row.NodeID); err != nil {
			_ = tx.Rollback(ctx)
			s.log.Error("Failed to enforce node key rotation", "source", "system", "error", err)
			continue
		}
		if err := qtx.UpdateNodeStatus(ctx, db.UpdateNodeStatusParams{ID: row.NodeID, Status: nil}); err != nil {
			_ = tx.Rollback(ctx)
			s.log.Error("Failed to enforce node key rotation", "source", "system", "error", err)
			continue
		}
		if err := tx.Commit(ctx); err != nil {
			s.log.Error("Failed to enforce node key rotation", "source", "system", "error", err)
			continue
		}
		revoked++

		details := map[string]any{
			"nodeName":  row.NodeName,
			"graceDays": graceDays,
		}
		if row.KeyRotationDue != nil {
			details["keyRotationDue"] = common.ISO(*row.KeyRotationDue)
		}
		s.audit.Log(audit.Entry{
			UserID:     "system",
			Username:   "system",
			Action:     "revoke_overdue_key",
			Resource:   "nodes",
			ResourceID: row.NodeID,
			Details:    details,
		})

		s.log.Warn(fmt.Sprintf("Node key revoked due to overdue rotation: %s (%s)", row.NodeName, row.NodeID),
			"source", "node", "nodeId", row.NodeID)
	}

	return revoked
}

// StartSecurityEnforcementLoop ports startNodeSecurityEnforcementLoop: runs
// once immediately, then on a ticker until ctx ends.
func (s *Service) StartSecurityEnforcementLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultEnforcementInterval
	}
	go func() {
		s.enforceKeyRotationOverdue(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				s.log.Info("Node security enforcement loop stopped", "source", "system")
				return
			case <-ticker.C:
				s.enforceKeyRotationOverdue(ctx)
			}
		}
	}()
	s.log.Info("Node security enforcement loop started", "source", "system", "intervalMs", interval.Milliseconds())
}
