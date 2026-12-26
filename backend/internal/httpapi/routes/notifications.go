package routes

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	notifsvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
)

// RegisterNotifications mounts /api/notifications/*.
func (d *Deps) RegisterNotifications(r chi.Router) {
	if d.Notifications == nil {
		return
	}
	svc := d.Notifications

	notifAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil || d.Audit == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "notifications", resourceID, details)
	}

	r.Route("/notifications", func(r chi.Router) {
		// GET /api/notifications/channels
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/channels", func(w http.ResponseWriter, r *http.Request) {
			rows, err := svc.ListChannels(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch notification channels")
				return
			}
			respond.Success(w, rows)
		})

		// POST /api/notifications/channels
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/channels", func(w http.ResponseWriter, r *http.Request) {
			var in notifsvc.CreateChannelInput
			if !decodeJSON(w, r, &in) {
				return
			}
			created, svcErr := svc.CreateChannel(r.Context(), in)
			if svcErr != nil {
				handleNotificationErr(w, svcErr.Code, svcErr.Message)
				return
			}
			notifAudit(r, "create", created.ID, map[string]any{
				"name":        created.Name,
				"type":        created.Type,
				"events":      created.Events,
				"minSeverity": created.MinSeverity,
				"enabled":     created.Enabled,
			})
			respond.Created(w, created)
		})

		// PATCH /api/notifications/channels/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Patch("/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
			var raw map[string]json.RawMessage
			if !decodeJSON(w, r, &raw) {
				return
			}
			in, ok := parseNotificationUpdateInput(raw)
			if !ok {
				respond.ValidationError(w, "Invalid notification channel update payload")
				return
			}
			id := chi.URLParam(r, "id")
			updated, svcErr := svc.UpdateChannel(r.Context(), id, in)
			if svcErr != nil {
				handleNotificationErr(w, svcErr.Code, svcErr.Message)
				return
			}
			notifAudit(r, "update", updated.ID, map[string]any{
				"name":        updated.Name,
				"type":        updated.Type,
				"events":      updated.Events,
				"minSeverity": updated.MinSeverity,
				"enabled":     updated.Enabled,
			})
			respond.Success(w, updated)
		})

		// DELETE /api/notifications/channels/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Delete("/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if svcErr := svc.DeleteChannel(r.Context(), id); svcErr != nil {
				handleNotificationErr(w, svcErr.Code, svcErr.Message)
				return
			}
			notifAudit(r, "delete", id, nil)
			respond.Success(w, map[string]any{"deleted": true})
		})

		// POST /api/notifications/channels/{id}/test
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/channels/{id}/test", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			res, svcErr := svc.TestChannel(r.Context(), id)
			if svcErr != nil {
				handleNotificationErr(w, svcErr.Code, svcErr.Message)
				return
			}
			notifAudit(r, "test", id, map[string]any{
				"delivered":  res.Delivered,
				"statusCode": res.StatusCode,
			})
			respond.Success(w, res)
		})

		// GET /api/notifications/deliveries?limit=50
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/deliveries", func(w http.ResponseWriter, r *http.Request) {
			var limit int32 = 50
			if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
				n, err := strconv.ParseInt(rawLimit, 10, 32)
				if err != nil || n < 1 {
					respond.ValidationError(w, "limit must be a positive integer")
					return
				}
				if n > 500 {
					n = 500
				}
				limit = int32(n)
			}
			rows, err := svc.ListDeliveries(r.Context(), limit)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch notification deliveries")
				return
			}
			respond.Success(w, rows)
		})
	})
}

func parseNotificationUpdateInput(raw map[string]json.RawMessage) (notifsvc.UpdateChannelInput, bool) {
	var in notifsvc.UpdateChannelInput
	if v, ok := raw["name"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.Name = &s
	}
	if v, ok := raw["type"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.Type = &s
	}
	if v, ok := raw["url"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.URL = &s
	}
	if v, ok := raw["secret"]; ok {
		if strings.TrimSpace(string(v)) == "null" {
			in.ClearSecret = true
		} else {
			var s string
			if json.Unmarshal(v, &s) != nil {
				return in, false
			}
			in.Secret = &s
		}
	}
	if v, ok := raw["clearSecret"]; ok {
		var b bool
		if json.Unmarshal(v, &b) != nil {
			return in, false
		}
		in.ClearSecret = b
	}
	if v, ok := raw["events"]; ok {
		var list []string
		if json.Unmarshal(v, &list) != nil {
			return in, false
		}
		in.Events = list
		in.HasEvents = true
	}
	if v, ok := raw["enabled"]; ok {
		var b bool
		if json.Unmarshal(v, &b) != nil {
			return in, false
		}
		in.Enabled = &b
	}
	if v, ok := raw["minSeverity"]; ok {
		var s string
		if json.Unmarshal(v, &s) != nil {
			return in, false
		}
		in.MinSeverity = &s
	}
	if v, ok := raw["cooldownSec"]; ok {
		var n int32
		if json.Unmarshal(v, &n) != nil {
			return in, false
		}
		in.CooldownSec = &n
	}
	return in, true
}

func handleNotificationErr(w http.ResponseWriter, code, message string) {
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
