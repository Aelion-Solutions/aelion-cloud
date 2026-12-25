package groups

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func (s *Service) loadGroupData(ctx context.Context, id string) (Data, error) {
	row, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
	}
	summaries, err := s.q.ListGroupServerSummaries(ctx, &id)
	if err != nil {
		return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
	}
	data := mapGroupRow(row, summaries)
	sync, syncErr := s.computeGroupTemplateSync(ctx, id, row.TemplateID, row.TemplateChecksum)
	if syncErr == nil {
		data.TemplateSync = &sync
	}
	return data, nil
}

func (s *Service) publishUpdated(ctx context.Context, id string) {
	if data, err := s.loadGroupData(ctx, id); err == nil {
		s.publisher.PublishGroupUpdated(data)
	}
}

// FindAll ports findAll.
func (s *Service) FindAll(ctx context.Context, userID string) ([]Data, *common.ServiceError) {
	var ids []string
	all := true
	if userID != "" {
		var err error
		all, ids, err = s.access.AccessibleGroupIDs(ctx, userID, servers.AccessViewer)
		if err != nil {
			return nil, common.Err("Failed to fetch groups", "FETCH_ERROR")
		}
	}
	var filterIDs []string
	if !all {
		filterIDs = ids
	}
	rows, err := s.q.ListServerGroups(ctx, filterIDs)
	if err != nil {
		return nil, common.Err("Failed to fetch groups", "FETCH_ERROR")
	}
	out := make([]Data, 0, len(rows))
	for _, row := range rows {
		summaries, err := s.q.ListGroupServerSummaries(ctx, &row.ID)
		if err != nil {
			return nil, common.Err("Failed to fetch groups", "FETCH_ERROR")
		}
		data := mapListGroupRow(row, summaries)
		if sync, err := s.computeGroupTemplateSync(ctx, row.ID, row.TemplateID, row.TemplateChecksum); err == nil {
			data.TemplateSync = &sync
		}
		out = append(out, data)
	}
	return out, nil
}

// FindByID ports findById.
func (s *Service) FindByID(ctx context.Context, id, userID string) (Data, *common.ServiceError) {
	if userID != "" {
		ok, err := s.access.CanAccessGroup(ctx, userID, id, servers.AccessViewer)
		if err != nil {
			return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
		}
		if !ok {
			return Data{}, common.Err("Group not found", "NOT_FOUND")
		}
	}
	data, err := s.loadGroupData(ctx, id)
	if se, ok := err.(*common.ServiceError); ok {
		return Data{}, se
	}
	if err != nil {
		return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
	}
	return data, nil
}

// Create ports create.
func (s *Service) Create(ctx context.Context, in CreateInput) (Data, *common.ServiceError) {
	if _, err := s.q.FindServerGroupIDByName(ctx, in.Name); err == nil {
		return Data{}, common.Err("Group name already exists", "CONFLICT")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}

	if _, err := s.q.GetTemplateByID(ctx, in.TemplateID); errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Template not found", "INVALID_TEMPLATE")
	} else if err != nil {
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}

	if svcErr := s.topology.ValidateProxyServerID(ctx, in.ServerConfig["proxyServerId"]); svcErr != nil {
		return Data{}, svcErr
	}

	scaling := applyScalingDefaults(in.Scaling)
	if err := ValidateScalingConfig(scaling); err != nil {
		return Data{}, err
	}

	tpl, _ := s.q.GetTemplateByID(ctx, in.TemplateID)
	groupID := store.NewID()
	_, err := s.q.InsertServerGroup(ctx, db.InsertServerGroupParams{
		ID:                 groupID,
		Name:               in.Name,
		Description:        in.Description,
		Type:               mappers.ServerTypeToDb(mappers.ServerTypeFromJSON(in.Type)),
		TemplateID:         in.TemplateID,
		TemplateDeploy:     buildInitialTemplateDeploy(in.TemplateID, int(tpl.Revision)),
		Scaling:            marshalScaling(scaling),
		ServerConfig:       marshalServerConfig(in.ServerConfig),
		NodeSelector:       marshalNodeSelector(in.NodeSelector),
		PlayerDistribution: mappers.PlayerDistributionStrategyToDb(mappers.PlayerDistributionStrategyFromJSON(in.PlayerDistribution)),
		// Static template policy is obsolete (no standalone assign); always NONE.
		StaticTemplatePolicy: db.StaticTemplatePolicyNONE,
		Status:               resolveStatusForScaling(scaling.Enabled),
	})
	if err != nil {
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}

	if in.CreatorUserID != "" {
		_ = s.access.EnsureGroupOwner(ctx, groupID, in.CreatorUserID)
	}

	data, loadErr := s.loadGroupData(ctx, groupID)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}
	s.publisher.PublishGroupCreated(data)
	return data, nil
}

