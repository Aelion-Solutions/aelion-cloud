package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/loops"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	TickInterval         = 30 * time.Second
	claimBatchLimit      = 10
	claimTxTimeout       = 10 * time.Second
	taskExecutionTimeout = 5 * time.Minute
	snapshotCtrlTimeout  = 120 * time.Second
	maxConcurrentTasks   = 4
)

// StartLoop launches the 30s cron scheduler loop.
func (s *Service) StartLoop(ctx context.Context) {
	if s == nil {
		return
	}
	loops.Start(ctx, TickInterval, func(loopCtx context.Context) {
		s.Tick(loopCtx)
	})
	s.log.Info("Scheduled tasks cron loop started", "interval", TickInterval.String())
}

// Tick claims due scheduled tasks via FOR UPDATE SKIP LOCKED, advances their
// next_run_at inside the same transaction, and executes them with bounded concurrency.
func (s *Service) Tick(ctx context.Context) {
	if s == nil || s.q == nil {
		return
	}
	leaseCtx, releaseLease, ok := s.leader.AcquireOrHoldContext(ctx, ha.LockSchedules, ha.TTLSchedules)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx
	claimed, err := s.claimDueTasks(ctx)
	if err != nil {
		s.log.Error("Failed to claim due scheduled tasks", "error", err)
		return
	}
	if len(claimed) == 0 {
		return
	}

	sem := make(chan struct{}, maxConcurrentTasks)
	var wg sync.WaitGroup
	for _, task := range claimed {
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case sem <- struct{}{}:
		}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func(t db.ScheduledTask) {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					s.log.Error("Scheduled task execution panicked", "taskId", sanitizeLogField(t.ID), "panic", r)
				}
			}()
			runCtx, cancel := context.WithTimeout(ctx, taskExecutionTimeout)
			defer cancel()
			s.executeTask(runCtx, t, "schedule")
		}(task)
	}
	wg.Wait()
}

func (s *Service) claimDueTasks(ctx context.Context) ([]db.ScheduledTask, error) {
	now := s.now().UTC()
	claimCtx, cancel := context.WithTimeout(ctx, claimTxTimeout)
	defer cancel()

	// When a Pool is present (production), claim inside a transaction so
	// FOR UPDATE SKIP LOCKED protects multi-panel HA replicas.
	if s.pool != nil {
		tx, err := s.pool.Begin(claimCtx)
		if err != nil {
			return nil, fmt.Errorf("begin claim tx: %w", err)
		}
		defer func() { _ = tx.Rollback(claimCtx) }()
		qtx := s.q.WithTx(tx)
		tasks, err := qtx.ClaimDueScheduledTasks(claimCtx, db.ClaimDueScheduledTasksParams{
			NextRunAt: &now,
			Limit:     claimBatchLimit,
		})
		if err != nil {
			return nil, err
		}
		for _, t := range tasks {
			next, err := ComputeNextRun(t.CronExpr, t.Timezone, now)
			var nextPtr *time.Time
			if err == nil {
				nextPtr = &next
			}
			if err := qtx.AdvanceScheduledTaskNextRun(claimCtx, db.AdvanceScheduledTaskNextRunParams{
				ID:        t.ID,
				NextRunAt: nextPtr,
				LastRunAt: &now,
			}); err != nil {
				return nil, err
			}
		}
		if err := tx.Commit(claimCtx); err != nil {
			return nil, err
		}
		return tasks, nil
	}

	// Fallback when Pool is nil (unit tests using mock DBTX directly).
	tasks, err := s.q.ClaimDueScheduledTasks(claimCtx, db.ClaimDueScheduledTasksParams{
		NextRunAt: &now,
		Limit:     claimBatchLimit,
	})
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		next, err := ComputeNextRun(t.CronExpr, t.Timezone, now)
		var nextPtr *time.Time
		if err == nil {
			nextPtr = &next
		}
		_ = s.q.AdvanceScheduledTaskNextRun(claimCtx, db.AdvanceScheduledTaskNextRunParams{
			ID:        t.ID,
			NextRunAt: nextPtr,
			LastRunAt: &now,
		})
	}
	return tasks, nil
}

