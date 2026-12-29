package groups

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// fullRolloutJobGrace covers the moment between storing a full rollout and queueing its job.
const fullRolloutJobGrace = time.Minute

func scalerRowOf(row db.GetServerGroupByIDRow) db.ListServerGroupsForScalerRow {
	return db.ListServerGroupsForScalerRow{
		ID: row.ID, Name: row.Name, Type: row.Type, Status: row.Status,
		TemplateID: row.TemplateID, TemplateDeploy: row.TemplateDeploy,
		Scaling: row.Scaling, ServerConfig: row.ServerConfig, NodeSelector: row.NodeSelector,
		OwnerID: row.OwnerID,
	}
}

// refillAfterCancel returns how many servers the group should have again once a
// rollout is cancelled, or the refill it already waits for.
func (s *Service) refillAfterCancel(ctx context.Context, groupID string, pending *GroupRefill, cancelled GroupTemplateRolloutActive) *GroupRefill {
	if cancelled.Mode == "full" {
		if cancelled.ServersBefore == nil {
			return pending
		}
		return &GroupRefill{Servers: *cancelled.ServersBefore}
	}
	if cancelled.MissingServers == 0 {
		return pending
	}
	members, err := s.q.ListGroupServerSummaries(ctx, &groupID)
	if err != nil {
		return pending
	}
	staying := cancelled.MissingServers
	for _, srv := range members {
		if srv.ManagementType == db.ServerManagementTypeGROUP && srv.ID != cancelled.SurgeServerID && srv.ID != cancelled.DrainingServerID {
			staying++
		}
	}
	return &GroupRefill{Servers: staying}
}

// requestRefill asks the scaler to bring the group back to a number of servers.
func (s *Service) requestRefill(ctx context.Context, groupID string, wanted int) {
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rolloutRollbackTimeout)
	defer cancel()
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(saveCtx, groupID)
		if err == nil {
			deploy := ParseTemplateDeploy(row.TemplateDeploy)
			deploy.Refill = &GroupRefill{Servers: wanted}
			err = s.q.UpdateServerGroupTemplateDeploy(saveCtx, db.UpdateServerGroupTemplateDeployParams{
				ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
			})
		}
		if err != nil {
			s.log.Warn("Failed to store that a group is missing servers",
				"source", "groups", "groupId", groupID, "error", err)
		}
	})
}

// updateRefill stores the progress of a refill. A nil refill ends it.
func (s *Service) updateRefill(ctx context.Context, groupID string, refill *GroupRefill) error {
	var updateErr error
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if err != nil {
			updateErr = err
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.Refill == nil {
			return
		}
		deploy.Refill = refill
		updateErr = s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
			ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
		})
	})
	return updateErr
}

// refillGroup creates the servers an unfinished rollout has left missing, for groups
// that are not scaled automatically. What does not work now is tried on the next pass.
func (a *AutoScaler) refillGroup(ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, refill GroupRefill) {
	members, err := a.svc.q.ListGroupServerSummaries(ctx, &group.ID)
	if err != nil {
		return
	}
	paused := group.Status == db.GroupStatusPAUSED
	missing := refill.Servers - countGroupMembers(members)
	if (scaling.Enabled && !paused) || (paused && HasActiveCapacityDrain(group.Scaling)) {
		missing = 0
	}
	// Servers that were created and are gone again are not made up for a second time.
	missing = min(missing, refill.Servers-refill.Created)
	if missing <= 0 {
		_ = a.svc.updateRefill(ctx, group.ID, nil)
		return
	}
	for i := range missing {
		cfg, err := a.svc.resolveProvisionForTarget(ctx, group, nil)
		nodeID := ""
		if err == nil {
			nodeID, err = a.svc.nodes.SelectNode(ctx, int(cfg.Memory), nodeSelectorFromBytes(group.NodeSelector), cfg.Cores)
		}
		if err == nil && nodeID == "" {
			err = errNoNodeForRefill
		}
		if err == nil {
			name := fmt.Sprintf("%s-%s-%d", group.Name, strconv.FormatInt(a.now().UnixMilli(), 36), i+1)
			if _, svcErr := a.svc.createGroupServerAtRevision(ctx, group, nil, name, nodeID); svcErr != nil {
				err = svcErr
			}
		}
		if err != nil {
			a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
				At:      a.now().UTC().Format(time.RFC3339),
				Action:  "warning",
				Message: fmt.Sprintf("%d server(s) are missing after the rollout and cannot be created yet: %s", missing-i, err.Error()),
			})
			break
		}
		refill.Created++
		if a.svc.updateRefill(ctx, group.ID, &refill) != nil {
			return
		}
	}
	a.svc.publishUpdated(ctx, group.ID)
}

// endOrphanedFullRollout ends a full rollout whose job was cancelled or discarded
// without running again, because nothing else would.
func (a *AutoScaler) endOrphanedFullRollout(ctx context.Context, groupID string, rollout GroupTemplateRolloutActive) {
	started, err := time.Parse(time.RFC3339, rollout.StartedAt)
	if err != nil || a.now().Sub(started) < fullRolloutJobGrace || a.svc.fullRolloutQueued == nil {
		return
	}
	queued, err := a.svc.fullRolloutQueued(ctx, groupID)
	if err != nil {
		a.svc.log.Warn("Failed to look for the job of a full rollout",
			"source", "groups", "groupId", groupID, "error", err)
		return
	}
	if !queued {
		a.svc.log.Warn("Ending a full rollout whose job is gone", "source", "groups", "groupId", groupID)
		a.svc.AbandonFullRollout(ctx, groupID)
	}
}
