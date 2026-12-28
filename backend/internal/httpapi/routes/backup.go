package routes

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/backups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/softwareversions"
)

// RegisterBackup mounts /api/backup.
func (d *Deps) RegisterBackup(r chi.Router) {
	if d.Backup == nil {
		return
	}
	log := applog.With("api")
	d.Auth.AttachRedis(d.Redis)
	svc := d.Backup

	r.Route("/backup", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)

		r.With(d.Auth.Authorize("*")).Get("/full", func(w http.ResponseWriter, r *http.Request) {
			p := principal(r)
			data, err := svc.ExportFull(r.Context(), p.Username, p.UserID)
			if err != nil {
				log.Error("Backup creation failed", "error", err)
				respond.Error(w, http.StatusInternalServerError, "BACKUP_ERROR", "Failed to create backup")
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "backup.create", "system", "full_backup", map[string]any{
				"includesUsers": lenSlice(data["users"]), "includesRoles": lenSlice(data["roles"]),
				"includesNodes": lenSlice(data["nodes"]), "includesTemplates": lenSlice(data["templates"]),
				"includesGroups": lenSlice(data["groups"]),
			})
			respond.Success(w, data)
		})

		r.With(d.Auth.Authorize("*")).Post("/restore", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Backup  map[string]any         `json:"backup"`
				Options backups.RestoreOptions `json:"options"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Backup["version"] == nil || body.Backup["exportedAt"] == nil {
				respond.Error(w, http.StatusBadRequest, "INVALID_BACKUP", "Invalid backup file format")
				return
			}
			p := principal(r)
			results, err := svc.Restore(r.Context(), body.Backup, body.Options, p.UserID)
			if err != nil {
				if errors.Is(err, backups.ErrInvalidBackup) {
					respond.Error(w, http.StatusBadRequest, "INVALID_BACKUP", err.Error())
					return
				}
				log.Error("Backup restore failed", "error", err)
				respond.Error(w, http.StatusInternalServerError, "RESTORE_ERROR", "Failed to restore backup")
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "backup.restore", "system", "full_restore", map[string]any{
				"backupVersion": body.Backup["version"], "backupDate": body.Backup["exportedAt"],
				"exportedBy": body.Backup["exportedBy"], "restored": results,
			})
			respond.Success(w, map[string]any{
				"message": "Backup restored successfully", "results": results,
				"warnings": []string{
					"Users were not restored (must be created manually)",
					"Nodes were not restored (must be configured manually)",
				},
			})
		})

		r.With(d.Auth.Authorize("settings.read")).Post("/validate", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Backup map[string]any `json:"backup"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			respond.Success(w, svc.Validate(body.Backup))
		})
	})
}

func lenSlice(v any) int {
	switch t := v.(type) {
	case []any:
		return len(t)
	default:
		return 0
	}
}

// RegisterSoftwareVersions mounts /api/software-versions.
func (d *Deps) RegisterSoftwareVersions(r chi.Router) {
	log := applog.With("api")
	r.Route("/software-versions", func(r chi.Router) {
		r.Get("/{software}", func(w http.ResponseWriter, r *http.Request) {
			software := chi.URLParam(r, "software")
			versions, err := softwareversions.CachedList(r.Context(), d.Redis, software)
			if err != nil {
				log.Error("Software versions fetch failed", "software", software, "error", err)
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch software versions")
				return
			}
			if versions == nil {
				respond.Error(w, http.StatusBadRequest, "INVALID_SOFTWARE", "Unsupported software: "+software)
				return
			}
			respond.Success(w, versions)
		})
	})
}
