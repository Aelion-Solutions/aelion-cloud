// Package schedules implements the F3 Scheduled Tasks / Cron Engine:
// pure-Go 5-field cron evaluation with IANA timezone support, HA-safe
// PostgreSQL FOR UPDATE SKIP LOCKED task claiming, fleet/tag/group/server
// action execution, run history, audit trails, and failure alerting.
package schedules

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// TargetType specifies what resource(s) a scheduled task operates on.
type TargetType string

const (
	TargetServer TargetType = "server"
	TargetGroup  TargetType = "group"
	TargetTag    TargetType = "tag"
	TargetFleet  TargetType = "fleet"
)

// ActionType specifies the operational action executed by a scheduled task.
type ActionType string

const (
	ActionGracefulRestart   ActionType = "graceful_restart"
	ActionConsoleCommand    ActionType = "console_command"
	ActionSnapshot          ActionType = "snapshot"
	ActionTemplateRollout   ActionType = "template_rollout"
	ActionPluginUpdateCheck ActionType = "plugin_update_check"
)

// TxBeginner abstracts pgxpool.Pool.Begin for transaction-scoped claiming.
type TxBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// ServerLifecycle is satisfied by *servers.LifecycleService.
type ServerLifecycle interface {
	PerformAction(ctx context.Context, server db.Server, action servers.LifecycleAction) (string, types.ServerStatus, *common.ServiceError)
}

// NodeController is satisfied by *nodes.Manager.
type NodeController interface {
	IsNodeConnected(nodeID string) bool
	SendConsoleCommand(ctx context.Context, nodeID, serverID, command string) bool
	RequestNodeControl(ctx context.Context, nodeID string, build controls.Builder, timeout time.Duration, quiet bool) *nodes.Result
}

// GroupRollouter is satisfied by *groupssvc.Service.
type GroupRollouter interface {
	StartGradualRollout(ctx context.Context, groupID string) (groupssvc.RolloutStartResult, *common.ServiceError)
	StartFullRollout(ctx context.Context, groupID, createdBy string) (groupssvc.RolloutStartResult, *common.ServiceError)
}

// AeroEvacuator is satisfied by *aerosvc.Service.
type AeroEvacuator interface {
	ListAeroPlayers(ctx context.Context, serverID string) ([]aerosvc.AeroPlayerEntry, *common.ServiceError)
	TransferAeroPlayer(ctx context.Context, in aerosvc.AeroTransferPlayerInput) (aerosvc.TransferAeroPlayerResult, *common.ServiceError)
	FindJoinableLobbyGroupForOwner(ctx context.Context, ownerID, excludeGroupID string) (*aerosvc.LobbyTarget, error)
	PushFleetNotify(ctx context.Context, ev servers.FleetNotifyEvent)
}

// PluginChecker is satisfied by *plugins.Service.
type PluginChecker interface {
	PrefetchPackage(ctx context.Context, packageID string, onProgress func(progress int, message string)) ([]plugins.PrefetchResultRow, *common.ServiceError)
}

// AlertEmitter is satisfied by *notifications.Service.
type AlertEmitter interface {
	Emit(ctx context.Context, ev notifications.Event)
}

// TaskResponse is the REST representation of a scheduled task.
type TaskResponse struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	CronExpr   string         `json:"cronExpr"`
	Timezone   string         `json:"timezone"`
	TargetType string         `json:"targetType"`
	TargetID   *string        `json:"targetId,omitempty"`
	Action     string         `json:"action"`
	Payload    map[string]any `json:"payload"`
	Enabled    bool           `json:"enabled"`
	NextRunAt  *string        `json:"nextRunAt,omitempty"`
	LastRunAt  *string        `json:"lastRunAt,omitempty"`
	LastStatus *string        `json:"lastStatus,omitempty"`
	LastError  *string        `json:"lastError,omitempty"`
	CreatedAt  string         `json:"createdAt"`
	UpdatedAt  string         `json:"updatedAt"`
}

