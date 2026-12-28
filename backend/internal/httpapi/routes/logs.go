package routes

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
)

// RegisterLogs mounts /api/logs (ports routes/logs.ts).
func (d *Deps) RegisterLogs(r chi.Router) {
	if d.Logs == nil {
		return
	}
	log := applog.With("api")
	svc := d.Logs

	r.Route("/logs", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		r.With(d.Auth.Authorize("logs.audit")).Get("/audit", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			limit, offset, ok := parseBoundedPagination(q, 50)
			if !ok {
				respondInvalidPagination(w)
				return
			}
			result, err := svc.GetAuditLogs(r.Context(), logs.AuditFilters{
				UserID: q.Get("userId"), Resource: q.Get("resource"), ResourceID: q.Get("resourceId"),
				Search: q.Get("search"), StartDate: q.Get("startDate"), EndDate: q.Get("endDate"),
				Actions: queryMulti(q, "action"), Limit: limit, Offset: offset,
				SortOrder: q.Get("sortOrder"),
			})
			if err != nil {
				log.Error("Get audit logs error", "error", err)
				fetchError(w, "audit logs")
				return
			}
			respond.SuccessPaginated(w, result, respond.PaginationMeta{
				Total:   result.Total,
				Limit:   result.Limit,
				Offset:  result.Offset,
				HasMore: result.HasMore,
			})
		})

		r.With(d.Auth.Authorize("logs.audit")).Get("/audit/stats", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetAuditStats(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authorize("logs.read")).Get("/system", func(w http.ResponseWriter, r *http.Request) {
			q := r.URL.Query()
			limit, offset, ok := parseBoundedPagination(q, 50)
			if !ok {
				respondInvalidPagination(w)
				return
			}
			result, err := svc.GetSystemLogs(r.Context(), logs.SystemFilters{
				Sources: queryMulti(q, "source"), Levels: queryMulti(q, "level"),
				NodeID: q.Get("nodeId"), ServerID: q.Get("serverId"), Search: q.Get("search"),
				StartDate: q.Get("startDate"), EndDate: q.Get("endDate"),
				Limit: limit, Offset: offset, SortOrder: q.Get("sortOrder"),
			})
			if err != nil {
				log.Error("Get system logs error", "error", err)
				fetchError(w, "system logs")
				return
			}
			respond.SuccessPaginated(w, result, respond.PaginationMeta{
				Total:   result.Total,
				Limit:   result.Limit,
				Offset:  result.Offset,
				HasMore: result.HasMore,
			})
		})

		r.With(d.Auth.Authorize("logs.read")).Get("/system/stats", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.GetSystemLogStats(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authorize("logs.write")).Post("/system", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Source, Level, Message, StackTrace, NodeID, ServerID, UserID, SessionID string
				Context                                                                 map[string]any
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			row, err := svc.CreateSystemLog(r.Context(), logs.CreateSystemLogInput{
				Source: body.Source, Level: body.Level, Message: body.Message, Context: body.Context,
				StackTrace: body.StackTrace, NodeID: body.NodeID, ServerID: body.ServerID,
				UserID: body.UserID, SessionID: body.SessionID,
			})
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				return
			}
			respond.Created(w, row)
		})

		r.With(d.Auth.Authorize("logs.delete")).Delete("/audit", func(w http.ResponseWriter, r *http.Request) {
			days, ok := parseOlderThanDays(r.URL.Query(), 90)
			if !ok {
				respond.ValidationError(w, "olderThanDays must be an integer between 1 and 3650")
				return
			}
			cutoff := time.Now().AddDate(0, 0, -days)
			n, err := svc.DeleteOldAuditLogs(r.Context(), cutoff)
			if err != nil {
				fetchError(w, "audit logs")
				return
			}
			respond.Success(w, map[string]any{"deleted": n})
		})

		r.With(d.Auth.Authorize("logs.delete")).Delete("/system", func(w http.ResponseWriter, r *http.Request) {
			days, ok := parseOlderThanDays(r.URL.Query(), 30)
			if !ok {
				respond.ValidationError(w, "olderThanDays must be an integer between 1 and 3650")
				return
			}
			cutoff := time.Now().AddDate(0, 0, -days)
			n, err := svc.DeleteOldSystemLogs(r.Context(), cutoff)
			if err != nil {
				fetchError(w, "system logs")
				return
			}
			respond.Success(w, map[string]any{"deleted": n})
		})

		r.With(d.Auth.Authorize("logs.audit")).Post("/export", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Format        string `json:"format"`
				IncludeAudit  bool   `json:"includeAudit"`
				IncludeSystem bool   `json:"includeSystem"`
				AuditFilters  logs.AuditFilters
				SystemFilters logs.SystemFilters
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			payload := map[string]any{"exportedAt": time.Now().UTC().Format(time.RFC3339Nano)}
			if body.IncludeAudit {
				body.AuditFilters.Limit = 10000
				if rows, err := svc.GetAuditLogs(r.Context(), body.AuditFilters); err == nil {
					payload["auditLogs"] = rows.Logs
				}
			}
			if body.IncludeSystem {
				grantable, gErr := d.grantablePermissions(r)
				if gErr != nil {
					respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
					return
				}
				if !auth.HasPermission(grantableSlice(grantable), "logs.read") {
					respond.Error(w, http.StatusForbidden, "FORBIDDEN", "Permission denied: logs.read required to export system logs")
					return
				}
				body.SystemFilters.Limit = 10000
				if rows, err := svc.GetSystemLogs(r.Context(), body.SystemFilters); err == nil {
					payload["systemLogs"] = rows.Logs
				}
			}
			if strings.EqualFold(body.Format, "csv") {
				w.Header().Set("Content-Type", "text/csv")
				w.Header().Set("Content-Disposition", `attachment; filename="logs-export.csv"`)
				cw := csv.NewWriter(w)
				_ = cw.Write([]string{"exportedAt", string(mustJSON(payload))})
				cw.Flush()
				return
			}
			respond.Success(w, payload)
		})
	})
}

const (
	minRetentionDays = 1
	maxRetentionDays = 3650
)

// parseOlderThanDays parses an optional olderThanDays query parameter,
// returning defaultDays when omitted and rejecting non-integer, <=0, or >3650
// values so callers cannot accidentally wipe recent or all records.
func parseOlderThanDays(q map[string][]string, defaultDays int) (int, bool) {
	vals, ok := q["olderThanDays"]
	if !ok || len(vals) == 0 || strings.TrimSpace(vals[0]) == "" {
		return defaultDays, true
	}
	n, err := strconv.Atoi(strings.TrimSpace(vals[0]))
	if err != nil || n < minRetentionDays || n > maxRetentionDays {
		return 0, false
	}
	return n, true
}

func queryMulti(q map[string][]string, key string) []string {
	vals := q[key]
	if len(vals) == 0 {
		return nil
	}
	if len(vals) == 1 && strings.Contains(vals[0], ",") {
		return strings.Split(vals[0], ",")
	}
	return vals
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
