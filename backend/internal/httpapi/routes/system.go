package routes

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

// RegisterSystem mounts /api/system/* endpoints (update-status and panel self-upgrade).
func (d *Deps) RegisterSystem(r chi.Router) {
	checker := d.UpdateChecker
	if checker == nil {
		checker = updater.NewStatusChecker(updater.StatusCheckerConfig{
			CurrentVersion: project.Version,
		})
	}

	r.Route("/system", func(r chi.Router) {
		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/health", func(w http.ResponseWriter, req *http.Request) {
			payload := map[string]any{
				"status":  "healthy",
				"version": project.Version,
				"ha":      d.Leader.Status(),
			}
			if d.Health != nil {
				detailed := d.Health.Detailed(req.Context())
				payload["status"] = detailed.Status
				payload["statusIssues"] = detailed.StatusIssues
				payload["uptime"] = detailed.Uptime
				payload["version"] = detailed.Version
				payload["database"] = detailed.Database
				payload["connectedNodes"] = detailed.ConnectedNodes
				payload["totalNodes"] = detailed.TotalNodes
				payload["totalServers"] = detailed.TotalServers
				payload["networkInterfaces"] = detailed.NetworkInterfaces
			}
			respond.Success(w, payload)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("settings.read")).Get("/update-status", func(w http.ResponseWriter, req *http.Request) {
			ch := checker.DefaultChannel()
			if raw := strings.TrimSpace(req.URL.Query().Get("channel")); raw != "" {
				parsed, err := updater.ParseChannel(raw)
				if err != nil {
					respond.ValidationError(w, "Invalid channel: must be stable, rc, or nightly")
					return
				}
				ch = parsed
			}

			status := checker.Check(req.Context(), ch)
			status.Nodes = []updater.NodeUpdateStatus{}
			if d.Nodes != nil {
				if nodeStatuses, err := d.Nodes.FleetUpdateStatuses(req.Context(), status.LatestVersion); err == nil {
					status.Nodes = nodeStatuses
				}
			}
			respond.Success(w, status)
		})

		// POST /api/system/update (superadmin / system.update permission)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("system.update")).Post("/update", func(w http.ResponseWriter, req *http.Request) {
			var body updater.PanelUpdateInput
			if req.Body != nil {
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					validationFailed(w)
					return
				}
			}

			if rawCh := strings.TrimSpace(body.Channel); rawCh != "" {
				if _, err := updater.ParseChannel(rawCh); err != nil {
					respond.ValidationError(w, "Invalid channel: must be stable, rc, or nightly")
					return
				}
			}

			upgradeFn := d.PanelUpgradeFn
			if upgradeFn == nil {
				upgradeFn = func(ctx context.Context, input updater.PanelUpdateInput) (*updater.PanelUpdateResult, error) {
					cfg := updater.PanelUpgradeConfig{
						CurrentVersion: project.Version,
						PreflightCheck: d.panelUpgradePreflight,
					}
					return updater.TriggerPanelUpdate(ctx, input, cfg)
				}
			}

			result, err := upgradeFn(req.Context(), body)
			if err != nil {
				switch {
				case errors.Is(err, updater.ErrUpgradeInProgress):
					respond.Conflict(w, err.Error())
				case strings.Contains(err.Error(), "pre-flight check failed"):
					respond.Error(w, http.StatusServiceUnavailable, "PREFLIGHT_FAILED", err.Error())
				case strings.Contains(err.Error(), "invalid channel") || strings.Contains(err.Error(), "invalid targetVersion"):
					respond.ValidationError(w, err.Error())
				default:
					respond.Error(w, http.StatusBadGateway, "UPDATE_FAILED", err.Error())
				}
				return
			}

			if p := principal(req); p != nil && d.Audit != nil {
				d.Audit.FromRequest(req, p.UserID, p.Username, "system.update", "system", "panel", map[string]any{
					"channel":         result.Channel,
					"targetVersion":   result.TargetVersion,
					"dryRun":          result.DryRun,
					"applied":         result.Applied,
					"updateAvailable": result.UpdateAvailable,
					"status":          result.Status,
				})
			}
			respond.Success(w, result)
		})
	})
}

func (d *Deps) panelUpgradePreflight(ctx context.Context) error {
	if d.Health == nil {
		return nil
	}
	_, checks := d.Health.Ready(ctx)
	if dbCheck, ok := checks["database"]; ok {
		if healthy, _ := dbCheck["ok"].(bool); !healthy {
			return errors.New("database is unhealthy")
		}
	}
	if redisCheck, ok := checks["redis"]; ok {
		if healthy, _ := redisCheck["ok"].(bool); !healthy {
			return errors.New("redis is unhealthy")
		}
	}
	return nil
}