// RunResponse is the REST representation of a scheduled task execution run.
type RunResponse struct {
	ID               string  `json:"id"`
	TaskID           string  `json:"taskId"`
	StartedAt        string  `json:"startedAt"`
	FinishedAt       *string `json:"finishedAt,omitempty"`
	Status           string  `json:"status"`
	TargetsTotal     int32   `json:"targetsTotal"`
	TargetsSucceeded int32   `json:"targetsSucceeded"`
	TargetsFailed    int32   `json:"targetsFailed"`
	Output           *string `json:"output,omitempty"`
	Error            *string `json:"error,omitempty"`
	TriggeredBy      string  `json:"triggeredBy"`
}

// CreateInput carries fields for POST /api/schedules.
type CreateInput struct {
	Name       string         `json:"name"`
	CronExpr   string         `json:"cronExpr"`
	Timezone   string         `json:"timezone"`
	TargetType string         `json:"targetType"`
	TargetID   *string        `json:"targetId"`
	Action     string         `json:"action"`
	Payload    map[string]any `json:"payload"`
	Enabled    *bool          `json:"enabled"`
}

// UpdateInput carries partial fields for PATCH /api/schedules/{id}.
type UpdateInput struct {
	Name       *string        `json:"name"`
	CronExpr   *string        `json:"cronExpr"`
	Timezone   *string        `json:"timezone"`
	TargetType *string        `json:"targetType"`
	TargetID   *string        `json:"targetId"`
	HasTarget  bool           `json:"-"`
	Action     *string        `json:"action"`
	Payload    map[string]any `json:"payload"`
	HasPayload bool           `json:"-"`
	Enabled    *bool          `json:"enabled"`
}

// Deps bundles dependencies for the schedules Service.
type Deps struct {
	Queries         *db.Queries
	Pool            TxBeginner
	Nodes           NodeController
	Lifecycle       ServerLifecycle
	Groups          GroupRollouter
	Aero            AeroEvacuator
	Plugins         PluginChecker
	OffsiteUploader servers.OffsiteUploader
	Alerts          AlertEmitter
	Audit           *audit.Logger
	Now             func() time.Time
	Sleep           func(ctx context.Context, d time.Duration) error
}

// Service manages scheduled tasks and runs the 30s cron execution engine.
type Service struct {
	q         *db.Queries
	pool      TxBeginner
	nodes     NodeController
	lifecycle ServerLifecycle
	groups    GroupRollouter
	aero      AeroEvacuator
	plugins   PluginChecker
	uploader  servers.OffsiteUploader
	alerts    AlertEmitter
	audit     *audit.Logger
	leader    *ha.Manager
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration) error
	log       *slog.Logger
}

// SetLeader attaches an optional HA distributed leader manager.
func (s *Service) SetLeader(leader *ha.Manager) {
	if s != nil {
		s.leader = leader
	}
}

// NewService constructs a schedules Service.
func NewService(d Deps) *Service {
	nowFn := d.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sleepFn := d.Sleep
	if sleepFn == nil {
		sleepFn = contextSleep
	}
	return &Service{
		q:         d.Queries,
		pool:      d.Pool,
		nodes:     d.Nodes,
		lifecycle: d.Lifecycle,
		groups:    d.Groups,
		aero:      d.Aero,
		plugins:   d.Plugins,
		uploader:  d.OffsiteUploader,
		alerts:    d.Alerts,
		audit:     d.Audit,
		now:       nowFn,
		sleep:     sleepFn,
		log:       applog.With("schedules"),
	}
}

func contextSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// IsValidTargetType reports whether t is a supported target type.
func IsValidTargetType(t string) bool {
	switch TargetType(strings.ToLower(strings.TrimSpace(t))) {
	case TargetServer, TargetGroup, TargetTag, TargetFleet:
		return true
	default:
		return false
	}
}

// IsValidActionType reports whether a is a supported action type.
func IsValidActionType(a string) bool {
	switch ActionType(strings.ToLower(strings.TrimSpace(a))) {
	case ActionGracefulRestart, ActionConsoleCommand, ActionSnapshot, ActionTemplateRollout, ActionPluginUpdateCheck:
		return true
	default:
		return false
	}
}