type execSummary struct {
	total     int32
	succeeded int32
	failed    int32
	outputs   []string
	errs      []string
}

func (s *Service) executeTask(ctx context.Context, task db.ScheduledTask, triggeredBy string) RunResponse {
	startedAt := s.now().UTC()
	runID := store.NewID()

	runRow, insertErr := s.q.InsertScheduledTaskRun(ctx, db.InsertScheduledTaskRunParams{
		ID:           runID,
		TaskID:       task.ID,
		StartedAt:    startedAt,
		Status:       "running",
		TargetsTotal: 0,
		TriggeredBy:  triggeredBy,
	})
	if insertErr != nil {
		s.log.Warn("Failed to insert scheduled task run record", "taskId", sanitizeLogField(task.ID), "error", insertErr)
	}

	payload := parsePayloadMap(task.PayloadJson)
	var summary execSummary
	switch ActionType(task.Action) {
	case ActionGracefulRestart:
		summary = s.runGracefulRestart(ctx, task, payload)
	case ActionConsoleCommand:
		summary = s.runConsoleCommand(ctx, task, payload)
	case ActionSnapshot:
		summary = s.runSnapshot(ctx, task, payload)
	case ActionTemplateRollout:
		summary = s.runTemplateRollout(ctx, task, payload)
	case ActionPluginUpdateCheck:
		summary = s.runPluginUpdateCheck(ctx, payload)
	default:
		summary.errs = append(summary.errs, fmt.Sprintf("unsupported action %q", task.Action))
	}

	finishedAt := s.now().UTC()
	status := "succeeded"
	switch {
	case len(summary.errs) > 0 && summary.succeeded == 0:
		status = "failed"
	case len(summary.errs) > 0 && summary.succeeded > 0:
		status = "partial"
	}

	var outputPtr *string
	if len(summary.outputs) > 0 {
		joined := strings.Join(summary.outputs, "\n")
		if len(joined) > 4000 {
			joined = joined[:3997] + "..."
		}
		outputPtr = &joined
	}
	var errPtr *string
	if len(summary.errs) > 0 {
		joined := strings.Join(summary.errs, "; ")
		if len(joined) > 2000 {
			joined = joined[:1997] + "..."
		}
		errPtr = &joined
	}

	if insertErr == nil {
		if completed, err := s.q.CompleteScheduledTaskRun(ctx, db.CompleteScheduledTaskRunParams{
			ID:               runID,
			FinishedAt:       &finishedAt,
			Status:           status,
			TargetsTotal:     summary.total,
			TargetsSucceeded: summary.succeeded,
			TargetsFailed:    summary.failed,
			Output:           outputPtr,
			Error:            errPtr,
		}); err == nil {
			runRow = completed
		}
	} else {
		runRow = db.ScheduledTaskRun{
			ID:               runID,
			TaskID:           task.ID,
			StartedAt:        startedAt,
			FinishedAt:       &finishedAt,
			Status:           status,
			TargetsTotal:     summary.total,
			TargetsSucceeded: summary.succeeded,
			TargetsFailed:    summary.failed,
			Output:           outputPtr,
			Error:            errPtr,
			TriggeredBy:      triggeredBy,
		}
	}

	_ = s.q.UpdateScheduledTaskResult(ctx, db.UpdateScheduledTaskResultParams{
		ID:         task.ID,
		LastRunAt:  &finishedAt,
		LastStatus: &status,
		LastError:  errPtr,
	})

	if s.audit != nil {
		s.audit.Log(audit.Entry{
			Username:   triggeredBy,
			Action:     "schedule.run",
			Resource:   "scheduled_tasks",
			ResourceID: task.ID,
			Details: map[string]any{
				"taskName":         task.Name,
				"action":           task.Action,
				"status":           status,
				"targetsTotal":     summary.total,
				"targetsSucceeded": summary.succeeded,
				"targetsFailed":    summary.failed,
				"triggeredBy":      triggeredBy,
			},
		})
	}

	if status != "succeeded" && s.alerts != nil {
		errSummary := "task failed"
		if errPtr != nil {
			errSummary = *errPtr
		}
		s.alerts.Emit(ctx, notifications.Event{
			Type:         notifications.EventScheduleFailed,
			Severity:     notifications.SeverityWarning,
			Title:        "Scheduled Task Failed",
			Message:      fmt.Sprintf("Scheduled task %q (%s) finished with status %s: %s", task.Name, task.Action, status, errSummary),
			ResourceType: "scheduled_task",
			ResourceID:   task.ID,
			Metadata: map[string]any{
				"action":    task.Action,
				"status":    status,
				"failed":    summary.failed,
				"succeeded": summary.succeeded,
			},
			Timestamp: finishedAt,
		})
	}

	return mapRun(runRow)
}

