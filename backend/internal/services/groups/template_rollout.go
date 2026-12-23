package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func (s *Service) computeGroupTemplateSync(ctx context.Context, groupID, templateID string, checksum *string) (GroupTemplateSync, error) {
	required, err := s.resolveRequiredNodeIDsForGroup(ctx, groupID, templateID)
	if err != nil {
		return GroupTemplateSync{}, err
	}
	if len(required) == 0 {
		return GroupTemplateSync{Ready: true, RequiredNodeIDs: []string{}, Nodes: []GroupTemplateSyncNode{}}, nil
	}
	nodesBasic, err := s.q.ListNodesBasic(ctx)
	if err != nil {
		return GroupTemplateSync{}, err
	}
	nameByID := map[string]string{}
	for _, n := range nodesBasic {
		nameByID[n.ID] = n.Name
	}
	syncRows, err := s.q.ListTemplateNodeSyncRows(ctx, templateID)
	if err != nil {
		return GroupTemplateSync{}, err
	}
	syncByNode := map[string]db.ListTemplateNodeSyncRowsRow{}
	for _, row := range syncRows {
		syncByNode[row.NodeID] = row
	}
	expected := ""
	if checksum != nil {
		expected = *checksum
	}
	nodeStatuses := make([]GroupTemplateSyncNode, 0, len(required))
	ready := expected != ""
	for _, nodeID := range required {
		row, ok := syncByNode[nodeID]
		status := "pending"
		var errMsg *string
		if ok {
			status = mappers.TemplateSyncStateToJSON(mappers.TemplateSyncStateFromDb(string(row.Status)))
			errMsg = row.ErrorMessage
			if row.Status == db.TemplateSyncStateSYNCED && row.Checksum != nil && *row.Checksum == expected {
				// node ready
			} else {
				ready = false
			}
		} else {
			ready = false
		}
		nodeStatuses = append(nodeStatuses, GroupTemplateSyncNode{
			NodeID:   nodeID,
			NodeName: nameByID[nodeID],
			Status:   status,
			Error:    errMsg,
		})
	}
	return GroupTemplateSync{
		Ready:           ready,
		RequiredNodeIDs: required,
		Nodes:           nodeStatuses,
	}, nil
}

func (s *Service) resolveRequiredNodeIDsForGroup(ctx context.Context, groupID, templateID string) ([]string, error) {
	servers, err := s.q.ListServerIDsInGroup(ctx, &groupID)
	if err != nil {
		return nil, err
	}
	if len(servers) > 0 {
		nodeSet := map[string]struct{}{}
		for _, sid := range servers {
			srv, err := s.q.GetServerByID(ctx, sid)
			if err == nil {
				nodeSet[srv.NodeID] = struct{}{}
			}
		}
		out := make([]string, 0, len(nodeSet))
		for id := range nodeSet {
			out = append(out, id)
		}
		return out, nil
	}
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return nil, err
	}
	var allowed []string
	if len(tpl.AllowedNodeIds) > 0 {
		_ = json.Unmarshal(tpl.AllowedNodeIds, &allowed)
	}
	if len(allowed) > 0 {
		return allowed, nil
	}
	connected := s.nodes.ConnectedNodeIDs()
	if len(connected) > 0 {
		return connected, nil
	}
	all, err := s.q.ListNodesBasic(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(all))
	for _, n := range all {
		out = append(out, n.ID)
	}
	return out, nil
}

// StartGradualRollout ports startGradualRollout.
func (s *Service) StartGradualRollout(ctx context.Context, groupID string) (RolloutStartResult, *common.ServiceError) {
	return s.startRollout(ctx, groupID, "gradual", "")
}

// StartFullRollout ports startFullRollout.
func (s *Service) StartFullRollout(ctx context.Context, groupID, createdBy string) (RolloutStartResult, *common.ServiceError) {
	return s.startRollout(ctx, groupID, "full", createdBy)
}

