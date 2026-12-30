package groups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const rolloutRollbackTimeout = 5 * time.Second

// templateSyncCache memoizes fleet-wide/template-scoped lookups across groups
// within a single FindAll or loadGroupData request, eliminating N+4 query storms.
type templateSyncCache struct {
	nodesLoaded   bool
	nodesBasic    []db.ListNodesBasicRow
	nodeNameByID  map[string]string
	templatesByID map[string]db.Template
	syncByTpl     map[string]map[string]db.ListTemplateNodeSyncRowsRow
}

func newTemplateSyncCache() *templateSyncCache {
	return &templateSyncCache{
		templatesByID: make(map[string]db.Template),
		syncByTpl:     make(map[string]map[string]db.ListTemplateNodeSyncRowsRow),
	}
}

func (c *templateSyncCache) loadNodesBasic(ctx context.Context, q *db.Queries) ([]db.ListNodesBasicRow, map[string]string, error) {
	if c.nodesLoaded {
		return c.nodesBasic, c.nodeNameByID, nil
	}
	rows, err := q.ListNodesBasic(ctx)
	if err != nil {
		return nil, nil, err
	}
	names := make(map[string]string, len(rows))
	for _, n := range rows {
		names[n.ID] = n.Name
	}
	c.nodesBasic = rows
	c.nodeNameByID = names
	c.nodesLoaded = true
	return c.nodesBasic, c.nodeNameByID, nil
}

func (c *templateSyncCache) loadTemplate(ctx context.Context, q *db.Queries, templateID string) (db.Template, error) {
	if tpl, ok := c.templatesByID[templateID]; ok {
		return tpl, nil
	}
	tpl, err := q.GetTemplateByID(ctx, templateID)
	if err != nil {
		return db.Template{}, err
	}
	c.templatesByID[templateID] = tpl
	return tpl, nil
}

func (c *templateSyncCache) loadSyncByNode(ctx context.Context, q *db.Queries, templateID string) (map[string]db.ListTemplateNodeSyncRowsRow, error) {
	if m, ok := c.syncByTpl[templateID]; ok {
		return m, nil
	}
	rows, err := q.ListTemplateNodeSyncRows(ctx, templateID)
	if err != nil {
		return nil, err
	}
	byNode := make(map[string]db.ListTemplateNodeSyncRowsRow, len(rows))
	for _, row := range rows {
		byNode[row.NodeID] = row
	}
	c.syncByTpl[templateID] = byNode
	return byNode, nil
}

// preloadSync fills the sync state of the templates of rows with one query. When
// it fails, loadSyncByNode still asks per template.
func (c *templateSyncCache) preloadSync(ctx context.Context, q *db.Queries, rows []db.ListServerGroupsRow) {
	syncRows, err := q.ListAllTemplateNodeSyncRows(ctx)
	if err != nil {
		return
	}
	for _, row := range rows {
		if _, ok := c.syncByTpl[row.TemplateID]; !ok {
			c.syncByTpl[row.TemplateID] = map[string]db.ListTemplateNodeSyncRowsRow{}
		}
	}
	for _, row := range syncRows {
		if byNode, ok := c.syncByTpl[row.TemplateID]; ok {
			byNode[row.NodeID] = db.ListTemplateNodeSyncRowsRow(row)
		}
	}
}

func (s *Service) computeGroupTemplateSync(ctx context.Context, groupID, templateID string, checksum *string) (GroupTemplateSync, error) {
	return s.computeGroupTemplateSyncWithCache(ctx, groupID, templateID, checksum, nil, newTemplateSyncCache())
}

