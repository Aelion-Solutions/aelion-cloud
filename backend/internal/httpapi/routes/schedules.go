package routes

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	schedsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
)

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
			respond.Success(w, rows)
		})

		// POST /api/schedules
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var in schedsvc.CreateInput
			if !decodeJSON(w, r, &in) {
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
