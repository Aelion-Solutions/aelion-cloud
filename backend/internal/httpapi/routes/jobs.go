package routes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	maxRESTJobAttempts     = 10
	maxRESTJobPriority     = 10
	maxRESTJobPayloadBytes = 64 * 1024
)

// RegisterJobs mounts /api/jobs (ports routes/jobs.ts).
func (d *Deps) RegisterJobs(r chi.Router) {
	if d.Jobs == nil {
		return
	}
	log := applog.With("api")
	disp := d.Jobs

	hasLivePerm := func(r *http.Request, perm string) bool {
		grantable, err := d.grantablePermissions(r)
		if err != nil {
			return false
		}
		return auth.HasPermission(grantableSlice(grantable), perm)
	}

	canReadAllJobs := func(r *http.Request) bool {
		return hasLivePerm(r, "jobs.read.all")
	}

	canManageAllJobs := func(r *http.Request) bool {
		return hasLivePerm(r, "jobs.manage_all")
	}

	r.Route("/jobs", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		r.With(d.Auth.Authorize("jobs.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			limit, offset, ok := parseBoundedPagination(q, 50)
			if !ok {
				respondInvalidPagination(w)
				return
			}
			filter := jobs.JobFilter{
				Type: queryMulti(q, "type"), Status: queryMulti(q, "status"),
				ResourceType: q.Get("resourceType"), ResourceID: q.Get("resourceId"),
				Limit: limit, Offset: offset,
			}
			p := principal(r)
			if canReadAllJobs(r) {
				filter.CreatedBy = q.Get("createdBy")
			} else if p != nil {
				filter.CreatedBy = p.UserID
			}
			rows, err := disp.List(r.Context(), filter)
			if err != nil {
				log.Error("List jobs error", "error", err)
				fetchError(w, "jobs")
				return
			}
			total, countErr := disp.Count(r.Context(), filter)
			if countErr != nil {
				if errors.Is(countErr, pgx.ErrNoRows) {
					total = offset + len(rows)
				} else {
					log.Error("Count jobs error", "error", countErr)
					fetchError(w, "jobs")
					return
				}
			}
			respond.SuccessPaginated(w, rows, respond.PaginationMeta{
				Total:   total,
				Limit:   limit,
				Offset:  offset,
				HasMore: offset+len(rows) < total,
			})
		})

		r.With(d.Auth.Authorize("jobs.read")).Get("/stats", func(w http.ResponseWriter, r *http.Request) {
			if !canReadAllJobs(r) {
				respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: jobs.read.all required")
				return
			}
			stats, err := disp.Stats(r.Context())
			if err != nil {
				fetchError(w, "job statistics")
				return
			}
			respond.Success(w, stats)
		})

		r.With(d.Auth.Authorize("jobs.delete")).Post("/maintenance", func(w http.ResponseWriter, r *http.Request) {
			if !canManageAllJobs(r) {
				respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: jobs.manage_all required")
				return
			}
			var body struct {
				Action          string `json:"action"`
				StaleMinutes    int    `json:"staleMinutes"`
				IncludeTerminal bool   `json:"includeTerminal"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.StaleMinutes <= 0 {
				body.StaleMinutes = 3
			}
			switch body.Action {
			case "recover-tracking":
				n, err := disp.RecoverStaleTracking(r.Context(), body.StaleMinutes)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "MAINTENANCE_FAILED", "Failed to run jobs maintenance action")
					return
				}
				respond.Success(w, map[string]any{"action": body.Action, "recovered": n, "staleMinutes": body.StaleMinutes})
			case "recover-stale":
				n, err := disp.RecoverStaleTracking(r.Context(), body.StaleMinutes)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "MAINTENANCE_FAILED", "Failed to run jobs maintenance action")
					return
				}
				respond.Success(w, map[string]any{
					"action": body.Action, "recovered": n, "processingRecovered": 0,
					"staleMinutes": body.StaleMinutes, "processingStaleMinutes": max(body.StaleMinutes, 35),
				})
			case "clear-terminal":
				cleared, err := disp.ClearTerminal(r.Context())
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "MAINTENANCE_FAILED", "Failed to run jobs maintenance action")
					return
				}
				respond.Success(w, map[string]any{"action": body.Action, "cleared": cleared})
			case "clear-tracking":
				cleared, err := disp.ClearTracking(r.Context(), body.IncludeTerminal)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "MAINTENANCE_FAILED", "Failed to run jobs maintenance action")
					return
				}
				respond.Success(w, map[string]any{"action": body.Action, "cleared": cleared, "includeTerminal": body.IncludeTerminal})
			default:
				respond.ValidationError(w, "Invalid action")
			}
		})

		r.With(d.Auth.Authorize("jobs.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			row, err := disp.Get(r.Context(), chi.URLParam(r, "id"))
			if err != nil {
				if err == pgx.ErrNoRows {
					respond.NotFound(w, "Job")
					return
				}
				fetchError(w, "job")
				return
			}
			p := principal(r)
			if !canReadAllJobs(r) && p != nil {
				createdBy, _ := row["createdBy"].(string)
				if createdBy != p.UserID {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: jobs.read.all required")
					return
				}
			}
			respond.Success(w, row)
		})

		r.With(d.Auth.Authorize("jobs.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Type, ResourceType, ResourceID string
				Payload                        map[string]any
				Priority, MaxAttempts          *int
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Payload != nil {
				if rawPayload, err := json.Marshal(body.Payload); err != nil || len(rawPayload) > maxRESTJobPayloadBytes {
					respond.ValidationError(w, "Job payload exceeds maximum allowed size")
					return
				}
			}
			p := principal(r)
			jobType := db.JobType(body.Type)
			gate := jobs.CreateGateFor(jobType)
			if gate.Executable {
				if p == nil {
					respond.Unauthorized(w, "")
					return
				}
				if !hasLivePerm(r, gate.ExtraPerm) {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: "+gate.ExtraPerm+" required")
					return
				}
				if jobType == db.JobTypeTEMPLATEDEPLOY && !hasLivePerm(r, "templates.read") {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: templates.read required")
					return
				}
				if gate.Scope != jobs.ResourceNone && strings.TrimSpace(body.ResourceID) == "" {
					respond.ValidationError(w, "resourceId is required for "+string(jobType))
					return
				}
				switch gate.Scope {
				case jobs.ResourceServer:
					if !ensureServerAccess(w, r, d.ServersAccess, body.ResourceID, serverssvc.AccessOperator) {
						return
					}
				case jobs.ResourceGroup:
					if !ensureGroupAccess(w, r, d.ServersAccess, body.ResourceID, serverssvc.AccessOperator) {
						return
					}
				}
				if jobType == db.JobTypeTEMPLATEDEPLOY && d.Templates != nil && d.Store != nil && d.Store.Queries != nil {
					templateID, _ := body.Payload["templateId"].(string)
					templateID = strings.TrimSpace(templateID)
					if templateID == "" {
						respond.ValidationError(w, "templateId is required for TEMPLATE_DEPLOY")
						return
					}
					if srv, sErr := d.q().GetServerByID(r.Context(), body.ResourceID); sErr == nil {
						if err := d.Templates.AssertTemplateAccessibleOnNode(r.Context(), templateID, srv.NodeID); err != nil {
							respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Template is not accessible on the target node")
							return
						}
					}
				}
			}
			priority := clampInt(intOr(body.Priority, 5), 0, maxRESTJobPriority)
			maxAttempts := clampInt(intOr(body.MaxAttempts, 3), 1, maxRESTJobAttempts)
			idempotencyKey := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			var createdBy *string
			if p != nil {
				createdBy = &p.UserID
			}
			var messageID *string
			if idempotencyKey != "" {
				messageID = &idempotencyKey
			}
			row, err := d.Jobs.CreateFromREST(r.Context(), jobType, body.Payload, jobs.DispatchOptions{
				Priority: priority, MaxAttempts: maxAttempts,
				ResourceType: strPtrOrNil(body.ResourceType), ResourceID: strPtrOrNil(body.ResourceID),
				CreatedBy: createdBy, MessageID: messageID,
			})
			if err != nil {
				if errors.Is(err, jobs.ErrInvalidPayload) {
					respond.ValidationError(w, err.Error())
					return
				}
				respond.Error(w, http.StatusInternalServerError, "JOB_CREATE_FAILED", "Failed to create job")
				return
			}
			if d.Logs != nil && p != nil {
				_, _ = d.Logs.CreateSystemLog(r.Context(), logs.CreateSystemLogInput{
					Source: "jobs", Level: "info", Message: "Job created: " + string(jobType),
					Context: map[string]any{"jobId": row.ID, "type": jobType, "createdBy": p.UserID},
				})
			}
			rec, _ := disp.Get(r.Context(), row.ID)
			respond.Created(w, rec)
		})

		r.With(d.Auth.Authorize("jobs.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			jobID := chi.URLParam(r, "id")
			existing, err := disp.Get(r.Context(), jobID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.BadRequest(w, "Failed to cancel job - it may not exist or is already completed", "CANCEL_FAILED")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "CANCEL_FAILED", "Failed to cancel job")
				return
			}
			p := principal(r)
			if !canManageAllJobs(r) {
				createdBy, _ := existing["createdBy"].(string)
				if p == nil || createdBy == "" || createdBy != p.UserID {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "You can only cancel your own jobs")
					return
				}
			}
			var by *string
			if p != nil {
				by = &p.UserID
			}
			ok, err := disp.Cancel(r.Context(), jobID, by)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					respond.Error(w, http.StatusBadRequest, "CANCEL_FAILED", "Failed to cancel job - it may not exist or is already completed")
					return
				}
				respond.Error(w, http.StatusInternalServerError, "CANCEL_FAILED", "Failed to cancel job")
				return
			}
			_ = ok
			rec, _ := disp.Get(r.Context(), jobID)
			respond.Success(w, rec)
		})

		r.With(d.Auth.Authorize("jobs.delete")).Post("/cleanup", func(w http.ResponseWriter, r *http.Request) {
			if !canManageAllJobs(r) {
				respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: jobs.manage_all required")
				return
			}
			days, ok := parseOlderThanDays(r.URL.Query(), 30)
			if !ok {
				respond.ValidationError(w, "olderThanDays must be an integer between 1 and 3650")
				return
			}
			n, err := disp.Cleanup(r.Context(), days)
			if err != nil {
				fetchError(w, "jobs")
				return
			}
			respond.Success(w, map[string]any{"deleted": n})
		})
	})
}

func intOr(v *int, def int) int {
	if v == nil {
		return def
	}
	return *v
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
