package routes

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

// authorizeScheduleOperation enforces action-specific operational RBAC
// permissions AND per-server/per-group/fleet ACLs before creating, updating,
// deleting, or manually triggering a scheduled task.
func (d *Deps) authorizeScheduleOperation(w http.ResponseWriter, r *http.Request, targetType string, targetID *string, action string, payload map[string]any) bool {
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return false
	}

	grantable, err := d.grantablePermissions(r)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
		return false
	}
	callerPerms := grantableSlice(grantable)
	hasWildcard := auth.HasPermission(callerPerms, "*")

	// 1. Require action-specific operational permission (not just settings.update).
	normAction := schedsvc.ActionType(strings.ToLower(strings.TrimSpace(action)))
	if reqPerm := schedsvc.RequiredActionPermission(normAction); reqPerm != "" && !hasWildcard {
		if !auth.HasPermission(callerPerms, reqPerm) {
			respond.Forbidden(w, "Insufficient permissions for scheduled action: "+reqPerm+" required")
			return false
		}
	}

	// 2. Enforce target ACLs (server, group, or fleet/tag).
	normTarget := schedsvc.TargetType(strings.ToLower(strings.TrimSpace(targetType)))
	tid := ""
	if targetID != nil {
		tid = strings.TrimSpace(*targetID)
	}
	switch normTarget {
	case schedsvc.TargetServer:
		if tid == "" {
			return true // let service validation return 400
		}
		if !hasWildcard && !ensureServerAccess(w, r, d.ServersAccess, tid, serverssvc.AccessOperator) {
			return false
		}
	case schedsvc.TargetGroup:
		if tid == "" {
			return true // let service validation return 400
		}
		if !hasWildcard && !ensureGroupAccess(w, r, d.ServersAccess, tid, serverssvc.AccessOperator) {
			return false
		}
	case schedsvc.TargetFleet, schedsvc.TargetTag:
		if !hasWildcard && !auth.HasPermission(callerPerms, "servers.access.all") {
			respond.Forbidden(w, "Fleet and tag schedules require full administrative access")
			return false
		}
	}

	// 3. Validate destination group ACL if graceful_restart specifies transferGroupId.
	if !hasWildcard && normAction == schedsvc.ActionGracefulRestart && payload != nil {
		if rawGroup, ok := payload["transferGroupId"].(string); ok && strings.TrimSpace(rawGroup) != "" {
			if !ensureGroupAccess(w, r, d.ServersAccess, strings.TrimSpace(rawGroup), serverssvc.AccessOperator) {
				return false
			}
		}
	}
	return true
}

func (d *Deps) canReadScheduleTask(r *http.Request, targetType string, targetID *string) (bool, error) {
	p := principal(r)
	if p == nil {
		return false, nil
	}
	grantable, err := d.grantablePermissions(r)
	if err != nil {
		return false, err
	}
	callerPerms := grantableSlice(grantable)
	if auth.HasPermission(callerPerms, "*") || auth.HasPermission(callerPerms, "servers.access.all") {
		return true, nil
	}
	normTarget := schedsvc.TargetType(strings.ToLower(strings.TrimSpace(targetType)))
	tid := ""
	if targetID != nil {
		tid = strings.TrimSpace(*targetID)
	}
	switch normTarget {
	case schedsvc.TargetServer:
		if tid == "" || d.ServersAccess == nil {
			return false, nil
		}
		return d.ServersAccess.CanAccessServer(r.Context(), p.UserID, tid, serverssvc.AccessViewer)
	case schedsvc.TargetGroup:
		if tid == "" || d.ServersAccess == nil {
			return false, nil
		}
		return d.ServersAccess.CanAccessGroup(r.Context(), p.UserID, tid, serverssvc.AccessViewer)
	default:
		return false, nil
	}
}

