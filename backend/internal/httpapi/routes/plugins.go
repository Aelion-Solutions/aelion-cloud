package routes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// RegisterPlugins mounts /api/plugins (ports routes/plugins.ts).
func (d *Deps) RegisterPlugins(r chi.Router) {
	if d.Plugins == nil {
		return
	}
	log := applog.With("api")
	svc := d.Plugins

	r.Route("/plugins", func(r chi.Router) {
		r.Use(d.Auth.Authenticate)
		d.registerPluginModules(r)

		r.With(d.Auth.Authorize("settings.read")).Get("/aelion", func(w http.ResponseWriter, r *http.Request) {
			pkgs := plugins.ListPackages()
			out := make([]map[string]any, 0, len(pkgs))
			var aeroStatus any
			for _, pkg := range pkgs {
				row := map[string]any{
					"id": pkg.ID, "displayName": pkg.DisplayName, "description": pkg.Description,
					"role": pkg.Role, "availability": pkg.Availability, "defaultGithubRepo": pkg.DefaultGithubRepo,
					"softwares":  keys(pkg.SoftwareArtifacts),
					"moduleOnly": pkg.ModuleOnly,
					"scope":      svc.GetPackageScope(r.Context(), pkg.ID),
				}
				artifacts := make([]map[string]string, 0)
				for kind, prefix := range pkg.AssetPrefixes {
					artifacts = append(artifacts, map[string]string{"kind": string(kind), "prefix": prefix})
				}
				row["artifacts"] = artifacts
				if pkg.Availability == "available" {
					status, err := svc.GetCacheStatus(r.Context(), pkg.ID)
					if err != nil {
						handleServiceErr(w, err)
						return
					}
					row["status"] = status
					if pkg.ID == plugins.PackageAero {
						aeroStatus = status
					}
				} else {
					row["status"] = nil
				}
				out = append(out, row)
			}
			respond.Success(w, map[string]any{"packages": out, "aero": aeroStatus})
		})

		r.With(d.Auth.Authorize("settings.update")).Post("/aelion/{packageId}/prefetch", func(w http.ResponseWriter, r *http.Request) {
			packageID := plugins.PackageID(chi.URLParam(r, "packageId"))
			if plugins.GetPackage(string(packageID)) == nil {
				respond.Error(w, http.StatusNotFound, "PLUGIN_UNKNOWN", "Unknown or unavailable plugin package")
				return
			}
			p := principal(r)
			var createdBy *string
			if p != nil {
				createdBy = &p.UserID
			}
			row, err := jobs.Enqueue(r.Context(), d.Jobs, db.JobTypePLUGINPREFETCH, jobs.PluginPrefetchArgs{
				PackageID: string(packageID),
			}, jobs.DispatchOptions{
				ResourceType: strPtr("plugin"), ResourceID: strPtr(string(packageID)), CreatedBy: createdBy,
			})
			if err != nil {
				log.Error("Prefetch plugin job failed", "error", err)
				respond.Error(w, http.StatusInternalServerError, "JOB_CREATE_FAILED", "Failed to queue plugin prefetch job")
				return
			}
			if p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.prefetch", "settings", string(packageID), map[string]any{
					"packageId": packageID, "jobId": row.ID,
				})
			}
			respond.Success(w, map[string]any{"jobId": row.ID})
		})

		r.With(d.Auth.Authorize("settings.update")).Delete("/aelion/{packageId}/cache/{version}", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.DeleteCachedVersion(plugins.PackageID(chi.URLParam(r, "packageId")), chi.URLParam(r, "version"))
			if err != nil {
				switch err.Code {
				case "PLUGIN_UNKNOWN", "PLUGIN_CACHE_NOT_FOUND":
					respond.Error(w, http.StatusNotFound, err.Code, err.Message)
				case "PLUGIN_CACHE_VERSION_INVALID":
					respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
				default:
					respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.cache_delete", "settings", string(chi.URLParam(r, "packageId")), data)
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authorize("settings.update")).Delete("/aelion/{packageId}/cache", func(w http.ResponseWriter, r *http.Request) {
			mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
			data, err := svc.ClearCache(r.Context(), plugins.PackageID(chi.URLParam(r, "packageId")), mode)
			if err != nil {
				status := http.StatusInternalServerError
				switch err.Code {
				case "PLUGIN_UNKNOWN":
					status = http.StatusNotFound
				case "PLUGIN_CACHE_MODE_INVALID":
					status = http.StatusBadRequest
				}
				respond.Error(w, status, err.Code, err.Message)
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.cache_clear", "settings", string(chi.URLParam(r, "packageId")), data)
			}
			respond.Success(w, data)
		})

		// PUT /api/plugins/aelion/{packageId}/pin
		r.With(d.Auth.Authorize("settings.update")).Put("/aelion/{packageId}/pin", func(w http.ResponseWriter, r *http.Request) {
			packageID := plugins.PackageID(chi.URLParam(r, "packageId"))
			var body struct {
				Version string `json:"version"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			res, svcErr := svc.SetPackagePin(r.Context(), packageID, body.Version, actorID)
			if svcErr != nil {
				switch svcErr.Code {
				case "PLUGIN_UNKNOWN":
					respond.Error(w, http.StatusNotFound, svcErr.Code, svcErr.Message)
				default:
					handleServiceErr(w, svcErr)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.pin", "settings", string(packageID), map[string]any{
					"packageId": packageID, "pinnedVersion": res.PinnedVersion, "tracking": res.Tracking,
				})
			}
			respond.Success(w, res)
		})

		// PUT /api/plugins/aelion/{packageId}/scope
		r.With(d.Auth.Authorize("settings.update")).Put("/aelion/{packageId}/scope", func(w http.ResponseWriter, r *http.Request) {
			packageID := plugins.PackageID(chi.URLParam(r, "packageId"))
			var body plugins.PluginScope
			if !decodeJSON(w, r, &body) {
				return
			}
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			res, svcErr := svc.SetPackageScope(r.Context(), packageID, body, actorID)
			if svcErr != nil {
				switch svcErr.Code {
				case "PLUGIN_UNKNOWN":
					respond.Error(w, http.StatusNotFound, svcErr.Code, svcErr.Message)
				default:
					handleServiceErr(w, svcErr)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.scope", "settings", string(packageID), map[string]any{
					"packageId": packageID, "mode": res.Scope.Mode,
				})
			}
			respond.Success(w, res)
		})

		// POST /api/plugins/check-updates
		r.With(d.Auth.Authorize("settings.update")).Post("/check-updates", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				AutoPrefetch bool `json:"autoPrefetch"`
			}
			if r.Body != nil {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					validationFailed(w)
					return
				}
			}
			summary := svc.CheckForUpdates(r.Context(), body.AutoPrefetch)
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.check_updates", "settings", "plugins", map[string]any{
					"updatesAvailable": summary.UpdatesAvailable,
					"checkedAt":        summary.CheckedAt,
				})
			}
			respond.Success(w, summary)
		})

		// GET /api/plugins/inventory
		r.With(d.Auth.Authorize("settings.read")).Get("/inventory", func(w http.ResponseWriter, r *http.Request) {
			filter := plugins.InventoryFilter{
				NodeID:   strings.TrimSpace(r.URL.Query().Get("nodeId")),
				ServerID: strings.TrimSpace(r.URL.Query().Get("serverId")),
			}
			inv, svcErr := svc.GetFleetPluginInventory(r.Context(), filter)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			respond.Success(w, inv)
		})

		// POST /api/plugins/{id}/rollback
		r.With(d.Auth.Authorize("settings.update")).Post("/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body plugins.RollbackInput
			if r.Body != nil {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					validationFailed(w)
					return
				}
			}
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			var rolloutFn plugins.RolloutGroupFunc
			if d.Groups != nil {
				rolloutFn = func(ctx context.Context, groupID string) (bool, error) {
					_, rErr := d.Groups.StartGradualRollout(ctx, groupID)
					if rErr != nil {
						return false, errors.New(rErr.Message)
					}
					return true, nil
				}
			}
			res, svcErr := svc.RollbackPlugin(r.Context(), id, body, actorID, rolloutFn)
			if svcErr != nil {
				switch svcErr.Code {
				case "PLUGIN_UNKNOWN", "PLUGIN_CACHE_NOT_FOUND":
					respond.Error(w, http.StatusNotFound, svcErr.Code, svcErr.Message)
				case "NO_PREVIOUS_VERSION":
					respond.Error(w, http.StatusConflict, svcErr.Code, svcErr.Message)
				default:
					handleServiceErr(w, svcErr)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.rollback", "settings", id, map[string]any{
					"id":                    res.ID,
					"previousVersion":       res.PreviousVersion,
					"targetVersion":         res.TargetVersion,
					"rolloutAffectedGroups": body.RolloutAffectedGroups,
				})
			}
			respond.Success(w, res)
		})

		// Operator-configured custom plugin sources (GitHub / Forgejo / Maven; secrets redacted).
		r.With(d.Auth.Authorize("settings.read")).Get("/custom", func(w http.ResponseWriter, r *http.Request) {
			respond.Success(w, map[string]any{"sources": svc.ListCustomSourceViews(r.Context())})
		})

		r.With(d.Auth.Authorize("settings.update")).Post("/custom", func(w http.ResponseWriter, r *http.Request) {
			var body plugins.CustomSource
			if !decodeJSON(w, r, &body) {
				return
			}
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			view, svcErr := svc.CreateCustomSource(r.Context(), body, actorID)
			if svcErr != nil {
				handleServiceErr(w, svcErr)
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_create", "settings", view.ID, map[string]any{
					"sourceId": view.ID, "provider": view.Provider,
				})
			}
			respond.Created(w, map[string]any{"source": view})
		})

		r.With(d.Auth.Authorize("settings.update")).Put("/custom/{sourceId}", func(w http.ResponseWriter, r *http.Request) {
			sourceID := chi.URLParam(r, "sourceId")
			var body struct {
				plugins.CustomSource
				ClearToken    bool `json:"clearToken"`
				ClearUsername bool `json:"clearUsername"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			view, svcErr := svc.UpdateCustomSource(r.Context(), sourceID, body.CustomSource, body.ClearToken, body.ClearUsername, actorID)
			if svcErr != nil {
				if svcErr.Code == "PLUGIN_UNKNOWN" {
					respond.Error(w, http.StatusNotFound, svcErr.Code, svcErr.Message)
					return
				}
				handleServiceErr(w, svcErr)
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_update", "settings", view.ID, map[string]any{
					"sourceId": view.ID, "provider": view.Provider,
				})
			}
			respond.Success(w, map[string]any{"source": view})
		})

		r.With(d.Auth.Authorize("settings.update")).Delete("/custom/{sourceId}", func(w http.ResponseWriter, r *http.Request) {
			sourceID := chi.URLParam(r, "sourceId")
			actorID := ""
			if p := principal(r); p != nil {
				actorID = p.UserID
			}
			if svcErr := svc.DeleteCustomSource(r.Context(), sourceID, actorID); svcErr != nil {
				if svcErr.Code == "PLUGIN_UNKNOWN" {
					respond.Error(w, http.StatusNotFound, svcErr.Code, svcErr.Message)
					return
				}
				handleServiceErr(w, svcErr)
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_delete", "settings", sourceID, map[string]any{
					"sourceId": sourceID,
				})
			}
			respond.OK(w, "Custom plugin source deleted")
		})

		r.With(d.Auth.Authorize("settings.update")).Post("/custom/{sourceId}/prefetch", func(w http.ResponseWriter, r *http.Request) {
			sourceID := chi.URLParam(r, "sourceId")
			results, err := svc.PrefetchCustomSource(r.Context(), sourceID)
			if err != nil {
				switch err.Code {
				case "PLUGIN_UNKNOWN":
					respond.Error(w, http.StatusNotFound, err.Code, err.Message)
				case "PLUGIN_DISABLED":
					respond.Error(w, http.StatusConflict, err.Code, err.Message)
				default:
					respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_prefetch", "settings", sourceID, map[string]any{
					"sourceId": sourceID,
				})
			}
			respond.Success(w, map[string]any{"sourceId": sourceID, "results": results})
		})

		r.With(d.Auth.Authorize("servers.execute")).Post("/custom/{sourceId}/install/{serverId}", func(w http.ResponseWriter, r *http.Request) {
			sourceID := chi.URLParam(r, "sourceId")
			serverID := chi.URLParam(r, "serverId")
			if !ensureServerAccess(w, r, d.ServersAccess, serverID, serverssvc.AccessOperator) {
				return
			}
			server, lookupErr := d.q().GetServerByID(r.Context(), serverID)
			if errors.Is(lookupErr, pgx.ErrNoRows) {
				respond.Error(w, http.StatusNotFound, "NOT_FOUND", "Server not found")
				return
			}
			if lookupErr != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to load server")
				return
			}
			if server.ManagementType == db.ServerManagementTypeGROUP {
				respond.Error(w, http.StatusForbidden, "GROUP_MANAGED_SERVER",
					"Custom plugin installation is not available for group-managed servers")
				return
			}
			written, filename, version, err := svc.InstallCustomJarOnDaemon(r.Context(), serverID, sourceID)
			if err != nil {
				switch err.Code {
				case "PLUGIN_UNKNOWN", "NOT_FOUND":
					respond.Error(w, http.StatusNotFound, err.Code, err.Message)
				default:
					respond.Error(w, http.StatusBadGateway, err.Code, err.Message)
				}
				return
			}
			if p := principal(r); p != nil {
				d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_install", "server", serverID, map[string]any{
					"sourceId": sourceID, "written": written, "filename": filename, "version": version,
				})
			}
			respond.Success(w, map[string]any{
				"sourceId": sourceID, "serverId": serverID, "written": written, "filename": filename, "version": version,
			})
		})

		r.With(d.Auth.Authorize("server_groups.update")).Post("/custom/{sourceId}/sync-group/{groupId}", func(w http.ResponseWriter, r *http.Request) {
			sourceID := chi.URLParam(r, "sourceId")
			groupID := chi.URLParam(r, "groupId")
			p := principal(r)
			if p == nil || d.ServersAccess == nil {
				respond.NotFound(w, "Group")
				return
			}
			allowed, _ := d.ServersAccess.CanAccessGroup(r.Context(), p.UserID, groupID, serverssvc.AccessOperator)
			if !allowed {
				respond.NotFound(w, "Group")
				return
			}
			res, err := svc.SyncCustomSourceToGroup(r.Context(), sourceID, groupID)
			if err != nil {
				switch err.Code {
				case "PLUGIN_UNKNOWN", "NOT_FOUND":
					respond.Error(w, http.StatusNotFound, err.Code, err.Message)
				case "PLUGIN_DISABLED":
					respond.Error(w, http.StatusConflict, err.Code, err.Message)
				default:
					respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
				}
				return
			}
			d.Audit.FromRequest(r, p.UserID, p.Username, "plugins.custom_sync_group", "server_groups", groupID, map[string]any{
				"sourceId":  sourceID,
				"groupId":   groupID,
				"installed": res.Installed,
				"skipped":   res.Skipped,
				"failed":    res.Failed,
			})
			respond.Success(w, res)
		})
	})
}

func keys(m map[string]plugins.ArtifactKind) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, string(k))
	}
	return out
}

func strPtr(s string) *string { return &s }