func (s *Service) startRollout(ctx context.Context, groupID, mode, createdBy string) (RolloutStartResult, *common.ServiceError) {
	row, _, drift, svcErr := s.validateRolloutPreconditions(ctx, groupID)
	if svcErr != nil {
		return RolloutStartResult{}, svcErr
	}
	syncResult, syncErr := s.ensureTemplateSyncedForGroup(ctx, groupID, row.TemplateID, createdBy)
	if syncErr != nil {
		return RolloutStartResult{}, syncErr
	}
	if syncResult.NeedsSync {
		pending := GroupTemplatePendingRollout{
			Mode: mode, TargetTemplateID: row.TemplateID,
			TargetRevision: int(*row.TemplateRevision), RequestedAt: time.Now().UTC().Format(time.RFC3339),
		}
		_ = s.persistPendingRollout(ctx, groupID, row.TemplateDeploy, pending)
		return syncResult, nil
	}
	_ = drift
	if mode == "gradual" {
		return s.beginGradualRollout(ctx, groupID, row.TemplateDeploy, row.TemplateID, int(*row.TemplateRevision))
	}
	return s.beginFullRollout(ctx, groupID, row.TemplateDeploy, row.TemplateID, int(*row.TemplateRevision), createdBy)
}

func (s *Service) validateRolloutPreconditions(ctx context.Context, groupID string) (db.GetServerGroupByIDRow, []db.ListGroupServerSummariesRow, GroupTemplateDrift, *common.ServiceError) {
	row, err := s.q.GetServerGroupByID(ctx, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return db.GetServerGroupByIDRow{}, nil, GroupTemplateDrift{}, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return db.GetServerGroupByIDRow{}, nil, GroupTemplateDrift{}, common.Err("Failed to start rollout", "FETCH_ERROR")
	}
	if row.TemplateRevision == nil || row.TemplateFileCount == nil {
		return db.GetServerGroupByIDRow{}, nil, GroupTemplateDrift{}, common.Err("Group not found", "NOT_FOUND")
	}
	summaries, err := s.q.ListGroupServerSummaries(ctx, &groupID)
	if err != nil {
		return db.GetServerGroupByIDRow{}, nil, GroupTemplateDrift{}, common.Err("Failed to start rollout", "FETCH_ERROR")
	}
	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	drift := ComputeTemplateDrift(row.TemplateID, int(*row.TemplateRevision), int(*row.TemplateFileCount), deploy, summaries)
	if *row.TemplateFileCount == 0 {
		return row, summaries, drift, common.Err("Template has no files. Upload files to the template before rolling out.", "TEMPLATE_EMPTY")
	}
	if deploy.Rollout != nil && deploy.Rollout.Mode != "" {
		return row, summaries, drift, common.Err("A template rollout is already in progress", "ROLLOUT_IN_PROGRESS")
	}
	if HasActiveCapacityDrain(row.Scaling) {
		return row, summaries, drift, common.Err("Cannot start a template rollout while capacity drain is in progress", "CAPACITY_DRAIN_IN_PROGRESS")
	}
	if !drift.Detected {
		return row, summaries, drift, common.Err("Group template is already up to date", "NO_DRIFT")
	}
	return row, summaries, drift, nil
}

func (s *Service) ensureTemplateSyncedForGroup(ctx context.Context, groupID, templateID, createdBy string) (RolloutStartResult, *common.ServiceError) {
	tpl, err := s.q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return RolloutStartResult{}, common.Err("Template not found", "NOT_FOUND")
	}
	sync, err := s.computeGroupTemplateSync(ctx, groupID, templateID, tpl.Checksum)
	if err != nil {
		return RolloutStartResult{}, common.Err("Failed to check template sync", "FETCH_ERROR")
	}
	if sync.Ready {
		return RolloutStartResult{}, nil
	}
	for _, n := range sync.Nodes {
		if n.Status == "syncing" {
			return RolloutStartResult{}, common.Err("Template sync already in progress", "SYNC_IN_PROGRESS")
		}
	}
	if s.jobs == nil {
		return RolloutStartResult{}, common.Err("Failed to queue template sync job", "JOB_CREATE_FAILED")
	}
	args := jobs.TemplateSyncArgs{TemplateID: templateID, NodeIDs: sync.RequiredNodeIDs, GroupID: groupID}
	resourceType := "template"
	job, err := jobs.Enqueue(ctx, s.jobs, db.JobTypeTEMPLATESYNC, args, jobs.DispatchOptions{
		CreatedBy:    optionalCreatedBy(createdBy),
		ResourceType: &resourceType,
		ResourceID:   &templateID,
	})
	if err != nil {
		return RolloutStartResult{}, common.Err("Failed to queue template sync job", "JOB_CREATE_FAILED")
	}
	return RolloutStartResult{NeedsSync: true, SyncJobID: job.ID}, nil
}