func (s *Service) resolveTargetServers(ctx context.Context, targetType string, targetID *string) ([]db.Server, error) {
	switch TargetType(targetType) {
	case TargetServer:
		if targetID == nil || *targetID == "" {
			return nil, errors.New("missing target server ID")
		}
		srv, err := s.q.GetServerByID(ctx, *targetID)
		if err != nil {
			return nil, fmt.Errorf("load target server: %w", err)
		}
		return []db.Server{srv}, nil
	case TargetGroup:
		if targetID == nil || *targetID == "" {
			return nil, errors.New("missing target group ID")
		}
		return s.q.ListServers(ctx, db.ListServersParams{GroupID: targetID})
	case TargetTag:
		if targetID == nil || *targetID == "" {
			return nil, errors.New("missing target tag ID")
		}
		return s.q.ListServersByTagID(ctx, *targetID)
	case TargetFleet:
		return s.q.ListServers(ctx, db.ListServersParams{})
	default:
		return nil, fmt.Errorf("unsupported target type %q", targetType)
	}
}

func (s *Service) resolveTargetGroupIDs(ctx context.Context, targetType string, targetID *string) ([]string, error) {
	switch TargetType(targetType) {
	case TargetGroup:
		if targetID == nil || *targetID == "" {
			return nil, errors.New("missing target group ID")
		}
		return []string{*targetID}, nil
	case TargetTag:
		if targetID == nil || *targetID == "" {
			return nil, errors.New("missing target tag ID")
		}
		return s.q.ListGroupIDsByTagID(ctx, *targetID)
	case TargetFleet:
		rows, err := s.q.ListServerGroups(ctx, nil)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		return ids, nil
	default:
		return nil, fmt.Errorf("targetType %q cannot resolve groups", targetType)
	}
}