// RequiredActionPermission returns the operational RBAC permission required to
// create, update, delete, or trigger a scheduled task with action.
func RequiredActionPermission(action ActionType) string {
	switch ActionType(strings.ToLower(strings.TrimSpace(string(action)))) {
	case ActionConsoleCommand:
		return "servers.console"
	case ActionGracefulRestart, ActionSnapshot:
		return "servers.execute"
	case ActionTemplateRollout:
		return "server_groups.update"
	case ActionPluginUpdateCheck:
		return "settings.update"
	default:
		return ""
	}
}

// List returns all scheduled tasks.
func (s *Service) List(ctx context.Context) ([]TaskResponse, error) {
	rows, err := s.q.ListScheduledTasks(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TaskResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapTask(r))
	}
	return out, nil
}

// Get returns a single scheduled task by ID.
func (s *Service) Get(ctx context.Context, id string) (TaskResponse, *common.ServiceError) {
	row, err := s.q.GetScheduledTaskByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskResponse{}, common.Err("Scheduled task not found", "NOT_FOUND")
	}
	if err != nil {
		return TaskResponse{}, common.Err("Failed to load scheduled task", "FETCH_ERROR")
	}
	return mapTask(row), nil
}

// Create validates and inserts a new scheduled task.
func (s *Service) Create(ctx context.Context, in CreateInput) (TaskResponse, *common.ServiceError) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		return TaskResponse{}, common.Err("Schedule name must be between 1 and 120 characters", "VALIDATION_ERROR")
	}
	targetType := strings.ToLower(strings.TrimSpace(in.TargetType))
	if !IsValidTargetType(targetType) {
		return TaskResponse{}, common.Err("targetType must be server, group, tag, or fleet", "VALIDATION_ERROR")
	}
	var targetID *string
	if in.TargetID != nil && strings.TrimSpace(*in.TargetID) != "" {
		v := strings.TrimSpace(*in.TargetID)
		targetID = &v
	}
	if targetType != string(TargetFleet) && targetID == nil {
		return TaskResponse{}, common.Err("targetId is required when targetType is not fleet", "VALIDATION_ERROR")
	}
	if targetType == string(TargetFleet) {
		targetID = nil
	}

	action := strings.ToLower(strings.TrimSpace(in.Action))
	if !IsValidActionType(action) {
		return TaskResponse{}, common.Err("action must be graceful_restart, console_command, snapshot, template_rollout, or plugin_update_check", "VALIDATION_ERROR")
	}
	if action == string(ActionTemplateRollout) && targetType == string(TargetServer) {
		return TaskResponse{}, common.Err("template_rollout cannot target an individual server; use group, tag, or fleet", "VALIDATION_ERROR")
	}
	if err := validateActionPayload(ActionType(action), in.Payload); err != nil {
		return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}

	_, tz, err := LoadLocation(in.Timezone)
	if err != nil {
		return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	nextRun, err := ComputeNextRun(in.CronExpr, tz, s.now().UTC())
	if err != nil {
		return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	var nextRunPtr *time.Time
	if enabled {
		nextRunPtr = &nextRun
	}

	payloadRaw := marshalPayload(in.Payload)
	row, err := s.q.InsertScheduledTask(ctx, db.InsertScheduledTaskParams{
		ID:          store.NewID(),
		Name:        name,
		CronExpr:    strings.TrimSpace(in.CronExpr),
		Timezone:    tz,
		TargetType:  targetType,
		TargetID:    targetID,
		Action:      action,
		PayloadJson: payloadRaw,
		Enabled:     enabled,
		NextRunAt:   nextRunPtr,
	})
	if err != nil {
		return TaskResponse{}, common.Err("Failed to create scheduled task", "CREATE_ERROR")
	}
	return mapTask(row), nil
}

// Update partially modifies a scheduled task and recomputes next_run_at.
func (s *Service) Update(ctx context.Context, id string, in UpdateInput) (TaskResponse, *common.ServiceError) {
	existing, err := s.q.GetScheduledTaskByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TaskResponse{}, common.Err("Scheduled task not found", "NOT_FOUND")
	}
	if err != nil {
		return TaskResponse{}, common.Err("Failed to load scheduled task", "FETCH_ERROR")
	}

	name := existing.Name
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || len(trimmed) > 120 {
			return TaskResponse{}, common.Err("Schedule name must be between 1 and 120 characters", "VALIDATION_ERROR")
		}
		name = trimmed
	}

	cronExpr := existing.CronExpr
	if in.CronExpr != nil {
		cronExpr = strings.TrimSpace(*in.CronExpr)
	}

	tz := existing.Timezone
	if in.Timezone != nil {
		_, normTZ, err := LoadLocation(*in.Timezone)
		if err != nil {
			return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
		}
		tz = normTZ
	}

	targetType := existing.TargetType
	if in.TargetType != nil {
		tt := strings.ToLower(strings.TrimSpace(*in.TargetType))
		if !IsValidTargetType(tt) {
			return TaskResponse{}, common.Err("targetType must be server, group, tag, or fleet", "VALIDATION_ERROR")
		}
		targetType = tt
	}

	targetID := existing.TargetID
	if in.HasTarget {
		if in.TargetID != nil && strings.TrimSpace(*in.TargetID) != "" {
			v := strings.TrimSpace(*in.TargetID)
			targetID = &v
		} else {
			targetID = nil
		}
	}
	if targetType == string(TargetFleet) {
		targetID = nil
	} else if targetID == nil {
		return TaskResponse{}, common.Err("targetId is required when targetType is not fleet", "VALIDATION_ERROR")
	}

	action := existing.Action
	if in.Action != nil {
		act := strings.ToLower(strings.TrimSpace(*in.Action))
		if !IsValidActionType(act) {
			return TaskResponse{}, common.Err("Invalid scheduled task action", "VALIDATION_ERROR")
		}
		action = act
	}
	if action == string(ActionTemplateRollout) && targetType == string(TargetServer) {
		return TaskResponse{}, common.Err("template_rollout cannot target an individual server; use group, tag, or fleet", "VALIDATION_ERROR")
	}

	payloadMap := parsePayloadMap(existing.PayloadJson)
	if in.HasPayload {
		payloadMap = in.Payload
	}
	if err := validateActionPayload(ActionType(action), payloadMap); err != nil {
		return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}

	enabled := existing.Enabled
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	nextRun, err := ComputeNextRun(cronExpr, tz, s.now().UTC())
	if err != nil {
		return TaskResponse{}, common.Err(err.Error(), "VALIDATION_ERROR")
	}
	var nextRunPtr *time.Time
	if enabled {
		nextRunPtr = &nextRun
	}

	updated, err := s.q.UpdateScheduledTask(ctx, db.UpdateScheduledTaskParams{
		ID:          existing.ID,
		Name:        name,
		CronExpr:    cronExpr,
		Timezone:    tz,
		TargetType:  targetType,
		TargetID:    targetID,
		Action:      action,
		PayloadJson: marshalPayload(payloadMap),
		Enabled:     enabled,
		NextRunAt:   nextRunPtr,
	})
	if err != nil {
		return TaskResponse{}, common.Err("Failed to update scheduled task", "UPDATE_ERROR")
	}
	return mapTask(updated), nil
}