func (s *Service) computeGroupTemplateSyncWithCache(
	ctx context.Context,
	groupID, templateID string,
	checksum *string,
	preloadedMemberNodeIDs []string,
	cache *templateSyncCache,
) (GroupTemplateSync, error) {
	required, err := s.resolveRequiredNodeIDsForGroupWithCache(ctx, groupID, templateID, preloadedMemberNodeIDs, cache)
	if err != nil {
		return GroupTemplateSync{}, err
	}
	if len(required) == 0 {
		return GroupTemplateSync{Ready: true, RequiredNodeIDs: []string{}, Nodes: []GroupTemplateSyncNode{}}, nil
	}
	_, nameByID, err := cache.loadNodesBasic(ctx, s.q)
	if err != nil {
		return GroupTemplateSync{}, err
	}
	syncByNode, err := cache.loadSyncByNode(ctx, s.q, templateID)
	if err != nil {
		return GroupTemplateSync{}, err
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
			if row.Status != db.TemplateSyncStateSYNCED || row.Checksum == nil || *row.Checksum != expected {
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
	return s.resolveRequiredNodeIDsForGroupWithCache(ctx, groupID, templateID, nil, newTemplateSyncCache())
}

func (s *Service) resolveRequiredNodeIDsForGroupWithCache(
	ctx context.Context,
	groupID, templateID string,
	preloadedMemberNodeIDs []string,
	cache *templateSyncCache,
) ([]string, error) {
	if len(preloadedMemberNodeIDs) > 0 {
		return preloadedMemberNodeIDs, nil
	}
	if preloadedMemberNodeIDs == nil {
		_, memberNodes, err := s.loadGroupSummariesAndNodes(ctx, groupID)
		if err != nil {
			return nil, err
		}
		if len(memberNodes) > 0 {
			return memberNodes, nil
		}
	}
	tpl, err := cache.loadTemplate(ctx, s.q, templateID)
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
	all, _, err := cache.loadNodesBasic(ctx, s.q)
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
	return s.StartGradualRolloutWithOptions(ctx, groupID, RolloutOptions{})
}

// StartGradualRolloutWithOptions starts a gradual template rollout with optional surge/drain settings.
func (s *Service) StartGradualRolloutWithOptions(ctx context.Context, groupID string, opts RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	return s.startRollout(ctx, groupID, "gradual", "", opts)
}

// StartFullRollout ports startFullRollout.
func (s *Service) StartFullRollout(ctx context.Context, groupID, createdBy string) (RolloutStartResult, *common.ServiceError) {
	return s.StartFullRolloutWithOptions(ctx, groupID, createdBy, RolloutOptions{})
}

// StartFullRolloutWithOptions starts a full template rollout with optional drainPlayers setting.
func (s *Service) StartFullRolloutWithOptions(ctx context.Context, groupID, createdBy string, opts RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	return s.startRollout(ctx, groupID, "full", createdBy, opts)
}

func (s *Service) startRollout(ctx context.Context, groupID, mode, createdBy string, opts RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	var (
		res    RolloutStartResult
		svcErr *common.ServiceError
	)
	// Packing the files can take a while, so it happens before the group is locked.
	if row, err := s.q.GetServerGroupByID(ctx, groupID); err == nil && row.TemplateFileCount != nil && *row.TemplateFileCount > 0 {
		_, _ = s.saveTemplateVersion(ctx, row.TemplateID)
	}
	s.withGroupScalingLock(groupID, func() {
		res, svcErr = s.startRolloutLocked(ctx, groupID, mode, createdBy, opts)
	})
	if svcErr != nil {
		return RolloutStartResult{}, svcErr
	}
	if mode == "gradual" && !res.NeedsSync && s.scaler != nil {
		s.scaler.TriggerForGroup(groupID, "gradual_rollout_started")
	}
	return res, nil
}

func (s *Service) startRolloutLocked(ctx context.Context, groupID, mode, createdBy string, opts RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	row, summaries, _, svcErr := s.validateRolloutPreconditions(ctx, groupID)
	if svcErr != nil {
		return RolloutStartResult{}, svcErr
	}
	if allGroupServersOnVersion(summaries, GroupTemplateRolloutTarget{TemplateID: row.TemplateID, Revision: int(*row.TemplateRevision)}) {
		return s.finishUnneededRollout(ctx, groupID, row)
	}
	// Later edits to the template must not leak into this rollout.
	if revision, err := s.saveTemplateVersion(ctx, row.TemplateID); err == nil && revision > 0 {
		row.TemplateRevision = &revision
	}
	syncResult, syncErr := s.ensureTemplateSyncedForGroup(ctx, groupID, row.TemplateID, createdBy)
	if syncErr != nil {
		return RolloutStartResult{}, syncErr
	}
	if syncResult.NeedsSync {
		pending := GroupTemplatePendingRollout{
			Mode: mode, TargetTemplateID: row.TemplateID,
			TargetRevision: int(*row.TemplateRevision), RequestedAt: time.Now().UTC().Format(time.RFC3339),
			Options: &opts,
		}
		if err := s.persistPendingRollout(ctx, groupID, row.TemplateDeploy, pending); err != nil {
			return RolloutStartResult{}, common.Err("Failed to start rollout", "UPDATE_ERROR")
		}
		return syncResult, nil
	}
	if mode == "gradual" {
		return s.beginGradualRollout(ctx, groupID, row.TemplateDeploy, row.TemplateID, int(*row.TemplateRevision), opts)
	}
	return s.beginFullRollout(ctx, groupID, row.Status, row.TemplateDeploy, row.TemplateID, int(*row.TemplateRevision), createdBy, opts)
}

// allGroupServersOnVersion reports whether a rollout would have nothing to replace
// although the group has servers.
func allGroupServersOnVersion(summaries []db.ListGroupServerSummariesRow, target GroupTemplateRolloutTarget) bool {
	count := 0
	for _, srv := range summaries {
		if srv.ManagementType != db.ServerManagementTypeGROUP {
			continue
		}
		if IsServerStale(srv, target) {
			return false
		}
		count++
	}
	return count > 0
}

// finishUnneededRollout records the version that all servers already run.
func (s *Service) finishUnneededRollout(ctx context.Context, groupID string, row db.GetServerGroupByIDRow) (RolloutStartResult, *common.ServiceError) {
	target := GroupTemplateRolloutTarget{TemplateID: row.TemplateID, Revision: int(*row.TemplateRevision)}
	if err := s.CompleteRollout(ctx, groupID, target, ParseTemplateDeploy(row.TemplateDeploy).Refill); err != nil {
		return RolloutStartResult{}, common.Err("Failed to start rollout", "UPDATE_ERROR")
	}
	data, err := s.loadGroupData(ctx, groupID)
	if err != nil {
		return RolloutStartResult{}, common.Err("Failed to load group", "FETCH_ERROR")
	}
	return RolloutStartResult{Group: &data}, nil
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
	if !sync.Ready && s.templates != nil && anyNodeSyncing(sync) {
		// The sync may have ended without the panel noticing.
		s.templates.SettleFinishedSyncs(ctx, templateID, sync.RequiredNodeIDs)
		if sync, err = s.computeGroupTemplateSync(ctx, groupID, templateID, tpl.Checksum); err != nil {
			return RolloutStartResult{}, common.Err("Failed to check template sync", "FETCH_ERROR")
		}
	}
	if sync.Ready {
		return RolloutStartResult{}, nil
	}
	if anyNodeSyncing(sync) {
		return RolloutStartResult{}, common.Err("Template sync already in progress", "SYNC_IN_PROGRESS")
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

func anyNodeSyncing(sync GroupTemplateSync) bool {
	for _, n := range sync.Nodes {
		if n.Status == "syncing" {
			return true
		}
	}
	return false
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

func (s *Service) beginGradualRollout(ctx context.Context, groupID string, deployRaw []byte, templateID string, revision int, opts RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	deploy := ParseTemplateDeploy(deployRaw)
	deploy.PendingRollout = nil
	maxSurge := opts.MaxSurge
	if maxSurge <= 0 {
		maxSurge = defaultRolloutMaxSurge
	}
	strategy := strings.ToLower(strings.TrimSpace(opts.DrainStrategy))
	if strategy != "passive" && strategy != "transfer" {
		strategy = defaultRolloutDrainStrategy
	}
	timeoutSec := opts.DrainTimeoutSeconds
	if timeoutSec <= 0 {
		timeoutSec = defaultRolloutDrainTimeoutSec
	}
	deploy.Rollout = &GroupTemplateRolloutActive{
		Mode:                "gradual",
		TargetTemplateID:    templateID,
		TargetRevision:      revision,
		StartedAt:           time.Now().UTC().Format(time.RFC3339),
		MaxSurge:            maxSurge,
		DrainStrategy:       strategy,
		DrainTimeoutSeconds: timeoutSec,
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

func (s *Service) beginFullRollout(ctx context.Context, groupID string, prevStatus db.GroupStatus, deployRaw []byte, templateID string, revision int, createdBy string, opts ...RolloutOptions) (RolloutStartResult, *common.ServiceError) {
	if s.jobs == nil {
		return RolloutStartResult{}, common.Err("Failed to queue full template rollout job", "JOB_CREATE_FAILED")
	}
	var drainPlayers *bool
	if len(opts) > 0 && opts[0].DrainPlayers != nil {
		v := *opts[0].DrainPlayers
		drainPlayers = &v
	} else {
		v := true
		drainPlayers = &v
	}
	deploy := ParseTemplateDeploy(deployRaw)
	deploy.PendingRollout = nil
	deploy.Rollout = &GroupTemplateRolloutActive{
		Mode: "full", TargetTemplateID: templateID, TargetRevision: revision,
		StartedAt:    time.Now().UTC().Format(time.RFC3339),
		DrainPlayers: drainPlayers,
	}
	if err := s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
	}); err != nil {
		return RolloutStartResult{}, common.Err("Failed to start full rollout", "UPDATE_ERROR")
	}
	_ = s.q.UpdateServerGroupStatusUnlessPaused(ctx, db.UpdateServerGroupStatusUnlessPausedParams{ID: groupID, Status: db.GroupStatusSCALING})

	args := jobs.GroupTemplateRolloutArgs{GroupID: groupID}
	resourceType := "server_groups"
	job, err := jobs.Enqueue(ctx, s.jobs, db.JobTypeGROUPTEMPLATEROLLOUT, args, jobs.DispatchOptions{
		CreatedBy: optionalCreatedBy(createdBy), ResourceType: &resourceType, ResourceID: &groupID,
	})
	if err != nil {
		s.rollbackFullRolloutState(ctx, groupID, prevStatus, deployRaw)
		return RolloutStartResult{}, common.Err("Failed to queue full template rollout job", "JOB_CREATE_FAILED")
	}
	data, loadErr := s.loadGroupData(ctx, groupID)
	if se, ok := loadErr.(*common.ServiceError); ok {
		return RolloutStartResult{}, se
	}
	return RolloutStartResult{JobID: job.ID, Group: &data}, nil
}

func (s *Service) rollbackFullRolloutState(ctx context.Context, groupID string, prevStatus db.GroupStatus, prevDeployRaw []byte) {
	rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rolloutRollbackTimeout)
	defer cancel()
	safeGroupID := strings.ReplaceAll(strings.ReplaceAll(groupID, "\r", ""), "\n", "")
	if err := s.q.UpdateServerGroupTemplateDeploy(rbCtx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: prevDeployRaw,
	}); err != nil {
		s.log.Error("Failed to roll back template deploy after rollout enqueue failure",
			"source", "groups", "groupId", safeGroupID, "error", err)
	}
	if prevStatus != "" {
		if err := s.q.UpdateServerGroupStatus(rbCtx, db.UpdateServerGroupStatusParams{
			ID: groupID, Status: prevStatus,
		}); err != nil {
			safeStatus := strings.ReplaceAll(strings.ReplaceAll(string(prevStatus), "\r", ""), "\n", "")
			s.log.Error("Failed to roll back group status after rollout enqueue failure",
				"source", "groups", "groupId", safeGroupID, "status", safeStatus, "error", err)
		}
	}
}

// ResumePendingRollout starts the rollout that waited for a template sync.
func (s *Service) ResumePendingRollout(ctx context.Context, groupID string) {
	startedGradual := false
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if err != nil {
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.PendingRollout == nil || deploy.Rollout != nil {
			return
		}
		pending := *deploy.PendingRollout
		opts := RolloutOptions{}
		if pending.Options != nil {
			opts = *pending.Options
		}
		if HasActiveCapacityDrain(row.Scaling) {
			s.dropPendingRolloutLocked(ctx, row, "Rollout not started: the group is being drained")
			return
		}
		var svcErr *common.ServiceError
		if pending.Mode == "gradual" {
			_, svcErr = s.beginGradualRollout(ctx, groupID, row.TemplateDeploy, pending.TargetTemplateID, pending.TargetRevision, opts)
			startedGradual = svcErr == nil
		} else {
			_, svcErr = s.beginFullRollout(ctx, groupID, row.Status, row.TemplateDeploy, pending.TargetTemplateID, pending.TargetRevision, "", opts)
		}
		if svcErr != nil {
			s.dropPendingRolloutLocked(ctx, row, "Rollout not started: "+svcErr.Message)
		}
	})
	if startedGradual && s.scaler != nil {
		s.scaler.TriggerForGroup(groupID, "gradual_rollout_started")
	}
	s.publishUpdated(ctx, groupID)
}

// FailPendingRollout drops a rollout whose template sync failed.
func (s *Service) FailPendingRollout(ctx context.Context, groupID, reason string) {
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if err != nil || ParseTemplateDeploy(row.TemplateDeploy).PendingRollout == nil {
			return
		}
		s.dropPendingRolloutLocked(ctx, row, "Rollout not started, the template could not be synced: "+reason)
	})
	s.publishUpdated(ctx, groupID)
}