func (s *Service) runGracefulRestart(ctx context.Context, task db.ScheduledTask, payload map[string]any) execSummary {
	var sum execSummary
	srvs, err := s.resolveTargetServers(ctx, task.TargetType, task.TargetID)
	if err != nil {
		sum.failed = 1
		sum.errs = append(sum.errs, err.Error())
		return sum
	}
	sum.total = int32(len(srvs))
	if len(srvs) == 0 {
		sum.outputs = append(sum.outputs, "No matching servers to restart")
		return sum
	}

	countdownSec := 0
	if raw, ok := payload["countdownSeconds"]; ok {
		if n, ok := asInt(raw); ok && n > 0 {
			countdownSec = n
		}
	}
	message, _ := payload["message"].(string)
	if strings.TrimSpace(message) == "" {
		message = "Scheduled server restart starting soon"
	}
	evacuate, _ := payload["evacuatePlayers"].(bool)
	transferGroupID, _ := payload["transferGroupId"].(string)
	restartsPerGroup := map[string]int{}
	for _, srv := range srvs {
		if srv.GroupID != nil {
			restartsPerGroup[*srv.GroupID]++
		}
	}

	for _, srv := range srvs {
		if s.aero != nil {
			s.aero.PushFleetNotify(ctx, servers.FleetNotifyEvent{
				ID: srv.ID, Name: srv.Name, Status: "draining", GroupID: srv.GroupID, OwnerID: srv.OwnerID,
			})
		}
		if countdownSec > 0 && srv.CurrentPlayers > 0 && s.nodes != nil && s.nodes.IsNodeConnected(srv.NodeID) {
			s.nodes.SendConsoleCommand(ctx, srv.NodeID, srv.ID, fmt.Sprintf("say %s (%ds)", message, countdownSec))
			if err := s.sleep(ctx, time.Duration(countdownSec)*time.Second); err != nil {
				sum.failed++
				sum.errs = append(sum.errs, fmt.Sprintf("%s: cancelled during countdown", srv.Name))
				continue
			}
		}
		if evacuate && s.aero != nil && srv.CurrentPlayers > 0 {
			// Other members that restart in this run are no safe place either.
			lobbyFirst := srv.GroupID != nil && restartsPerGroup[*srv.GroupID] > 1
			s.evacuateServerPlayers(ctx, srv, transferGroupID, lobbyFirst)
		}
		if s.lifecycle == nil {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("%s: lifecycle service unavailable", srv.Name))
			continue
		}
		if _, _, svcErr := s.lifecycle.PerformAction(ctx, srv, servers.ActionRestart); svcErr != nil {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("%s: %s", srv.Name, svcErr.Message))
			continue
		}
		sum.succeeded++
		sum.outputs = append(sum.outputs, fmt.Sprintf("Restarted %s (%s)", srv.Name, srv.ID))
	}
	return sum
}

// evacuateServerPlayers moves the players off a server before it restarts: to the given
// group, or to its own group and the lobby, in the order set by lobbyFirst.
func (s *Service) evacuateServerPlayers(ctx context.Context, srv db.Server, explicitGroupID string, lobbyFirst bool) {
	players, svcErr := s.aero.ListAeroPlayers(ctx, srv.ID)
	if svcErr != nil || len(players) == 0 {
		return
	}
	var targets []string
	if explicit := strings.TrimSpace(explicitGroupID); explicit != "" {
		targets = []string{explicit}
	} else {
		ownGroup := ""
		if srv.GroupID != nil && *srv.GroupID != "" {
			ownGroup = *srv.GroupID
			targets = append(targets, ownGroup)
		}
		if srv.OwnerID != nil && *srv.OwnerID != "" {
			if lobby, err := s.aero.FindJoinableLobbyGroupForOwner(ctx, *srv.OwnerID, ownGroup); err == nil && lobby != nil {
				targets = append(targets, lobby.GroupID)
				if lobbyFirst {
					slices.Reverse(targets)
				}
			}
		}
	}
	moved := 0
	for _, p := range players {
		for _, target := range targets {
			if _, err := s.aero.TransferAeroPlayer(ctx, aerosvc.AeroTransferPlayerInput{
				ServerID: srv.ID, UUID: p.UUID, GroupID: target, LeaveServer: true,
			}); err == nil {
				moved++
				break
			}
		}
	}
	if moved > 0 {
		aerosvc.WaitForPlayersToLeave(ctx, s.aero, srv.ID, moved, len(players)-moved)
	}
}

func (s *Service) runConsoleCommand(ctx context.Context, task db.ScheduledTask, payload map[string]any) execSummary {
	var sum execSummary
	cmd, _ := payload["command"].(string)
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		sum.failed = 1
		sum.errs = append(sum.errs, "missing payload.command")
		return sum
	}
	srvs, err := s.resolveTargetServers(ctx, task.TargetType, task.TargetID)
	if err != nil {
		sum.failed = 1
		sum.errs = append(sum.errs, err.Error())
		return sum
	}
	sum.total = int32(len(srvs))
	if len(srvs) == 0 {
		sum.outputs = append(sum.outputs, "No matching servers for console command")
		return sum
	}
	if s.nodes == nil {
		sum.failed = sum.total
		sum.errs = append(sum.errs, "node manager unavailable")
		return sum
	}
	for _, srv := range srvs {
		if !s.nodes.SendConsoleCommand(ctx, srv.NodeID, srv.ID, cmd) {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("%s: node %s unavailable", srv.Name, srv.NodeID))
			continue
		}
		sum.succeeded++
		sum.outputs = append(sum.outputs, fmt.Sprintf("Sent command to %s (%s)", srv.Name, srv.ID))
	}
	return sum
}