// Delete removes a scheduled task and its run history (via cascade).
func (s *Service) Delete(ctx context.Context, id string) *common.ServiceError {
	n, err := s.q.DeleteScheduledTask(ctx, id)
	if err != nil {
		return common.Err("Failed to delete scheduled task", "DELETE_ERROR")
	}
	if n == 0 {
		return common.Err("Scheduled task not found", "NOT_FOUND")
	}
	return nil
}

// RunNow executes a scheduled task immediately (outside its cron schedule).
func (s *Service) RunNow(ctx context.Context, id, triggeredBy string) (RunResponse, *common.ServiceError) {
	task, err := s.q.GetScheduledTaskByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return RunResponse{}, common.Err("Scheduled task not found", "NOT_FOUND")
	}
	if err != nil {
		return RunResponse{}, common.Err("Failed to load scheduled task", "FETCH_ERROR")
	}
	if strings.TrimSpace(triggeredBy) == "" {
		triggeredBy = "manual"
	}
	run := s.executeTask(ctx, task, triggeredBy)
	return run, nil
}

// ListRuns returns recent execution runs for taskID (capped 1..200, default 25).
func (s *Service) ListRuns(ctx context.Context, taskID string, limit int32) ([]RunResponse, *common.ServiceError) {
	if _, err := s.q.GetScheduledTaskByID(ctx, taskID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Scheduled task not found", "NOT_FOUND")
		}
		return nil, common.Err("Failed to load scheduled task", "FETCH_ERROR")
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := s.q.ListScheduledTaskRuns(ctx, db.ListScheduledTaskRunsParams{
		TaskID: taskID,
		Limit:  limit,
	})
	if err != nil {
		return nil, common.Err("Failed to list scheduled task runs", "FETCH_ERROR")
	}
	out := make([]RunResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, mapRun(r))
	}
	return out, nil
}