func (s *Service) dropPendingRolloutLocked(ctx context.Context, row db.GetServerGroupByIDRow, message string) {
	deploy := ParseTemplateDeploy(row.TemplateDeploy)
	deploy.PendingRollout = nil
	_ = s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: row.ID, TemplateDeploy: marshalTemplateDeploy(deploy),
	})
	_ = s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
		ID: row.ID, Scaling: patchScalingLastScaleEvent(row.Scaling, parseScalingJSON(row.Scaling), GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "error", Message: message,
		}),
	})
}

// CancelRollout cleanly aborts any active or pending template rollout on a group.
func (s *Service) CancelRollout(ctx context.Context, groupID string) (Data, *common.ServiceError) {
	var (
		svcErr    *common.ServiceError
		cancelled GroupTemplateRolloutActive
	)
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if errors.Is(err, pgx.ErrNoRows) {
			svcErr = common.Err("Group not found", "NOT_FOUND")
			return
		}
		if err != nil {
			svcErr = common.Err("Failed to load group", "FETCH_ERROR")
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.Rollout == nil && deploy.PendingRollout == nil {
			svcErr = common.Err("No active template rollout to cancel", "NO_ACTIVE_ROLLOUT")
			return
		}
		if deploy.Rollout != nil {
			cancelled = *deploy.Rollout
		}
		deploy.Rollout = nil
		deploy.PendingRollout = nil
		deploy.Refill = s.refillAfterRollout(ctx, groupID, deploy.Refill, cancelled)
		if err := s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
			ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
		}); err != nil {
			svcErr = common.Err("Failed to cancel template rollout", "UPDATE_ERROR")
			return
		}
		scaling := parseScalingJSON(row.Scaling)
		scaling.LastScaleEvent = &GroupScaleEvent{
			At:      time.Now().UTC().Format(time.RFC3339),
			Action:  "hold",
			Message: s.cancelledRolloutMessage(ctx, groupID, deploy, cancelled),
		}
		if cancelled.ConsecutiveSurgeFailures > 0 {
			scaling.HealCircuitOpen = false
		}
		_ = s.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
			ID: groupID, Scaling: marshalScaling(scaling),
		})
		if row.Status == db.GroupStatusSCALING || (row.Status == db.GroupStatusERROR && cancelled.ConsecutiveSurgeFailures > 0) {
			_ = s.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{
				ID: groupID, Status: resolveStatusForScaling(scaling.Enabled),
			})
		}
	})
	if svcErr != nil {
		return Data{}, svcErr
	}
	s.cleanUpCancelledRollout(ctx, groupID, cancelled)
	data, loadErr := s.loadGroupData(ctx, groupID)
	if loadErr != nil {
		if se, ok := loadErr.(*common.ServiceError); ok {
			return Data{}, se
		}
		return Data{}, common.Err("Failed to load group after cancelling rollout", "FETCH_ERROR")
	}
	s.publisher.PublishGroupUpdated(data)
	return data, nil
}

