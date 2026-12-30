package groups

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func (s *Service) loadGroupSummariesAndNodes(ctx context.Context, groupID string) ([]db.ListGroupServerSummariesRow, []string, error) {
	includeAll := true
	rows, err := s.q.ListGroupServersForScaler(ctx, db.ListGroupServersForScalerParams{
		GroupID:           &groupID,
		IncludeStandalone: &includeAll,
	})
	if err != nil {
		return nil, nil, err
	}
	summaries := make([]db.ListGroupServerSummariesRow, 0, len(rows))
	nodeSeen := make(map[string]struct{}, len(rows))
	nodeIDs := make([]string, 0, len(rows))
	for _, r := range rows {
		summaries = append(summaries, db.ListGroupServerSummariesRow{
			ID:               r.ID,
			TemplateID:       r.TemplateID,
			TemplateRevision: r.TemplateRevision,
			Status:           r.Status,
			CurrentPlayers:   r.CurrentPlayers,
			ManagementType:   r.ManagementType,
		})
		if r.NodeID != "" {
			if _, ok := nodeSeen[r.NodeID]; !ok {
				nodeSeen[r.NodeID] = struct{}{}
				nodeIDs = append(nodeIDs, r.NodeID)
			}
		}
	}
	return summaries, nodeIDs, nil
}

type groupMembers struct {
	summaries []db.ListGroupServerSummariesRow
	nodeIDs   []string
}

// loadMembersOfGroups is loadGroupSummariesAndNodes for many groups in one query.
func (s *Service) loadMembersOfGroups(ctx context.Context, groupIDs []string) (map[string]groupMembers, error) {
	out := make(map[string]groupMembers, len(groupIDs))
	if len(groupIDs) == 0 {
		return out, nil
	}
	rows, err := s.q.ListServerSummariesOfGroups(ctx, groupIDs)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.GroupID == nil {
			continue
		}
		m := out[*r.GroupID]
		m.summaries = append(m.summaries, db.ListGroupServerSummariesRow{
			ID:               r.ID,
			TemplateID:       r.TemplateID,
			TemplateRevision: r.TemplateRevision,
			Status:           r.Status,
			CurrentPlayers:   r.CurrentPlayers,
			ManagementType:   r.ManagementType,
		})
		if r.NodeID != "" && !slices.Contains(m.nodeIDs, r.NodeID) {
			m.nodeIDs = append(m.nodeIDs, r.NodeID)
		}
		out[*r.GroupID] = m
	}
	return out, nil
}

func (s *Service) loadGroupData(ctx context.Context, id string) (Data, error) {
	row, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
	}
	summaries, memberNodeIDs, err := s.loadGroupSummariesAndNodes(ctx, id)
	if err != nil {
		return Data{}, common.Err("Failed to fetch group", "FETCH_ERROR")
	}
	data := mapGroupRow(row, summaries)
	cache := newTemplateSyncCache()
	sync, syncErr := s.computeGroupTemplateSyncWithCache(ctx, id, row.TemplateID, row.TemplateChecksum, memberNodeIDs, cache)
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

