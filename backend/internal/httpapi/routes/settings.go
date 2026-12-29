package routes

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
)

var validSettingCategories = map[string]bool{
	"branding": true, "ui": true, "mail": true, "security": true, "servers": true,
	"features": true, "roles": true, "nodes": true, "aero": true, "urls": true,
}

func sanitizeLog(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

func sanitizeLogSlice(items []string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = sanitizeLog(item)
	}
	return out
}

// isSettingValue ports isSettingValue (string | number | boolean | object).
func isSettingValue(v any) bool {
	switch v.(type) {
	case string, float64, bool, map[string]any, []any:
		return true
	default:
		return false
	}
}

// RegisterSettings mounts /api/settings (ports routes/settings.ts).
func (d *Deps) RegisterSettings(r chi.Router) {
	log := applog.With("api")

	r.Route("/settings", func(r chi.Router) {
		// GET /api/settings/public (unauthenticated)
		r.Get("/public", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, d.Settings.Public(r.Context()))
		})

		// GET /api/settings
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			all, err := d.Settings.All(r.Context())
			if err != nil {
				log.Error("Failed to get all settings", "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get settings")
				return
			}
			respond.Success(w, all)
		})

		// GET /api/settings/history
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/history", func(w http.ResponseWriter, r *http.Request) {
			key := r.URL.Query().Get("key")
			category := r.URL.Query().Get("category")
			var limit int32
			if raw := r.URL.Query().Get("limit"); raw != "" {
				if parsed, err := strconv.ParseInt(raw, 10, 32); err == nil && parsed > 0 {
					limit = int32(min(parsed, 500))
				}
			}
			history, err := d.Settings.History(r.Context(), key, category, limit)
			if err != nil {
				log.Error("Failed to get settings history", "error", err)
				fetchError(w, "settings history")
				return
			}
			respond.Success(w, history)
		})

		// GET /api/settings/category/:category
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/category/{category}", func(w http.ResponseWriter, r *http.Request) {
			category := chi.URLParam(r, "category")
			if !validSettingCategories[category] {
				respond.ValidationError(w, "Invalid input")
				return
			}
			values, err := d.Settings.ByCategory(r.Context(), category)
			if err != nil {
				log.Error("Failed to get category settings", "category", sanitizeLog(category), "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get settings")
				return
			}
			respond.Success(w, values)
		})

		// GET /api/settings/roles
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/roles", func(w http.ResponseWriter, r *http.Request) {
			values, err := d.Settings.ByCategory(r.Context(), "roles")
			if err != nil {
				log.Error("Failed to get role permissions", "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get role permissions")
				return
			}
			respond.Success(w, values)
		})

		// PUT /api/settings/roles
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Put("/roles", func(w http.ResponseWriter, r *http.Request) {
			var updates map[string]json.RawMessage
			if !decodeJSON(w, r, &updates) {
				return
			}

			validRoles := map[string]bool{"developerPermissions": true, "operatorPermissions": true, "viewerPermissions": true}
			invalid := []string{}
			for key := range updates {
				if !validRoles[key] {
					invalid = append(invalid, key)
				}
			}
			if len(invalid) > 0 {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid role keys: "+strings.Join(invalid, ", "))
				return
			}

			prefixed := map[string]any{}
			updatedRoles := []string{}
			requestedPerms := []string{}
			for key, raw := range updates {
				var value []string
				if err := json.Unmarshal(raw, &value); err != nil {
					respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Permissions for "+key+" must be an array")
					return
				}
				requestedPerms = append(requestedPerms, value...)
				prefixed["roles."+key] = value
				updatedRoles = append(updatedRoles, key)
			}
			if len(requestedPerms) > 0 && !d.checkGrantable(w, r, requestedPerms) {
				return
			}

			if err := d.Settings.SetMany(r.Context(), prefixed, principal(r).UserID); err != nil {
				log.Error("Failed to update role permissions", "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update role permissions")
				return
			}

			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "settings.roles_update", "settings", "roles", map[string]any{
				"updatedRoles": updatedRoles,
			})
			respond.OK(w, "Role permissions updated")
		})

		// POST /api/settings/test-email
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Post("/test-email", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				To    string `json:"to"`
				Email string `json:"email"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			to := body.To
			if to == "" {
				to = body.Email
			}
			if to == "" || !isValidEmail(to) {
				validationFailed(w)
				return
			}

			mail, err := d.Settings.ByCategory(r.Context(), "mail")
			if err != nil {
				log.Error("Failed to test email", "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to test email configuration")
				return
			}
			if mail["enabled"] != true {
				respond.Error(w, http.StatusBadRequest, "MAIL_DISABLED", "Email is not enabled. Please enable and configure email settings first.")
				return
			}
			host, _ := mail["host"].(string)
			user, _ := mail["user"].(string)
			if host == "" || user == "" {
				respond.Error(w, http.StatusBadRequest, "MAIL_NOT_CONFIGURED", "Email is not fully configured. Please set host and user.")
				return
			}

			result, sendErr := d.Settings.SendTestEmail(r.Context(), to)
			if sendErr != nil {
				code := "EMAIL_SEND_ERROR"
				var emailErr *settings.EmailError
				if errors.As(sendErr, &emailErr) {
					code = emailErr.Code
				}
				respond.Error(w, http.StatusInternalServerError, code, sendErr.Error())
				return
			}
			respond.Success(w, map[string]any{
				"messageId": result.MessageID,
				"message":   "Test email sent successfully",
			})
		})

		// GET /api/settings/database/info
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/database/info", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			userCount, err1 := d.q().CountUsers(ctx)
			serverCount, err2 := d.q().CountServers(ctx)
			nodeCount, err3 := d.q().CountNodes(ctx)
			templateCount, err4 := d.q().CountTemplates(ctx)
			groupCount, err5 := d.q().CountServerGroups(ctx)
			for _, err := range []error{err1, err2, err3, err4, err5} {
				if err != nil {
					log.Error("Failed to get database info", "error", err)
					respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get database info")
					return
				}
			}

			databaseURL := d.Cfg.Database.URL
			databaseType := "sqlite"
			switch {
			case strings.HasPrefix(databaseURL, "mysql://"):
				databaseType = "mysql"
			case strings.HasPrefix(databaseURL, "postgresql://"), strings.HasPrefix(databaseURL, "postgres://"):
				databaseType = "postgresql"
			case strings.HasPrefix(databaseURL, "mongodb://"):
				databaseType = "mongodb"
			}

			respond.Success(w, map[string]any{
				"type": databaseType,
				"stats": map[string]any{
					"users":     userCount,
					"servers":   serverCount,
					"nodes":     nodeCount,
					"templates": templateCount,
					"groups":    groupCount,
				},
			})
		})

		// PUT /api/settings/category/:category
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Put("/category/{category}", func(w http.ResponseWriter, r *http.Request) {
			category := chi.URLParam(r, "category")
			if !validSettingCategories[category] {
				respond.ValidationError(w, "Invalid input")
				return
			}
			var body struct {
				Settings map[string]any `json:"settings"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Settings == nil {
				respond.ValidationError(w, "Invalid input")
				return
			}

			prefixed := map[string]any{}
			keys := []string{}
			for key, value := range body.Settings {
				if !isSettingValue(value) {
					respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Invalid value for "+key)
					return
				}
				prefixed[category+"."+key] = value
				keys = append(keys, key)
			}

			// NOTE: the TS route gates category 'aero' behind the plugin
			// version check (services/plugins). The plugin service is a later
			// phase; the gate is intentionally stubbed until then.

			if err := d.Settings.SetMany(r.Context(), prefixed, principal(r).UserID); err != nil {
				var ve *settings.ValidationError
				if errors.As(err, &ve) {
					respond.ValidationError(w, ve.Error())
					return
				}
				log.Error("Failed to update category settings", "category", sanitizeLog(category), "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update settings")
				return
			}

			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "settings.bulk_update", "settings", category, map[string]any{
				"category": category, "keys": keys,
			})
			log.Info("Settings updated",
				"userId", sanitizeLog(principal(r).UserID),
				"category", sanitizeLog(category),
				"keys", sanitizeLogSlice(keys))
			respond.OK(w, category+" settings updated")
		})

		// PUT /api/settings/:key
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.update")).Put("/{key}", func(w http.ResponseWriter, r *http.Request) {
			key := chi.URLParam(r, "key")
			cat, rest, hasDot := strings.Cut(key, ".")
			if !hasDot || strings.TrimSpace(rest) == "" || (!validSettingCategories[cat] && cat != "plugins") {
				respond.ValidationError(w, "Invalid setting key")
				return
			}
			var body map[string]json.RawMessage
			if !decodeJSON(w, r, &body) {
				return
			}
			raw, ok := body["value"]
			if !ok {
				validationFailed(w)
				return
			}
			var value any
			if err := json.Unmarshal(raw, &value); err != nil || !isSettingValue(value) {
				validationFailed(w)
				return
			}

			if err := d.Settings.Set(r.Context(), key, value, principal(r).UserID); err != nil {
				var ve *settings.ValidationError
				if errors.As(err, &ve) {
					respond.ValidationError(w, ve.Error())
					return
				}
				log.Error("Failed to update setting", "setting", sanitizeLog(key), "error", err)
				respond.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to update setting")
				return
			}

			auditValue := "[complex value]"
			if s, isString := value.(string); isString {
				auditValue = s
			}
			if settings.IsSensitiveKey(key) {
				auditValue = settings.RedactedSecretPlaceholder
			}
			p := principal(r)
			d.Audit.FromRequest(r, p.UserID, p.Username, "settings.update", "settings", key, map[string]any{
				"key": key, "value": auditValue,
			})
			log.Info("Setting updated", "userId", sanitizeLog(principal(r).UserID), "setting", sanitizeLog(key))
			respond.OK(w, "Setting updated")
		})
	})
}