func (s *Service) cancelledRolloutMessage(ctx context.Context, groupID string, deploy GroupTemplateDeploy, cancelled GroupTemplateRolloutActive) string {
	msg := "Template rollout cancelled"
	if cancelled.TargetTemplateID == "" || deploy.TemplateID == "" {
		return msg
	}
	members, err := s.q.ListGroupServerSummaries(ctx, &groupID)
	if err != nil {
		return msg
	}
	replaced := 0
	target := GroupTemplateRolloutTarget{TemplateID: cancelled.TargetTemplateID, Revision: cancelled.TargetRevision}
	for _, srv := range members {
		if srv.ID != cancelled.SurgeServerID && srv.ManagementType == db.ServerManagementTypeGROUP && !IsServerStale(srv, target) {
			replaced++
		}
	}
	msg += fmt.Sprintf(". New servers use version %d again", deploy.Revision)
	if replaced > 0 {
		msg += fmt.Sprintf(", %d server(s) already run version %d. Stop them to go back completely", replaced, cancelled.TargetRevision)
	}
	return msg
}

// cleanUpCancelledRollout removes a replacement that has not started yet and opens
// a server that was being emptied for players again. It returns the removed server.
func (s *Service) cleanUpCancelledRollout(ctx context.Context, groupID string, cancelled GroupTemplateRolloutActive) (removedServerID string) {
	if cancelled.SurgeServerID != "" {
		if srv, err := s.q.GetServerByID(ctx, cancelled.SurgeServerID); err == nil && srv.Status != db.ServerStatusRUNNING && srv.CurrentPlayers == 0 {
			if svcErr := s.servers.Delete(ctx, srv.ID, true); svcErr != nil {
				safeGroupID := strings.ReplaceAll(strings.ReplaceAll(groupID, "\r", ""), "\n", "")
				s.log.Warn("Failed to remove the replacement of a cancelled rollout",
					"source", "groups", "groupId", safeGroupID, "serverId", srv.ID, "error", svcErr.Message)
			} else {
				removedServerID = srv.ID
			}
		}
	}
	if cancelled.DrainingServerID != "" {
		if srv, err := s.q.GetServerByID(ctx, cancelled.DrainingServerID); err == nil && srv.Status == db.ServerStatusRUNNING {
			s.notifyServerStatus(ctx, srv.ID, srv.Name, groupID, "running", srv.OwnerID)
		}
	}
	if s.scaler != nil {
		if cancelled.ConsecutiveSurgeFailures > 0 {
			s.scaler.ResetHealCircuit(groupID)
		}
		s.scaler.TriggerForGroup(groupID, "rollout_cancelled")
	}
	return removedServerID
}