func mergeGroupScalingConfig(existing ScalingConfig, in *ScalingConfig, clearDrain bool) ScalingConfig {
	merged := existing
	merged.Enabled = in.Enabled
	if in.MinInstances != 0 || existing.MinInstances != 0 {
		merged.MinInstances = in.MinInstances
	}
	if in.MaxInstances != 0 {
		merged.MaxInstances = in.MaxInstances
	}
	merged.MinNonEmpty = in.MinNonEmpty
	merged.TargetPlayersPerServer = in.TargetPlayersPerServer
	if in.ScalingMetric != "" {
		merged.ScalingMetric = in.ScalingMetric
	}
	if in.ScaleUpThreshold != 0 {
		merged.ScaleUpThreshold = in.ScaleUpThreshold
	}
	if in.ScaleDownThreshold != 0 {
		merged.ScaleDownThreshold = in.ScaleDownThreshold
	}
	if in.EvaluationPeriod != 0 {
		merged.EvaluationPeriod = in.EvaluationPeriod
	}
	if in.CooldownPeriod != 0 {
		merged.CooldownPeriod = in.CooldownPeriod
	}
	if in.ScaleUpIncrement != 0 {
		merged.ScaleUpIncrement = in.ScaleUpIncrement
	}
	if in.ScaleDownIncrement != 0 {
		merged.ScaleDownIncrement = in.ScaleDownIncrement
	}
	if in.Schedule != nil {
		merged.Schedule = in.Schedule
	}
	if in.LastScaleEvent != nil {
		merged.LastScaleEvent = in.LastScaleEvent
	}
	if clearDrain {
		merged.CapacityDrain = nil
	}
	return merged
}

func (s *Service) applyGroupScalingUpdate(ctx context.Context, id string, existingScalingRaw []byte, in UpdateInput, params *db.UpdateServerGroupFieldsParams) *common.ServiceError {
	existingScaling := parseScalingJSON(existingScalingRaw)
	if in.Scaling.CapacityDrain != nil && !in.ClearCapacityDrain {
		return common.Err(
			"Start capacity drain via POST /api/groups/:id/drain-capacity",
			"CAPACITY_DRAIN_VIA_UPDATE",
		)
	}
	merged := mergeGroupScalingConfig(existingScaling, in.Scaling, in.ClearCapacityDrain)
	if err := ValidateScalingConfig(merged); err != nil {
		return err
	}
	if merged.Enabled && !existingScaling.Enabled {
		count, err := s.q.CountStaticGroupMembers(ctx, &id)
		if err != nil {
			return common.Err("Failed to update group", "UPDATE_ERROR")
		}
		if count > 0 {
			return common.Err(
				"Release static servers or move them out before enabling autoscale",
				"GROUP_STATIC_MEMBERS_BLOCK_AUTOSCALE",
			)
		}
	}
	b := marshalScaling(merged)
	if merged.Enabled && HasActiveCapacityDrain(b) {
		return common.Err(
			"Cancel capacity drain before resuming or enabling autoscaling",
			"CAPACITY_DRAIN_IN_PROGRESS",
		)
	}
	params.Scaling = b
	if in.Status == nil {
		st := resolveStatusForScaling(merged.Enabled)
		params.Status = &st
	}
	return nil
}

