package groups

import (
	"context"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func (s *Service) reloadDrainGroup(ctx context.Context, id, errMsg string) (Data, *common.ServiceError) {
	data, loadErr := s.loadGroupData(ctx, id)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		if errMsg != "" {
			return Data{}, common.Err(errMsg, "UPDATE_ERROR")
		}
	}
	return data, nil
}

// StartCapacityDrain ports startCapacityDrain.
func (s *Service) StartCapacityDrain(ctx context.Context, id string, kickMessage *string) (Data, *common.ServiceError) {
	var (
		alreadyDraining bool
		svcErr          *common.ServiceError
	)
	s.withGroupScalingLock(id, func() {
		alreadyDraining, svcErr = s.startCapacityDrainLocked(ctx, id, kickMessage)
	})
	if svcErr != nil {
		return Data{}, svcErr
	}
	if alreadyDraining {
		return s.reloadDrainGroup(ctx, id, "")
	}
	s.publishUpdated(ctx, id)
	return s.reloadDrainGroup(ctx, id, "Failed to start capacity drain")
}

func (s *Service) startCapacityDrainLocked(ctx context.Context, id string, kickMessage *string) (bool, *common.ServiceError) {
	row, err := s.q.GetServerGroupForDrain(ctx, id)
	if err != nil {
		return false, common.Err("Group not found", "NOT_FOUND")
	}
	if mappers.GroupStatusFromDb(string(row.Status)) != types.GroupStatus_GROUP_STATUS_PAUSED {
		return false, common.Err("Pause scaling before draining capacity", "GROUP_NOT_PAUSED")
	}
	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	if deploy.Rollout != nil && deploy.Rollout.Mode != "" {
		return false, common.Err("Cannot drain capacity while a template rollout is in progress", "ROLLOUT_IN_PROGRESS")
	}
	scaling := parseScalingJSON(row.Scaling)
	if ParseCapacityDrainFromScaling(&scaling) != nil {
		return true, nil
	}
	startedAt := time.Now().UTC().Format(time.RFC3339)
	var kick *string
	if kickMessage != nil && *kickMessage != "" {
		k := *kickMessage
		kick = &k
	}
	scaling.CapacityDrain = &CapacityDrainState{StartedAt: startedAt, KickMessage: kick}
	scaling.LastScaleEvent = &GroupScaleEvent{
		At: startedAt, Action: "hold",
		Message: "Capacity drain started - evacuating players from ephemeral group servers",
	}
	if err := s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: id, Scaling: marshalScaling(scaling),
	}); err != nil {
		return false, common.Err("Failed to start capacity drain", "UPDATE_ERROR")
	}
	return false, nil
}

// CancelCapacityDrain ports cancelCapacityDrain.
func (s *Service) CancelCapacityDrain(ctx context.Context, id string) (Data, *common.ServiceError) {
	var (
		notDraining bool
		svcErr      *common.ServiceError
	)
	s.withGroupScalingLock(id, func() {
		notDraining, svcErr = s.cancelCapacityDrainLocked(ctx, id)
	})
	if svcErr != nil {
		return Data{}, svcErr
	}
	if notDraining {
		return s.reloadDrainGroup(ctx, id, "")
	}
	s.publishUpdated(ctx, id)
	return s.reloadDrainGroup(ctx, id, "Failed to cancel capacity drain")
}

func (s *Service) cancelCapacityDrainLocked(ctx context.Context, id string) (bool, *common.ServiceError) {
	row, err := s.q.GetServerGroupForDrain(ctx, id)
	if err != nil {
		return false, common.Err("Group not found", "NOT_FOUND")
	}
	scaling := parseScalingJSON(row.Scaling)
	if ParseCapacityDrainFromScaling(&scaling) == nil {
		return true, nil
	}
	scaling.CapacityDrain = nil
	cancelledAt := time.Now().UTC().Format(time.RFC3339)
	scaling.LastScaleEvent = &GroupScaleEvent{At: cancelledAt, Action: "hold", Message: "Capacity drain cancelled"}
	if err := s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: id, Scaling: marshalScaling(scaling),
	}); err != nil {
		return false, common.Err("Failed to cancel capacity drain", "UPDATE_ERROR")
	}
	return false, nil
}

func (s *Service) ClearCapacityDrain(ctx context.Context, groupID, startedAt string, event GroupScaleEvent) bool {
	cleared := false
	s.withGroupScalingLock(groupID, func() {
		raw, err := s.q.GetServerGroupScaling(ctx, groupID)
		if err != nil {
			return
		}
		scaling := parseScalingJSON(raw)
		drain := ParseCapacityDrainFromScaling(&scaling)
		if drain == nil || drain.StartedAt != startedAt {
			return
		}
		scaling.CapacityDrain = nil
		scaling.LastScaleEvent = &event
		_ = s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
			ID: groupID, Scaling: marshalScaling(scaling),
		})
		cleared = true
	})
	return cleared
}

// IsCapacityDrainStillActive reports whether the drain session is still active.
func (s *Service) IsCapacityDrainStillActive(ctx context.Context, groupID, startedAt string) bool {
	raw, err := s.q.GetServerGroupScaling(ctx, groupID)
	if err != nil {
		return false
	}
	scaling := parseScalingJSON(raw)
	drain := ParseCapacityDrainFromScaling(&scaling)
	return drain != nil && drain.StartedAt == startedAt
}