func optionalCreatedBy(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func (s *Service) persistPendingRollout(ctx context.Context, groupID string, deployRaw []byte, pending GroupTemplatePendingRollout) error {
	deploy := ParseTemplateDeploy(deployRaw)
	deploy.PendingRollout = &pending
	return s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
	})
}

func (s *Service) beginGradualRollout(ctx context.Context, groupID string, deployRaw []byte, templateID string, revision int) (RolloutStartResult, *common.ServiceError) {
	deploy := ParseTemplateDeploy(deployRaw)
	deploy.PendingRollout = nil
	deploy.Rollout = &GroupTemplateRolloutActive{
		Mode: "gradual", TargetTemplateID: templateID, TargetRevision: revision,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
	}); err != nil {
		return RolloutStartResult{}, common.Err("Failed to start gradual rollout", "UPDATE_ERROR")
	}
	data, err := s.loadGroupData(ctx, groupID)
	if se, ok := err.(*common.ServiceError); ok {
		return RolloutStartResult{}, se
	}
	return RolloutStartResult{Group: &data}, nil
}

func (s *Service) beginFullRollout(ctx context.Context, groupID string, deployRaw []byte, templateID string, revision int, createdBy string) (RolloutStartResult, *common.ServiceError) {
	deploy := ParseTemplateDeploy(deployRaw)
	deploy.PendingRollout = nil
	deploy.Rollout = &GroupTemplateRolloutActive{
		Mode: "full", TargetTemplateID: templateID, TargetRevision: revision,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
	}); err != nil {
		return RolloutStartResult{}, common.Err("Failed to start full rollout", "UPDATE_ERROR")
	}
	scaling := db.GroupStatusSCALING
	_ = s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: groupID, Status: scaling})
	if s.jobs == nil {
		return RolloutStartResult{}, common.Err("Failed to queue full template rollout job", "JOB_CREATE_FAILED")
	}
	args := jobs.GroupTemplateRolloutArgs{GroupID: groupID}
	resourceType := "server_groups"
	job, err := jobs.Enqueue(ctx, s.jobs, db.JobTypeGROUPTEMPLATEROLLOUT, args, jobs.DispatchOptions{
		CreatedBy: optionalCreatedBy(createdBy), ResourceType: &resourceType, ResourceID: &groupID,
	})
	if err != nil {
		return RolloutStartResult{}, common.Err("Failed to queue full template rollout job", "JOB_CREATE_FAILED")
	}
	data, loadErr := s.loadGroupData(ctx, groupID)
	if se, ok := loadErr.(*common.ServiceError); ok {
		return RolloutStartResult{}, se
	}
	return RolloutStartResult{JobID: job.ID, Group: &data}, nil
}

// ResumePendingRollout ports resumePendingRollout.
func (s *Service) ResumePendingRollout(ctx context.Context, groupID string) {
	row, err := s.q.GetServerGroupByID(ctx, groupID)
	if err != nil {
		return
	}
	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	if deploy.PendingRollout == nil || deploy.Rollout != nil {
		return
	}
	pending := *deploy.PendingRollout
	deploy.PendingRollout = nil
	_ = s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
	})
	if pending.Mode == "gradual" {
		_, _ = s.beginGradualRollout(ctx, groupID, marshalTemplateDeploy(deploy), pending.TargetTemplateID, pending.TargetRevision)
		return
	}
	_, _ = s.beginFullRollout(ctx, groupID, marshalTemplateDeploy(deploy), pending.TargetTemplateID, pending.TargetRevision, "")
}