// Update ports update.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (Data, *common.ServiceError) {
	existing, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to update group", "UPDATE_ERROR")
	}

	params := db.UpdateServerGroupFieldsParams{ID: id}
	hasUpdate := false

	if in.Name != nil {
		if _, err := s.q.FindServerGroupIDByNameExcluding(ctx, db.FindServerGroupIDByNameExcludingParams{Name: *in.Name, ID: id}); err == nil {
			return Data{}, common.Err("Group name already exists", "CONFLICT")
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Data{}, common.Err("Failed to update group", "UPDATE_ERROR")
		}
		params.Name = in.Name
		hasUpdate = true
	}
	if in.Description != nil {
		params.Description = in.Description
		hasUpdate = true
	}
	if in.Type != nil {
		t := mappers.ServerTypeToDb(mappers.ServerTypeFromJSON(*in.Type))
		params.Type = &t
		hasUpdate = true
	}
	if in.TemplateID != nil {
		if _, err := s.q.GetTemplateByID(ctx, *in.TemplateID); errors.Is(err, pgx.ErrNoRows) {
			return Data{}, common.Err("Template not found", "INVALID_TEMPLATE")
		} else if err != nil {
			return Data{}, common.Err("Failed to update group", "UPDATE_ERROR")
		}
		params.TemplateID = in.TemplateID
		hasUpdate = true
	}
	if in.PlayerDistribution != nil {
		pd := mappers.PlayerDistributionStrategyToDb(mappers.PlayerDistributionStrategyFromJSON(*in.PlayerDistribution))
		params.PlayerDistribution = &pd
		hasUpdate = true
	}
	// StaticTemplatePolicy is obsolete (no standalone assign); ignore updates.
	if in.ServerConfig != nil {
		if svcErr := s.topology.ValidateProxyServerID(ctx, in.ServerConfig["proxyServerId"]); svcErr != nil {
			return Data{}, svcErr
		}
		params.ServerConfig = marshalServerConfig(in.ServerConfig)
		hasUpdate = true
	}
	if in.NodeSelector != nil {
		params.NodeSelector = marshalNodeSelector(in.NodeSelector)
		hasUpdate = true
	}

	if in.Scaling != nil {
		if svcErr := s.applyGroupScalingUpdate(ctx, id, existing.Scaling, in, &params); svcErr != nil {
			return Data{}, svcErr
		}
		hasUpdate = true
	}

	if in.Status != nil {
		st := mappers.GroupStatusToDb(mappers.GroupStatusFromJSON(*in.Status))
		scalingForGate := existing.Scaling
		if params.Scaling != nil {
			scalingForGate = params.Scaling
		}
		if mappers.GroupStatusFromJSON(*in.Status) == types.GroupStatus_GROUP_STATUS_ACTIVE &&
			HasActiveCapacityDrain(scalingForGate) {
			return Data{}, common.Err(
				"Cancel capacity drain before resuming scaling",
				"CAPACITY_DRAIN_IN_PROGRESS",
			)
		}
		params.Status = &st
		hasUpdate = true
	}

	if !hasUpdate {
		return Data{}, common.Err("No updates provided", "NO_UPDATES")
	}

	if _, err := s.q.UpdateServerGroupFields(ctx, params); err != nil {
		return Data{}, common.Err("Failed to update group", "UPDATE_ERROR")
	}

	if in.Scaling != nil && s.scaler != nil {
		s.scaler.TriggerForGroup(id, "scaling_bounds_changed")
	}

	data, loadErr := s.loadGroupData(ctx, id)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to update group", "UPDATE_ERROR")
	}
	s.publisher.PublishGroupUpdated(data)
	return data, nil
}

// DeleteGroup ports deleteGroup.
func (s *Service) DeleteGroup(ctx context.Context, id string) (string, *common.ServiceError) {
	count, err := s.q.CountServersInGroup(ctx, &id)
	if err != nil {
		return "", common.Err("Failed to delete group", "DELETE_ERROR")
	}
	if count > 0 {
		return "", common.Err("Group still has servers", "GROUP_NOT_EMPTY")
	}
	row, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return "", common.Err("Failed to delete group", "DELETE_ERROR")
	}
	if err := s.q.DeleteServerGroup(ctx, id); err != nil {
		return "", common.Err("Failed to delete group", "DELETE_ERROR")
	}
	s.publisher.PublishGroupDeleted(id)
	return row.Name, nil
}

// ReleaseServers ports releaseServers.
func (s *Service) ReleaseServers(ctx context.Context, id string) (int, *common.ServiceError) {
	if _, err := s.q.GetServerGroupByID(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return 0, common.Err("Group not found", "NOT_FOUND")
	} else if err != nil {
		return 0, common.Err("Failed to release servers from group", "RELEASE_ERROR")
	}
	ids, err := s.q.ListServerIDsInGroup(ctx, &id)
	if err != nil {
		return 0, common.Err("Failed to release servers from group", "RELEASE_ERROR")
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if _, err := s.q.ReleaseServersFromGroup(ctx, &id); err != nil {
		return 0, common.Err("Failed to release servers from group", "RELEASE_ERROR")
	}
	for _, serverID := range ids {
		s.publisher.PublishServerUpdated(serverID)
	}
	return len(ids), nil
}

// DataToRestGroup is an alias for API compatibility with TS groupDataToRestGroup.
func DataToRestGroup(g Data) Data { return g }