// RegisterSchedules mounts /api/schedules/*.
func (d *Deps) RegisterSchedules(r chi.Router) {
	if d.Schedules == nil {
		return
	}
	svc := d.Schedules

	schedAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil || d.Audit == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "scheduled_tasks", resourceID, details)
	}

	r.Route("/schedules", func(r chi.Router) {
		// GET /api/schedules
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			rows, err := svc.List(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch scheduled tasks")
				return
			}
			filtered := make([]schedsvc.TaskResponse, 0, len(rows))
			for _, row := range rows {
				allowed, aErr := d.canReadScheduleTask(r, row.TargetType, row.TargetID)
				if aErr != nil {
					respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
					return
				}
				if allowed {
					filtered = append(filtered, row)
				}
			}
			respond.Success(w, filtered)
		})

		// POST /api/schedules
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in schedsvc.CreateInput
			if !decodeJSON(w, r, &in) {
				return
			}
			if !d.authorizeScheduleOperation(w, r, in.TargetType, in.TargetID, in.Action, in.Payload) {
				return
			}
			created, svcErr := svc.Create(r.Context(), in)
			if svcErr != nil {
				handleScheduleErr(w, svcErr.Code, svcErr.Message)
				return
			}
			schedAudit(r, "create", created.ID, map[string]any{
				"name":       created.Name,
				"cronExpr":   created.CronExpr,
				"timezone":   created.Timezone,
				"targetType": created.TargetType,
				"targetId":   created.TargetID,
				"action":     created.Action,
				"enabled":    created.Enabled,
			})
			respond.Created(w, created)
		})

		// PATCH /api/schedules/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Patch("/{id}", func(w http.ResponseWriter, r *http.Request) {
			var raw map[string]json.RawMessage
			if !decodeJSON(w, r, &raw) {
				return
			}
			in, ok := parseScheduleUpdateInput(raw)
			if !ok {
				respond.ValidationError(w, "Invalid scheduled task update payload")
				return
			}
			id := chi.URLParam(r, "id")
			existing, getErr := svc.Get(r.Context(), id)
			if getErr != nil {
				handleScheduleErr(w, getErr.Code, getErr.Message)
				return
			}
			if !d.authorizeScheduleOperation(w, r, existing.TargetType, existing.TargetID, existing.Action, existing.Payload) {
				return
			}
			effTargetType := existing.TargetType
			if in.TargetType != nil {
				effTargetType = *in.TargetType
			}
			effTargetID := existing.TargetID
			if in.HasTarget {
				effTargetID = in.TargetID
			}
			effAction := existing.Action
			if in.Action != nil {
				effAction = *in.Action
			}
			effPayload := existing.Payload
			if in.HasPayload {
				effPayload = in.Payload
			}
			if !d.authorizeScheduleOperation(w, r, effTargetType, effTargetID, effAction, effPayload) {
				return
			}
			updated, svcErr := svc.Update(r.Context(), id, in)
			if svcErr != nil {
				handleScheduleErr(w, svcErr.Code, svcErr.Message)
				return
			}
			schedAudit(r, "update", updated.ID, map[string]any{
				"name":       updated.Name,
				"cronExpr":   updated.CronExpr,
				"timezone":   updated.Timezone,
				"targetType": updated.TargetType,
				"action":     updated.Action,
				"enabled":    updated.Enabled,
			})
			respond.Success(w, updated)
		})

		// DELETE /api/schedules/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, getErr := svc.Get(r.Context(), id)
			if getErr != nil {
				handleScheduleErr(w, getErr.Code, getErr.Message)
				return
			}
			if !d.authorizeScheduleOperation(w, r, existing.TargetType, existing.TargetID, existing.Action, existing.Payload) {
				return
			}
			if svcErr := svc.Delete(r.Context(), id); svcErr != nil {
				handleScheduleErr(w, svcErr.Code, svcErr.Message)
				return
			}
			schedAudit(r, "delete", id, nil)
			respond.Success(w, map[string]any{"deleted": true})
		})

		// POST /api/schedules/{id}/run
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/{id}/run", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, getErr := svc.Get(r.Context(), id)
			if getErr != nil {
				handleScheduleErr(w, getErr.Code, getErr.Message)
				return
			}
			if !d.authorizeScheduleOperation(w, r, existing.TargetType, existing.TargetID, existing.Action, existing.Payload) {
				return
			}
			triggeredBy := "manual"
			if p := principal(r); p != nil && p.Username != "" {
				triggeredBy = "manual:" + p.Username
			}
			run, svcErr := svc.RunNow(r.Context(), id, triggeredBy)
			if svcErr != nil {
				handleScheduleErr(w, svcErr.Code, svcErr.Message)
				return
			}
			schedAudit(r, "run", id, map[string]any{
				"runId":            run.ID,
				"status":           run.Status,
				"targetsTotal":     run.TargetsTotal,
				"targetsSucceeded": run.TargetsSucceeded,
				"targetsFailed":    run.TargetsFailed,
			})
			respond.Success(w, run)
		})

		// GET /api/schedules/{id}/runs?limit=25
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/{id}/runs", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, getErr := svc.Get(r.Context(), id)
			if getErr != nil {
				handleScheduleErr(w, getErr.Code, getErr.Message)
				return
			}
			allowed, aErr := d.canReadScheduleTask(r, existing.TargetType, existing.TargetID)
			if aErr != nil {
				respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
				return
			}
			if !allowed {
				respond.Forbidden(w, "You do not have access to this scheduled task")
				return
			}
			var limit int32 = 25
			if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
				n, err := strconv.ParseInt(rawLimit, 10, 32)
				if err != nil || n < 1 {
					respond.ValidationError(w, "limit must be a positive integer")
					return
				}
				if n > 200 {
					n = 200
				}
				limit = int32(n)
			}
			runs, svcErr := svc.ListRuns(r.Context(), id, limit)
			if svcErr != nil {
				handleScheduleErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, runs)
		})
	})
}

func parseScheduleUpdateInput(raw map[string]json.RawMessage) (schedsvc.UpdateInput, bool) {
	var in schedsvc.UpdateInput
	if v, ok := raw["name"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.Name = &s
	}
	if v, ok := raw["cronExpr"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.CronExpr = &s
	}
	if v, ok := raw["timezone"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.Timezone = &s
	}
	if v, ok := raw["targetType"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.TargetType = &s
	}
	if v, ok := raw["targetId"]; ok {
		in.HasTarget = true
		if strings.TrimSpace(string(v)) != "null" {
			var s string
			if json.Unmarshal(v, &s) != nil {
				return in, false
			}
			in.TargetID = &s
		}
	}
	if v, ok := raw["action"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.Action = &s
	}
	if v, ok := raw["payload"]; ok {
		in.HasPayload = true
		if strings.TrimSpace(string(v)) != "null" {
			var m map[string]any
			if json.Unmarshal(v, &m) != nil {
				return in, false
			}
			in.Payload = m
		}
	}
	if v, ok := raw["enabled"]; ok {
		var b bool
		if json.Unmarshal(v, &b) != nil {
			return in, false
		}
		in.Enabled = &b
	}
	return in, true
}

func handleScheduleErr(w http.ResponseWriter, code, message string) {
	switch code {
	case "NOT_FOUND":
		respond.NotFound(w, strings.TrimSuffix(message, " not found"))
	case "CONFLICT":
		respond.Conflict(w, message)
	case "VALIDATION_ERROR":
		respond.Error(w, http.StatusBadRequest, code, message)
	default:
		respond.Error(w, http.StatusInternalServerError, code, message)
	}
}