// CompleteRollout ports completeRollout.
func (s *Service) CompleteRollout(ctx context.Context, groupID string, target GroupTemplateRolloutTarget) error {
	next := GroupTemplateDeploy{TemplateID: target.TemplateID, Revision: target.Revision}
	return s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(next),
	})
}

// ExecuteFullRollout ports executeFullRollout (job processor entry).
func (s *Service) ExecuteFullRollout(ctx context.Context, groupID string) (map[string]any, *common.ServiceError) {
	row, err := s.q.GetServerGroupByID(ctx, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.Err("Group not found", "NOT_FOUND")
	}
	if err != nil {
		return nil, common.Err("Full rollout failed", "FETCH_ERROR")
	}
	if row.TemplateRevision == nil {
		return nil, common.Err("Group not found", "NOT_FOUND")
	}
	if s.templates != nil && row.TemplateChecksum != nil {
		if waitErr := s.templates.EnsureSynced(ctx, row.TemplateID, "", 0); waitErr != nil {
			// best-effort; individual servers sync below
			_ = waitErr
		}
	}
	summaries, err := s.q.ListGroupServerSummaries(ctx, &groupID)
	if err != nil {
		return nil, common.Err("Full rollout failed", "FETCH_ERROR")
	}
	deleted, applied := 0, 0
	for _, server := range summaries {
		if server.ManagementType == db.ServerManagementTypeSTANDALONE {
			continue
		}
		if err := s.servers.Delete(ctx, server.ID, true); err != nil {
			return nil, err
		}
		deleted++
	}
	_ = s.CompleteRollout(ctx, groupID, GroupTemplateRolloutTarget{
		TemplateID: row.TemplateID, Revision: int(*row.TemplateRevision),
	})
	scaling := parseScalingJSON(row.Scaling)
	provisioned := 0
	var warning string
	if !scaling.Enabled {
		minInstances := scaling.MinInstances
		if minInstances == 0 {
			warning = "Full rollout completed with no servers reprovisioned (minInstances is 0)"
			_ = s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: groupID, Status: db.GroupStatusPAUSED})
			return map[string]any{"deleted": deleted, "provisioned": provisioned, "applied": applied, "warning": warning}, nil
		}
		scalerRow := db.ListServerGroupsForScalerRow{
			ID: row.ID, Name: row.Name, Type: row.Type, Status: row.Status,
			TemplateID: row.TemplateID, TemplateDeploy: row.TemplateDeploy,
			Scaling: row.Scaling, ServerConfig: row.ServerConfig, NodeSelector: row.NodeSelector,
		}
		for i := 0; i < minInstances; i++ {
			cfg, _ := s.ResolveGroupServerProvision(ctx, row.TemplateID, string(row.Type), row.ServerConfig)
			nodeID, err := s.nodes.SelectNode(ctx, int(cfg.Memory), nodeSelectorFromBytes(row.NodeSelector), cfg.Cores)
			if err != nil || nodeID == "" {
				warning = fmt.Sprintf("Reprovisioned %d of %d servers - no available nodes", provisioned, minInstances)
				break
			}
			if _, createErr := s.CreateGroupManagedServer(ctx, scalerRow, row.Name+"-"+time.Now().Format("150405"), nodeID); createErr != nil {
				warning = fmt.Sprintf("Reprovisioned %d of %d servers - %s", provisioned, minInstances, createErr.Message)
				break
			}
			provisioned++
		}
		_ = s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: groupID, Status: db.GroupStatusACTIVE})
	} else {
		st := db.GroupStatusACTIVE
		if !scaling.Enabled {
			st = db.GroupStatusPAUSED
		}
		_ = s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: groupID, Status: st})
	}
	s.publishUpdated(ctx, groupID)
	return map[string]any{"deleted": deleted, "provisioned": provisioned, "applied": applied, "warning": warning}, nil
}

func nodeSelectorFromBytes(raw []byte) *nodes.NodeSelectorOptions {
	sel := parseNodeSelectorJSON(raw)
	if sel == nil {
		return nil
	}
	return &nodes.NodeSelectorOptions{
		Tags: sel.Tags, ExcludeNodes: sel.ExcludeNodes, PreferredNodes: sel.PreferredNodes,
	}
}