// completeActiveRollout records the new version unless the rollout was cancelled.
func (s *Service) completeActiveRollout(ctx context.Context, groupID string, rollout *GroupTemplateRolloutActive, target GroupTemplateRolloutTarget) (bool, error) {
	completed := false
	var err error
	s.withGroupScalingLock(groupID, func() {
		if !s.isRolloutStillActive(ctx, groupID, rollout) {
			return
		}
		var refill *GroupRefill
		if rollout.Mode == "gradual" {
			row, getErr := s.q.GetServerGroupByID(ctx, groupID)
			if err = getErr; err != nil {
				return
			}
			refill = s.refillAfterRollout(ctx, groupID, ParseTemplateDeploy(row.TemplateDeploy).Refill, *rollout)
		}
		if err = s.CompleteRollout(ctx, groupID, target, refill); err == nil {
			completed = true
		}
	})
	if completed && s.templates != nil {
		s.templates.PruneRevisions(ctx, target.TemplateID)
	}
	return completed, err
}

// CompleteRollout records the new version, and the servers the group still misses.
func (s *Service) CompleteRollout(ctx context.Context, groupID string, target GroupTemplateRolloutTarget, refill *GroupRefill) error {
	next := GroupTemplateDeploy{TemplateID: target.TemplateID, Revision: target.Revision, Refill: refill}
	return s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
		ID: groupID, TemplateDeploy: marshalTemplateDeploy(next),
	})
}