func validateActionPayload(action ActionType, payload map[string]any) error {
	switch action {
	case ActionConsoleCommand:
		cmd, _ := payload["command"].(string)
		if strings.TrimSpace(cmd) == "" {
			return errors.New("console_command action requires a non-empty payload.command")
		}
	case ActionTemplateRollout:
		if mode, ok := payload["mode"].(string); ok && strings.TrimSpace(mode) != "" {
			m := strings.ToLower(strings.TrimSpace(mode))
			if m != "gradual" && m != "full" {
				return errors.New("template_rollout payload.mode must be gradual or full")
			}
		}
	case ActionGracefulRestart:
		if raw, ok := payload["countdownSeconds"]; ok {
			if n, ok := asInt(raw); !ok || n < 0 || n > 600 {
				return errors.New("graceful_restart payload.countdownSeconds must be between 0 and 600")
			}
		}
	}
	return nil
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}

func marshalPayload(m map[string]any) []byte {
	if len(m) == 0 {
		return []byte("{}")
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return []byte("{}")
	}
	return raw
}

func parsePayloadMap(raw []byte) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func mapTask(row db.ScheduledTask) TaskResponse {
	resp := TaskResponse{
		ID:         row.ID,
		Name:       row.Name,
		CronExpr:   row.CronExpr,
		Timezone:   row.Timezone,
		TargetType: row.TargetType,
		TargetID:   row.TargetID,
		Action:     row.Action,
		Payload:    parsePayloadMap(row.PayloadJson),
		Enabled:    row.Enabled,
		LastStatus: row.LastStatus,
		LastError:  row.LastError,
		CreatedAt:  row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:  row.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if row.NextRunAt != nil {
		s := row.NextRunAt.UTC().Format(time.RFC3339)
		resp.NextRunAt = &s
	}
	if row.LastRunAt != nil {
		s := row.LastRunAt.UTC().Format(time.RFC3339)
		resp.LastRunAt = &s
	}
	return resp
}

func mapRun(row db.ScheduledTaskRun) RunResponse {
	resp := RunResponse{
		ID:               row.ID,
		TaskID:           row.TaskID,
		StartedAt:        row.StartedAt.UTC().Format(time.RFC3339),
		Status:           row.Status,
		TargetsTotal:     row.TargetsTotal,
		TargetsSucceeded: row.TargetsSucceeded,
		TargetsFailed:    row.TargetsFailed,
		Output:           row.Output,
		Error:            row.Error,
		TriggeredBy:      row.TriggeredBy,
	}
	if row.FinishedAt != nil {
		s := row.FinishedAt.UTC().Format(time.RFC3339)
		resp.FinishedAt = &s
	}
	return resp
}

func sanitizeLogField(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}
