package groups

import (
	"context"
	"time"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// StartCapacityDrain ports startCapacityDrain.
func (s *Service) StartCapacityDrain(ctx context.Context, id string, kickMessage *string) (Data, *common.ServiceError) {
	row, err := s.q.GetServerGroupForDrain(ctx, id)
	if err != nil {
		return Data{}, common.Err("Group not found", "NOT_FOUND")
	}
	if mappers.GroupStatusFromDb(string(row.Status)) != types.GroupStatus_GROUP_STATUS_PAUSED {
		return Data{}, common.Err("Pause scaling before draining capacity", "GROUP_NOT_PAUSED")
	}
	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	if deploy.Rollout != nil && deploy.Rollout.Mode != "" {
		return Data{}, common.Err("Cannot drain capacity while a template rollout is in progress", "ROLLOUT_IN_PROGRESS")
	}
	scaling := parseScalingJSON(row.Scaling)
	if ParseCapacityDrainFromScaling(&scaling) != nil {
		data, loadErr := s.loadGroupData(ctx, id)
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return data, nil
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
		return Data{}, common.Err("Failed to start capacity drain", "UPDATE_ERROR")
	}
	s.publishUpdated(ctx, id)
	data, loadErr := s.loadGroupData(ctx, id)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to start capacity drain", "UPDATE_ERROR")
	}
	return data, nil
}

// CancelCapacityDrain ports cancelCapacityDrain.
func (s *Service) CancelCapacityDrain(ctx context.Context, id string) (Data, *common.ServiceError) {
	row, err := s.q.GetServerGroupForDrain(ctx, id)
	if err != nil {
		return Data{}, common.Err("Group not found", "NOT_FOUND")
	}
	scaling := parseScalingJSON(row.Scaling)
	if ParseCapacityDrainFromScaling(&scaling) == nil {
		data, loadErr := s.loadGroupData(ctx, id)
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return data, nil
	}
	scaling.CapacityDrain = nil
	cancelledAt := time.Now().UTC().Format(time.RFC3339)
	scaling.LastScaleEvent = &GroupScaleEvent{At: cancelledAt, Action: "hold", Message: "Capacity drain cancelled"}
	if err := s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: id, Scaling: marshalScaling(scaling),
	}); err != nil {
		return Data{}, common.Err("Failed to cancel capacity drain", "UPDATE_ERROR")
	}
	s.publishUpdated(ctx, id)
	data, loadErr := s.loadGroupData(ctx, id)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to cancel capacity drain", "UPDATE_ERROR")
	}
	return data, nil
}
func (s *Service) ClearCapacityDrain(ctx context.Context, groupID, startedAt string, event GroupScaleEvent) bool {
	raw, err := s.q.GetServerGroupScaling(ctx, groupID)
	if err != nil {
		return false
	}
	scaling := parseScalingJSON(raw)
	drain := ParseCapacityDrainFromScaling(&scaling)
	if drain == nil || drain.StartedAt != startedAt {
		return false
	}
	scaling.CapacityDrain = nil
	scaling.LastScaleEvent = &event
	_ = s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: groupID, Scaling: marshalScaling(scaling),
	})
	return true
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