// fullRolloutNodeWait is how long a full rollout waits for its nodes. A job that
// continues after a panel restart runs before they have connected again.
var fullRolloutNodeWait = scalerNodeConnectTimeout

// waitUntil polls until ok reports true, the deadline passes or ctx ends.
func waitUntil(ctx context.Context, deadline time.Time, ok func() bool) bool {
	for {
		if ok() {
			return true
		}
		left := time.Until(deadline)
		if left <= 0 {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(min(left, 2*time.Second)):
		}
	}
}

// AbandonFullRollout ends a full rollout whose job failed for good. The group keeps its
// old version and the scaler brings back the servers that are missing. The job's
// context has often ended by now.
func (s *Service) AbandonFullRollout(ctx context.Context, groupID string) {
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rolloutRollbackTimeout)
	defer cancel()
	abandoned := false
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(cleanupCtx, groupID)
		if err != nil {
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.Rollout == nil || deploy.Rollout.Mode != "full" {
			return
		}
		abandoned = true
		if deploy.Rollout.ServersBefore != nil {
			deploy.Refill = &GroupRefill{Servers: *deploy.Rollout.ServersBefore}
		}
		deploy.Rollout = nil
		_ = s.q.UpdateServerGroupTemplateDeploy(cleanupCtx, db.UpdateServerGroupTemplateDeployParams{
			ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
		})
		_ = s.q.UpdateServerGroupStatusUnlessPaused(cleanupCtx, db.UpdateServerGroupStatusUnlessPausedParams{
			ID: groupID, Status: db.GroupStatusERROR,
		})
	})
	if !abandoned {
		return
	}
	if s.scaler != nil {
		s.scaler.TriggerForGroup(groupID, "full_rollout_failed")
	}
	s.publishUpdated(cleanupCtx, groupID)
}

// serversWantedAfterFullRollout is the number of servers a finished rollout has to
// bring back itself. It is 0 when the auto-scaler does that.
func serversWantedAfterFullRollout(row db.GetServerGroupByIDRow, rollout *GroupTemplateRolloutActive) int {
	before := 0
	if rollout.ServersBefore != nil {
		before = *rollout.ServersBefore
	}
	scaling := parseScalingJSON(row.Scaling)
	switch {
	case row.Status == db.GroupStatusPAUSED && HasActiveCapacityDrain(row.Scaling):
		return 0
	case !scaling.Enabled:
		return scaling.MinInstances
	case row.Status == db.GroupStatusPAUSED:
		return before
	}
	return 0
}