func (s *Service) runSnapshot(ctx context.Context, task db.ScheduledTask, payload map[string]any) execSummary {
	var sum execSummary
	srvs, err := s.resolveTargetServers(ctx, task.TargetType, task.TargetID)
	if err != nil {
		sum.failed = 1
		sum.errs = append(sum.errs, err.Error())
		return sum
	}
	sum.total = int32(len(srvs))
	if len(srvs) == 0 {
		sum.outputs = append(sum.outputs, "No matching servers to snapshot")
		return sum
	}
	if s.nodes == nil {
		sum.failed = sum.total
		sum.errs = append(sum.errs, "node manager unavailable")
		return sum
	}

	includeWorlds := boolOrDefault(payload, "includeWorlds", true)
	includeLogs := boolOrDefault(payload, "includeLogs", false)
	includeCache := boolOrDefault(payload, "includeCache", false)
	compressed := boolOrDefault(payload, "compressed", true)

	for _, srv := range srvs {
		res := s.nodes.RequestNodeControl(ctx, srv.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
			ServerId:      srv.ID,
			IncludeWorlds: &includeWorlds,
			IncludeLogs:   &includeLogs,
			IncludeCache:  &includeCache,
			Compressed:    &compressed,
		}), snapshotCtrlTimeout, true)
		if res == nil {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("%s: node unavailable", srv.Name))
			continue
		}
		if !res.Success {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("%s: %s", srv.Name, res.Error))
			continue
		}
		s.recordSnapshotMetadata(ctx, srv, res.Data)
		sum.succeeded++
		sum.outputs = append(sum.outputs, fmt.Sprintf("Created snapshot for %s (%s)", srv.Name, srv.ID))
	}
	return sum
}

func (s *Service) recordSnapshotMetadata(ctx context.Context, srv db.Server, rawData json.RawMessage) {
	if len(rawData) == 0 || s.q == nil {
		return
	}
	var raw map[string]any
	if err := json.Unmarshal(rawData, &raw); err != nil {
		return
	}
	snapshotID, _ := raw["id"].(string)
	if snapshotID == "" {
		return
	}
	sizeBytes := servers.ParseDaemonSnapshotSize(raw["size"])
	var storagePath *string
	if p, ok := raw["path"].(string); ok && p != "" {
		storagePath = &p
	}
	serverName := srv.Name
	if name, ok := raw["serverName"].(string); ok && name != "" {
		serverName = name
	}
	var comp *bool
	if c, ok := raw["compressed"].(bool); ok {
		comp = &c
	}
	metadata, _ := json.Marshal(map[string]any{"source": "scheduled-task", "raw": raw})
	if err := s.q.UpsertServerSnapshot(ctx, db.UpsertServerSnapshotParams{
		ID:              store.NewID(),
		ServerID:        srv.ID,
		NodeID:          srv.NodeID,
		SnapshotID:      snapshotID,
		ServerName:      &serverName,
		BackupCreatedAt: servers.ParseDaemonSnapshotTimestamp(raw["timestamp"]),
		SizeBytes:       sizeBytes,
		Compressed:      comp,
		StoragePath:     storagePath,
		Metadata:        metadata,
	}); err != nil {
		s.log.Warn("Failed to record scheduled snapshot metadata", "serverId", sanitizeLogField(srv.ID), "error", err)
		return
	}
	if s.uploader != nil && srv.SnapshotOffsiteEnabled {
		if err := servers.SyncOffsiteForSnapshot(ctx, s.q, s.uploader, servers.SyncOffsiteInput{
			ServerID:       srv.ID,
			SnapshotID:     snapshotID,
			SourcePath:     storagePath,
			SizeBytes:      sizeBytes,
			OffsiteEnabled: srv.SnapshotOffsiteEnabled,
			OffsiteTarget:  srv.SnapshotOffsiteTarget,
			OffsiteConfig:  srv.SnapshotOffsiteConfig,
		}); err != nil && s.alerts != nil {
			s.alerts.Emit(ctx, notifications.Event{
				Type:         notifications.EventBackupOffsiteFailed,
				Severity:     notifications.SeverityWarning,
				Title:        "Offsite Backup Upload Failed",
				Message:      fmt.Sprintf("Offsite upload for server %s snapshot %s failed: %v", srv.Name, snapshotID, err),
				ResourceType: "server",
				ResourceID:   srv.ID,
				Timestamp:    s.now().UTC(),
			})
		}
	}
}