// PublishTemplateGroups sends the groups that use a template to open dashboards, so
// they show a new template version or sync state right away.
func (s *Service) PublishTemplateGroups(ctx context.Context, templateID string) {
	ids, err := s.q.ListServerGroupIDsByTemplate(ctx, templateID)
	if err != nil {
		s.log.Warn("Failed to list groups of a changed template",
			"source", "groups", "templateId", templateID, "error", err)
		return
	}
	for _, id := range ids {
		s.publishUpdated(ctx, id)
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
	groupIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		groupIDs = append(groupIDs, row.ID)
	}
	members, err := s.loadMembersOfGroups(ctx, groupIDs)
	if err != nil {
		return nil, common.Err("Failed to fetch groups", "FETCH_ERROR")
	}
	cache := newTemplateSyncCache()
	if len(rows) > 1 {
		cache.preloadSync(ctx, s.q, rows)
	}
	out := make([]Data, 0, len(rows))
	for _, row := range rows {
		summaries, memberNodeIDs := members[row.ID].summaries, members[row.ID].nodeIDs
		if memberNodeIDs == nil {
			memberNodeIDs = []string{} // loaded and empty, so it is not looked up again
		}
		data := mapListGroupRow(row, summaries)
		if sync, err := s.computeGroupTemplateSyncWithCache(ctx, row.ID, row.TemplateID, row.TemplateChecksum, memberNodeIDs, cache); err == nil {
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
	if r := common.ValidateName(in.Name, "Name"); !r.Valid {
		return Data{}, common.Err(r.Error, "VALIDATION_ERROR")
	}
	if _, err := s.q.FindServerGroupIDByName(ctx, in.Name); err == nil {
		return Data{}, common.Err("Group name already exists", "CONFLICT")
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}

	tpl, err := s.q.GetTemplateByID(ctx, in.TemplateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Data{}, common.Err("Template not found", "INVALID_TEMPLATE")
	} else if err != nil {
		return Data{}, common.Err("Failed to create group", "CREATE_ERROR")
	}

	if svcErr := s.topology.ValidateProxyServerID(ctx, in.ServerConfig["proxyServerId"]); svcErr != nil {
		return Data{}, svcErr
	}
	if svcErr := s.authorizeProxyServerAccess(ctx, in.CreatorUserID, in.ServerConfig); svcErr != nil {
		return Data{}, svcErr
	}
	if _, err := servers.ValidateReadinessGateMap(in.ServerConfig); err != nil {
		return Data{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	if svcErr := validateServerConfigNumbers(in.ServerConfig); svcErr != nil {
		return Data{}, svcErr
	}

	scaling := applyScalingDefaults(in.Scaling)
	if err := ValidateScalingConfig(scaling); err != nil {
		return Data{}, err
	}

	groupID := store.NewID()
	_, err = s.q.InsertServerGroup(ctx, db.InsertServerGroupParams{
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
	if in.HealCircuitMaxHeals != 0 {
		merged.HealCircuitMaxHeals = in.HealCircuitMaxHeals
	}
	if in.HealCircuitWindowSec != 0 {
		merged.HealCircuitWindowSec = in.HealCircuitWindowSec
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
			"Start capacity drain via POST /api/groups/:id/drain-capacity (or 'aecli groups drain <id>')",
			"CAPACITY_DRAIN_VIA_UPDATE",
		)
	}
	merged := mergeGroupScalingConfig(existingScaling, in.Scaling, in.ClearCapacityDrain)
	if in.ResetHealCircuit || (!in.Scaling.HealCircuitOpen && existingScaling.HealCircuitOpen) {
		merged.HealCircuitOpen = false
	}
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
			"Cancel capacity drain via POST /api/groups/:id/drain-capacity/cancel (or 'aecli groups drain-cancel <id>') before resuming or enabling autoscaling",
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
	var (
		updateErr    *common.ServiceError
		resetCircuit bool
	)
	s.withGroupScalingLock(id, func() {
		updateErr, resetCircuit = s.updateLocked(ctx, id, in)
	})
	if updateErr != nil {
		return Data{}, updateErr
	}

	if resetCircuit && s.scaler != nil {
		s.scaler.ResetHealCircuit(id)
	}
	if (in.Scaling != nil || resetCircuit) && s.scaler != nil {
		s.scaler.TriggerForGroup(id, "scaling_bounds_changed")
	}
	if in.ServerConfig != nil && s.aero != nil {
		s.aero.InvalidateAllFleetCache()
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

// UpdateScalingBounds atomically updates only the supplied scaling bounds
// (minInstances, maxInstances, enabled) under the per-group scaling lock so
// callers like MCP never clobber concurrent scaler events or drain state.
func (s *Service) UpdateScalingBounds(ctx context.Context, id string, minInstances, maxInstances *int, enabled *bool) (Data, *common.ServiceError) {
	if minInstances == nil && maxInstances == nil && enabled == nil {
		return Data{}, common.Err("No updates provided", "NO_UPDATES")
	}
	var svcErr *common.ServiceError
	s.withGroupScalingLock(id, func() {
		existing, err := s.q.GetServerGroupByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			svcErr = common.Err("Group not found", "NOT_FOUND")
			return
		}
		if err != nil {
			svcErr = common.Err("Failed to update group", "UPDATE_ERROR")
			return
		}
		scaling := parseScalingJSON(existing.Scaling)
		if minInstances != nil {
			scaling.MinInstances = *minInstances
		}
		if maxInstances != nil {
			scaling.MaxInstances = *maxInstances
		}
		if enabled != nil {
			scaling.Enabled = *enabled
		}
		params := db.UpdateServerGroupFieldsParams{ID: id}
		if applyErr := s.applyGroupScalingUpdate(ctx, id, existing.Scaling, UpdateInput{Scaling: &scaling}, &params); applyErr != nil {
			svcErr = applyErr
			return
		}
		if _, err := s.q.UpdateServerGroupFields(ctx, params); err != nil {
			svcErr = common.Err("Failed to update group", "UPDATE_ERROR")
			return
		}
	})
	if svcErr != nil {
		return Data{}, svcErr
	}
	if s.scaler != nil {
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

// ResetHealCircuit clears the open heal circuit breaker on a group and resumes
// automatic healing when scaling is enabled.
func (s *Service) ResetHealCircuit(ctx context.Context, id string) (Data, *common.ServiceError) {
	var svcErr *common.ServiceError
	s.withGroupScalingLock(id, func() {
		existing, err := s.q.GetServerGroupByID(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			svcErr = common.Err("Group not found", "NOT_FOUND")
			return
		}
		if err != nil {
			svcErr = common.Err("Failed to reset heal circuit", "UPDATE_ERROR")
			return
		}
		scaling := parseScalingJSON(existing.Scaling)
		scaling.HealCircuitOpen = false
		scaling.LastScaleEvent = &GroupScaleEvent{
			At:      time.Now().UTC().Format(time.RFC3339),
			Action:  "hold",
			Message: "Heal circuit breaker manually reset",
		}
		nextStatus := existing.Status
		if existing.Status == db.GroupStatusERROR || existing.Status == db.GroupStatusPAUSED {
			if scaling.Enabled && !HasActiveCapacityDrain(marshalScaling(scaling)) {
				nextStatus = db.GroupStatusACTIVE
			}
		}
		if _, err := s.q.UpdateServerGroupFields(ctx, db.UpdateServerGroupFieldsParams{
			ID:      id,
			Scaling: marshalScaling(scaling),
			Status:  &nextStatus,
		}); err != nil {
			svcErr = common.Err("Failed to reset heal circuit", "UPDATE_ERROR")
			return
		}
	})
	if svcErr != nil {
		return Data{}, svcErr
	}
	if s.scaler != nil {
		s.scaler.ResetHealCircuit(id)
		s.scaler.TriggerForGroup(id, "heal_circuit_reset")
	}
	data, loadErr := s.loadGroupData(ctx, id)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to reset heal circuit", "UPDATE_ERROR")
	}
	s.publisher.PublishGroupUpdated(data)
	return data, nil
}

func (s *Service) updateLocked(ctx context.Context, id string, in UpdateInput) (*common.ServiceError, bool) {
	existing, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Group not found", "NOT_FOUND"), false
	}
	if err != nil {
		return common.Err("Failed to update group", "UPDATE_ERROR"), false
	}

	params := db.UpdateServerGroupFieldsParams{ID: id}
	hasUpdate, svcErr := s.applyGroupMetadataUpdates(ctx, id, in, &params)
	if svcErr != nil {
		return svcErr, false
	}
	resetCircuit := in.ResetHealCircuit
	if in.Scaling != nil {
		existingScaling := parseScalingJSON(existing.Scaling)
		if existingScaling.HealCircuitOpen && !in.Scaling.HealCircuitOpen {
			resetCircuit = true
		}
		if svcErr := s.applyGroupScalingUpdate(ctx, id, existing.Scaling, in, &params); svcErr != nil {
			return svcErr, false
		}
		hasUpdate = true
	}
	if in.Status != nil {
		if mappers.GroupStatusFromJSON(*in.Status) == types.GroupStatus_GROUP_STATUS_ACTIVE {
			existingScaling := parseScalingJSON(existing.Scaling)
			if existingScaling.HealCircuitOpen {
				resetCircuit = true
				if params.Scaling == nil {
					existingScaling.HealCircuitOpen = false
					params.Scaling = marshalScaling(existingScaling)
				}
			}
		}
		if svcErr := applyGroupStatusUpdate(existing.Scaling, *in.Status, &params); svcErr != nil {
			return svcErr, false
		}
		hasUpdate = true
	}
	if !hasUpdate {
		return common.Err("No updates provided", "NO_UPDATES"), false
	}
	if _, err := s.q.UpdateServerGroupFields(ctx, params); err != nil {
		return common.Err("Failed to update group", "UPDATE_ERROR"), false
	}
	return nil, resetCircuit
}

func (s *Service) applyGroupMetadataUpdates(ctx context.Context, id string, in UpdateInput, params *db.UpdateServerGroupFieldsParams) (bool, *common.ServiceError) {
	hasUpdate := false
	if in.Name != nil {
		if r := common.ValidateName(*in.Name, "Name"); !r.Valid {
			return false, common.Err(r.Error, "VALIDATION_ERROR")
		}
		if err := s.validateUniqueGroupNameExcluding(ctx, *in.Name, id); err != nil {
			return false, err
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
		if err := s.validateTemplateExistsForUpdate(ctx, *in.TemplateID); err != nil {
			return false, err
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
			return false, svcErr
		}
		if svcErr := s.authorizeProxyServerAccess(ctx, in.ActorUserID, in.ServerConfig); svcErr != nil {
			return false, svcErr
		}
		if _, err := servers.ValidateReadinessGateMap(in.ServerConfig); err != nil {
			return false, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		if svcErr := validateServerConfigNumbers(in.ServerConfig); svcErr != nil {
			return false, svcErr
		}
		params.ServerConfig = marshalServerConfig(in.ServerConfig)
		hasUpdate = true
	}
	if in.NodeSelector != nil {
		params.NodeSelector = marshalNodeSelector(in.NodeSelector)
		hasUpdate = true
	}
	return hasUpdate, nil
}

func (s *Service) validateUniqueGroupNameExcluding(ctx context.Context, name, id string) *common.ServiceError {
	_, err := s.q.FindServerGroupIDByNameExcluding(ctx, db.FindServerGroupIDByNameExcludingParams{Name: name, ID: id})
	if err == nil {
		return common.Err("Group name already exists", "CONFLICT")
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Failed to update group", "UPDATE_ERROR")
	}
	return nil
}

func (s *Service) validateTemplateExistsForUpdate(ctx context.Context, templateID string) *common.ServiceError {
	_, err := s.q.GetTemplateByID(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		return common.Err("Template not found", "INVALID_TEMPLATE")
	}
	if err != nil {
		return common.Err("Failed to update group", "UPDATE_ERROR")
	}
	return nil
}

func applyGroupStatusUpdate(existingScaling []byte, statusJSON string, params *db.UpdateServerGroupFieldsParams) *common.ServiceError {
	st := mappers.GroupStatusToDb(mappers.GroupStatusFromJSON(statusJSON))
	scalingForGate := existingScaling
	if params.Scaling != nil {
		scalingForGate = params.Scaling
	}
	if mappers.GroupStatusFromJSON(statusJSON) == types.GroupStatus_GROUP_STATUS_ACTIVE &&
		HasActiveCapacityDrain(scalingForGate) {
		return common.Err(
			"Cancel capacity drain via POST /api/groups/:id/drain-capacity/cancel (or 'aecli groups drain-cancel <id>') before resuming scaling",
			"CAPACITY_DRAIN_IN_PROGRESS",
		)
	}
	params.Status = &st
	return nil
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

// ReleaseServers makes all members standalone. It also pauses scaling and ends a
// rollout, otherwise the group would create new servers right away.
func (s *Service) ReleaseServers(ctx context.Context, id string) (int, *common.ServiceError) {
	var (
		ids       []string
		cancelled *GroupTemplateRolloutActive
		svcErr    *common.ServiceError
	)
	s.withGroupScalingLock(id, func() {
		ids, cancelled, svcErr = s.releaseServersLocked(ctx, id)
	})
	if svcErr != nil {
		return 0, svcErr
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if cancelled != nil {
		removed := s.cleanUpCancelledRollout(ctx, id, *cancelled)
		ids = slices.DeleteFunc(ids, func(serverID string) bool { return serverID == removed })
	}
	if s.scaler != nil {
		s.scaler.ResetHealCircuit(id)
	}
	for _, serverID := range ids {
		s.publisher.PublishServerUpdated(serverID)
	}
	s.publishUpdated(ctx, id)
	return len(ids), nil
}

func (s *Service) releaseServersLocked(ctx context.Context, id string) ([]string, *GroupTemplateRolloutActive, *common.ServiceError) {
	releaseErr := common.Err("Failed to release servers from group", "RELEASE_ERROR")
	row, err := s.q.GetServerGroupByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, nil, releaseErr
	}
	ids, err := s.q.ListServerIDsInGroup(ctx, &id)
	if err != nil {
		return nil, nil, releaseErr
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}

	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	cancelled := deploy.Rollout
	scaling := parseScalingJSON(row.Scaling)
	deploy.Rollout, deploy.PendingRollout, deploy.Refill = nil, nil, nil
	releasedAt := time.Now().UTC().Format(time.RFC3339)
	deploy.ReleasedAt = releasedAt
	scaling.Enabled = false
	scaling.HealCircuitOpen = false
	scaling.LastScaleEvent = &GroupScaleEvent{
		At: releasedAt, Action: "hold",
		Message: "All servers released, scaling is paused",
	}
	if err := s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: id, Scaling: marshalScaling(scaling),
	}); err != nil {
		return nil, nil, releaseErr
	}
	if err := s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{
		ID: id, Status: db.GroupStatusPAUSED,
	}); err != nil {
		return nil, nil, releaseErr
	}
	if err := s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: id, TemplateDeploy: marshalTemplateDeploy(deploy),
	}); err != nil {
		return nil, nil, releaseErr
	}
	if _, err := s.q.ReleaseServersFromGroup(ctx, &id); err != nil {
		return nil, nil, releaseErr
	}
	return ids, cancelled, nil
}

func (s *Service) authorizeProxyServerAccess(ctx context.Context, userID string, cfg ServerConfig) *common.ServiceError {
	if userID == "" || s.access == nil || cfg == nil {
		return nil
	}
	raw, ok := cfg["proxyServerId"]
	if !ok || raw == nil {
		return nil
	}
	proxyID, ok := raw.(string)
	if !ok {
		return nil
	}
	proxyID = strings.TrimSpace(proxyID)
	if proxyID == "" {
		return nil
	}
	allowed, err := s.access.CanAccessServer(ctx, userID, proxyID, servers.AccessOperator)
	if err != nil {
		return common.Err("Failed to verify proxy server access", "AUTH_ERROR")
	}
	if !allowed {
		return common.Err("You do not have operator access to the specified proxy server", "FORBIDDEN")
	}
	return nil
}

// DataToRestGroup is an alias for API compatibility with TS groupDataToRestGroup.
func DataToRestGroup(g Data) Data { return g }