// ExecuteFullRollout replaces all servers of a group at once (job processor entry).
// After an error the rollout stays active, so running the job again finishes it.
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
	rollout := ParseTemplateDeploy(row.TemplateDeploy).Rollout
	if rollout == nil || rollout.Mode != "full" {
		// Cancelled before the job started.
		return map[string]any{"cancelled": true, "deleted": 0}, nil
	}
	target := GroupTemplateRolloutTarget{TemplateID: rollout.TargetTemplateID, Revision: rollout.TargetRevision}

	s.syncTemplateForFullRollout(ctx, groupID, row)

	summaries, err := s.q.ListGroupServerSummaries(ctx, &groupID)
	if err != nil {
		return nil, common.Err("Full rollout failed", "FETCH_ERROR")
	}
	if rollout.ServersBefore == nil {
		before := countGroupMembers(summaries)
		if refill := ParseTemplateDeploy(row.TemplateDeploy).Refill; refill != nil {
			before = max(before, refill.Servers)
		}
		rollout.ServersBefore = &before
		if err := s.updateActiveRolloutState(ctx, groupID, *rollout); err != nil && !errors.Is(err, errRolloutNotActive) {
			return nil, common.Err("Full rollout failed", "UPDATE_ERROR")
		}
	}
	deleted, evacuated, cancelled, svcErr := s.deleteServersForFullRollout(ctx, row, rollout, target, summaries)
	if svcErr != nil {
		return nil, svcErr
	}

	provisioned, warning := 0, ""
	if !cancelled {
		if row, err = s.q.GetServerGroupByID(ctx, groupID); err != nil {
			return nil, common.Err("Full rollout failed", "FETCH_ERROR")
		}
		// The rollout ends after the refill, so an interrupted refill continues too.
		provisioned, warning, svcErr = s.refillAfterFullRollout(ctx, row, target, serversWantedAfterFullRollout(row, rollout))
		if svcErr != nil {
			return nil, svcErr
		}
		done, err := s.completeActiveRollout(ctx, groupID, rollout, target)
		if err != nil {
			return nil, common.Err("Full rollout failed", "UPDATE_ERROR")
		}
		cancelled = !done
	}
	if cancelled {
		// Servers may have gone after the cancel had counted what is missing.
		s.requestRefill(ctx, groupID, *rollout)
	}
	scaling := parseScalingJSON(row.Scaling)
	if !scaling.Enabled && !cancelled && scaling.MinInstances == 0 {
		warning = "Full rollout completed with no servers reprovisioned (minInstances is 0)"
	}
	result := map[string]any{"deleted": deleted, "provisioned": provisioned, "applied": 0, "evacuated": evacuated, "warning": warning}
	if cancelled {
		result["cancelled"] = true
	} else {
		_ = s.q.UpdateServerGroupStatusUnlessPaused(ctx, db.UpdateServerGroupStatusUnlessPausedParams{ID: groupID, Status: resolveStatusForScaling(scaling.Enabled)})
	}
	if s.scaler != nil {
		s.scaler.TriggerForGroup(groupID, "full_rollout_finished")
	}
	s.publishUpdated(ctx, groupID)
	return result, nil
}

func countGroupMembers(summaries []db.ListGroupServerSummariesRow) int {
	count := 0
	for _, srv := range summaries {
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			count++
		}
	}
	return count
}

func (s *Service) syncTemplateForFullRollout(ctx context.Context, groupID string, row db.GetServerGroupByIDRow) {
	if s.templates == nil || row.TemplateChecksum == nil {
		return
	}
	requiredNodes, err := s.resolveRequiredNodeIDsForGroup(ctx, groupID, row.TemplateID)
	if err != nil {
		return
	}
	for _, nodeID := range requiredNodes {
		if strings.TrimSpace(nodeID) == "" {
			continue
		}
		// Best effort: every server syncs its template again when it is created.
		_ = s.templates.EnsureSynced(ctx, row.TemplateID, nodeID, 0)
	}
}

// deleteServersForFullRollout removes the group's servers one by one and stops when
// the rollout is cancelled.
func (s *Service) deleteServersForFullRollout(ctx context.Context, row db.GetServerGroupByIDRow, rollout *GroupTemplateRolloutActive, target GroupTemplateRolloutTarget, summaries []db.ListGroupServerSummariesRow) (deleted, evacuated int, cancelled bool, svcErr *common.ServiceError) {
	drainPlayers := rollout.DrainPlayers == nil || *rollout.DrainPlayers
	ownerID := ""
	if row.OwnerID != nil {
		ownerID = *row.OwnerID
	}
	nodesDeadline := time.Now().Add(fullRolloutNodeWait)
	for _, listed := range summaries {
		// Servers on the new version come from an earlier attempt of this rollout.
		if listed.ManagementType == db.ServerManagementTypeSTANDALONE || !IsServerStale(listed, target) {
			continue
		}
		if !s.isRolloutStillActive(ctx, row.ID, rollout) {
			return deleted, evacuated, true, nil
		}
		server, err := s.q.GetServerByID(ctx, listed.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return deleted, evacuated, false, common.Err("Full rollout failed", "FETCH_ERROR")
		}
		// Without its node the server could not be stopped.
		waitUntil(ctx, nodesDeadline, func() bool { return server.NodeID == "" || s.nodes.IsNodeConnected(server.NodeID) })
		if ctx.Err() != nil {
			return deleted, evacuated, false, common.Err("Full rollout was interrupted", "INTERRUPTED")
		}
		if drainPlayers && server.CurrentPlayers > 0 {
			s.notifyServerDraining(ctx, server.ID, server.Name, row.ID, row.OwnerID)
			evacuated += s.emptyServerForFullRollout(ctx, server.ID, row.ID, string(row.Type), ownerID)
		}
		// Waiting and moving players takes time, and the server may be released by now.
		if !s.isRolloutStillActive(ctx, row.ID, rollout) {
			return deleted, evacuated, true, nil
		}
		if err := s.servers.Delete(ctx, server.ID, true); err != nil {
			return deleted, evacuated, false, err
		}
		deleted++
	}
	return deleted, evacuated, false, nil
}