func (s *Service) runTemplateRollout(ctx context.Context, task db.ScheduledTask, payload map[string]any) execSummary {
	var sum execSummary
	groupIDs, err := s.resolveTargetGroupIDs(ctx, task.TargetType, task.TargetID)
	if err != nil {
		sum.failed = 1
		sum.errs = append(sum.errs, err.Error())
		return sum
	}
	sum.total = int32(len(groupIDs))
	if len(groupIDs) == 0 {
		sum.outputs = append(sum.outputs, "No matching groups for template rollout")
		return sum
	}
	if s.groups == nil {
		sum.failed = sum.total
		sum.errs = append(sum.errs, "groups service unavailable")
		return sum
	}
	mode := "gradual"
	if rawMode, ok := payload["mode"].(string); ok && strings.EqualFold(strings.TrimSpace(rawMode), "full") {
		mode = "full"
	}
	for _, gid := range groupIDs {
		var svcErr *common.ServiceError
		if mode == "full" {
			_, svcErr = s.groups.StartFullRollout(ctx, gid, "")
		} else {
			_, svcErr = s.groups.StartGradualRollout(ctx, gid)
		}
		if svcErr != nil {
			if svcErr.Code == "NO_DRIFT" {
				sum.succeeded++
				sum.outputs = append(sum.outputs, fmt.Sprintf("Group %s already up to date", gid))
				continue
			}
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("group %s: %s", gid, svcErr.Message))
			continue
		}
		sum.succeeded++
		sum.outputs = append(sum.outputs, fmt.Sprintf("Started %s rollout for group %s", mode, gid))
	}
	return sum
}

func (s *Service) runPluginUpdateCheck(ctx context.Context, payload map[string]any) execSummary {
	var sum execSummary
	packages := []string{string(plugins.PackageAero), string(plugins.PackageSigns)}
	if rawList, ok := payload["packageIds"].([]any); ok && len(rawList) > 0 {
		custom := make([]string, 0, len(rawList))
		for _, item := range rawList {
			if str, ok := item.(string); ok && strings.TrimSpace(str) != "" {
				custom = append(custom, strings.TrimSpace(str))
			}
		}
		if len(custom) > 0 {
			packages = custom
		}
	}
	sum.total = int32(len(packages))
	if s.plugins == nil {
		sum.failed = sum.total
		sum.errs = append(sum.errs, "plugins service unavailable")
		return sum
	}
	for _, pkgID := range packages {
		rows, svcErr := s.plugins.PrefetchPackage(ctx, pkgID, nil)
		if svcErr != nil {
			sum.failed++
			sum.errs = append(sum.errs, fmt.Sprintf("plugin %s: %s", pkgID, svcErr.Message))
			continue
		}
		sum.succeeded++
		sum.outputs = append(sum.outputs, fmt.Sprintf("Checked plugin package %s (%d artifacts)", pkgID, len(rows)))
	}
	return sum
}

func boolOrDefault(m map[string]any, key string, fallback bool) bool {
	if m == nil {
		return fallback
	}
	if v, ok := m[key].(bool); ok {
		return v
	}
	return fallback
}
