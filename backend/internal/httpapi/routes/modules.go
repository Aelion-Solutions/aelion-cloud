package routes

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

func handleModuleServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "PLUGIN_UNKNOWN", "PLUGIN_RELEASE_NOT_FOUND", "AERO_RELEASE_NOT_FOUND":
		respond.Error(w, http.StatusNotFound, err.Code, err.Message)
	case "AERO_GITHUB_HTTP", "AERO_GITHUB_AUTH":
		respond.Error(w, http.StatusBadGateway, err.Code, err.Message)
	default:
		handleServiceErr(w, err)
	}
}

// decodeModuleField reads one field that may be null to remove a list. A missing
// field is an error, so an incomplete request can't remove one by accident.
func decodeModuleField[T any](w http.ResponseWriter, r *http.Request, field string) (value T, ok bool) {
	var body map[string]json.RawMessage
	if !decodeJSON(w, r, &body) {
		return value, false
	}
	raw, present := body[field]
	if !present || json.Unmarshal(raw, &value) != nil {
		validationFailed(w)
		return value, false
	}
	return value, true
}

func (d *Deps) moduleAudit(r *http.Request, action, resource, resourceID string, details map[string]any) {
	if p := principal(r); p != nil && d.Audit != nil {
		d.Audit.FromRequest(r, p.UserID, p.Username, action, resource, resourceID, details)
	}
}

// registerPluginModules mounts the tick list and the approved versions under /api/plugins.
func (d *Deps) registerPluginModules(r chi.Router) {
	// The names are needed by everyone who can edit a list, not only by settings admins.
	r.Get("/modules", func(w http.ResponseWriter, r *http.Request) {
		respond.Success(w, map[string]any{"modules": d.Plugins.ListModuleOptions(r.Context())})
	})

	r.With(d.Auth.Authorize("settings.update")).Put("/modules/{moduleId}/version", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "moduleId")
		var body struct {
			Version string `json:"version"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}
		version, err := d.Plugins.ApproveModuleVersion(r.Context(), id, body.Version, p.UserID)
		if err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		d.moduleAudit(r, "plugins.module_approve", "settings", id, map[string]any{"version": version})
		respond.Success(w, map[string]any{"id": id, "approvedVersion": version})
	})
}

func (d *Deps) registerTemplateModules(r chi.Router) {
	if d.Plugins == nil {
		return
	}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.read")).Get("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		data, err := d.Plugins.GetTemplateModules(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		respond.Success(w, data)
	})

	r.With(d.Auth.Authenticate, d.Auth.Authorize("templates.update")).Put("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		list, ok := decodeModuleField[[]plugins.ModuleEntry](w, r, "modules")
		if !ok {
			return
		}
		data, err := d.Plugins.SetTemplateModules(r.Context(), id, list)
		if err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		d.moduleAudit(r, "update_modules", "templates", id, map[string]any{"modules": data.Modules})
		respond.Success(w, data)
	})
}

func (d *Deps) registerGroupModules(r chi.Router) {
	if d.Plugins == nil {
		return
	}
	load := func(w http.ResponseWriter, r *http.Request, id string) {
		data, err := d.Plugins.GetGroupModules(r.Context(), id, func(ids ...string) map[string]*aero.ModuleReport {
			return d.Aero.ModuleReports(r.Context(), ids...)
		})
		if err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		respond.Success(w, data)
	}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.read")).Get("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		if id, _, ok := requireGroupAccess(w, r, d.ServersAccess, serverssvc.AccessViewer); ok {
			load(w, r, id)
		}
	})

	r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Put("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		id, _, ok := requireGroupAccess(w, r, d.ServersAccess, serverssvc.AccessOperator)
		if !ok {
			return
		}
		overrides, ok := decodeModuleField[*plugins.ModuleOverrides](w, r, "overrides")
		if !ok {
			return
		}
		if err := d.Plugins.SetGroupModules(r.Context(), id, overrides); err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		d.moduleAudit(r, "update_modules", "server_groups", id, map[string]any{"overrides": overrides})
		load(w, r, id)
	})
}

func (d *Deps) registerServerModules(r chi.Router) {
	if d.Plugins == nil {
		return
	}
	load := func(ctx context.Context, w http.ResponseWriter, id string) {
		data, err := d.Plugins.GetServerModules(ctx, id, d.Aero.ModuleReports(ctx, id)[id])
		if err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		respond.Success(w, data)
	}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if ensureServerAccess(w, r, d.ServersAccess, id, serverssvc.AccessViewer) {
			load(r.Context(), w, id)
		}
	})

	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}/modules", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, d.ServersAccess, id, serverssvc.AccessOwner) {
			return
		}
		list, ok := decodeModuleField[[]plugins.ModuleEntry](w, r, "modules")
		if !ok {
			return
		}
		if err := d.Plugins.SetServerModules(r.Context(), id, list); err != nil {
			handleModuleServiceErr(w, err)
			return
		}
		d.moduleAudit(r, "update_modules", "servers", id, map[string]any{"modules": list})
		load(r.Context(), w, id)
	})
}