// refillAfterFullRollout creates servers until the group has the wanted number. It
// returns an error only when it was interrupted and should run again.
func (s *Service) refillAfterFullRollout(ctx context.Context, row db.GetServerGroupByIDRow, target GroupTemplateRolloutTarget, wanted int) (provisioned int, warning string, svcErr *common.ServiceError) {
	if wanted <= 0 {
		return 0, "", nil
	}
	members, err := s.q.ListGroupServerSummaries(ctx, &row.ID)
	if err != nil {
		return 0, "", common.Err("Full rollout failed", "FETCH_ERROR")
	}
	count := wanted - countGroupMembers(members)
	group := scalerRowOf(row)
	rollout := ParseTemplateDeploy(row.TemplateDeploy).Rollout
	nodesDeadline := time.Now().Add(fullRolloutNodeWait)
	for i := 0; i < count; i++ {
		if !s.isRolloutStillActive(ctx, row.ID, rollout) && ctx.Err() == nil {
			return provisioned, "", nil
		}
		reason, nodeID := "", ""
		if cfg, err := s.resolveProvisionForTarget(ctx, group, &target); err != nil {
			reason = err.Error()
		} else if !waitUntil(ctx, nodesDeadline, func() bool {
			nodeID, err = s.nodes.SelectNode(ctx, int(cfg.Memory), s.nodeSelectorForTemplate(ctx, row.NodeSelector, target.TemplateID), cfg.Cores)
			return err == nil && nodeID != ""
		}) {
			reason = "no available nodes"
		} else {
			name := fmt.Sprintf("%s-%s-%d", row.Name, strconv.FormatInt(time.Now().UnixMilli(), 36), i+1)
			if _, createErr := s.createGroupServerAtRevision(ctx, group, &target, name, nodeID); createErr != nil {
				reason = createErr.Message
			}
		}
		if ctx.Err() != nil {
			return provisioned, "", common.Err("Full rollout was interrupted", "INTERRUPTED")
		}
		if reason != "" {
			return provisioned, fmt.Sprintf("Reprovisioned %d of %d servers - %s", provisioned, count, reason), nil
		}
		provisioned++
	}
	return provisioned, "", nil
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

// templateAllowedNodes returns the node-id allowlist a template restricts
// placement to, or nil when the template sets none (or has no id).
func (s *Service) templateAllowedNodes(ctx context.Context, templateID string) []string {
	if base, _, ok := templates.ParseRevisionID(templateID); ok {
		templateID = base
	}
	if templateID == "" {
		return nil
	}
	raw, err := s.q.GetTemplateAllowedNodeIDs(ctx, templateID)
	if errors.Is(err, pgx.ErrNoRows) {
		// No allowlist row: the template sets no restriction.
		return nil
	}
	if err != nil {
		// Fail closed: a transient read error must not silently drop the
		// restriction and let placement fall open onto a disallowed (or
		// cross-panel) node. Hold placement this tick with an allowlist that
		// matches no node; the next evaluation retries once the read recovers.
		s.log.Warn("Template allowlist unreadable; holding placement for this template",
			"source", "groups", "templateId", templateID, "error", err)
		return []string{unresolvableAllowlistNodeID}
	}
	return common.StringsFromJSON(raw)
}

// unresolvableAllowlistNodeID is a node id that can never match a real node, so
// an allowlist containing only it makes SelectNode pick nothing. Used to fail
// closed when a template's allowed-node set cannot be read.
const unresolvableAllowlistNodeID = "\x00:allowlist-unresolved"

// nodeSelectorForTemplate builds the placement selector from a group's raw
// NodeSelector and applies the template's allowed-node allowlist, so scaling
// honors a template's node restriction (which SelectNode would otherwise ignore
// now that it can offer nodes across panels).
func (s *Service) nodeSelectorForTemplate(ctx context.Context, raw []byte, templateID string) *nodes.NodeSelectorOptions {
	allowed := s.templateAllowedNodes(ctx, templateID)
	sel := nodeSelectorFromBytes(raw)
	if len(allowed) == 0 {
		return sel
	}
	if sel == nil {
		sel = &nodes.NodeSelectorOptions{}
	}
	sel.AllowedNodes = allowed
	return sel
}
