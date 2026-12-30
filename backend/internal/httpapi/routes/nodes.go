package routes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
)

// handleNodeServiceErr ports routes/nodes.ts handleServiceResult error mapping.
func handleNodeServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "NOT_FOUND":
		respond.NotFound(w, strings.Replace(err.Message, " not found", "", 1))
	case "CONFLICT":
		respond.Conflict(w, err.Message)
	case "NO_UPDATES", "NODE_IN_USE", "INVALID_NAME", "INVALID_HOSTNAME", "INVALID_PORT_RANGE", "INVALID_KEY", "NOT_REGISTERED", "NOT_CONNECTED", "DRAIN_INCOMPLETE", "VALIDATION_ERROR":
		respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
	case "UPDATE_FAILED":
		respond.Error(w, http.StatusBadGateway, err.Code, err.Message)
	case "INVALID_TOKEN", "TOKEN_USED", "TOKEN_EXPIRED":
		respond.Error(w, http.StatusUnauthorized, err.Code, err.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
	}
}

func isIntWithMin(v any, minimum float64) bool {
	n, ok := v.(float64)
	return ok && n == float64(int64(n)) && n >= minimum
}

func isNumberWithMin(v any, minimum float64) bool {
	n, ok := v.(float64)
	return ok && n >= minimum
}

func isIntInRange(v any, minimum, maximum float64) bool {
	n, ok := v.(float64)
	return ok && n == float64(int64(n)) && n >= minimum && n <= maximum
}

func normalizeConfiguredPanelOrigin(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\t ") {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return scheme + "://" + u.Host
}

func isValidLoopbackOrAllowedHost(host string, allowedOrigins []string) bool {
	trimmed := strings.TrimSpace(host)
	if trimmed == "" || strings.ContainsAny(trimmed, "/\\@\r\n\t ") {
		return false
	}
	u, err := url.Parse("http://" + trimmed)
	if err != nil || u.Host != trimmed || u.Hostname() == "" {
		return false
	}
	hostname := strings.ToLower(u.Hostname())
	if hostname == "localhost" {
		return true
	}
	if ip := net.ParseIP(hostname); ip != nil && ip.IsLoopback() {
		return true
	}
	for _, origin := range allowedOrigins {
		ou, err := url.Parse(strings.TrimSpace(origin))
		if err == nil && strings.EqualFold(ou.Host, trimmed) {
			return true
		}
	}
	return false
}

// resolvePublicPanelURL derives the canonical panel origin for daemon register
// and migrate instructions without trusting arbitrary client Host headers.
func (d *Deps) resolvePublicPanelURL(r *http.Request) string {
	if d.Settings != nil {
		if configured := normalizeConfiguredPanelOrigin(d.Settings.GetString(r.Context(), "urls.backendUrl", "")); configured != "" {
			return configured
		}
	}
	if d.Cfg != nil {
		if configured := normalizeConfiguredPanelOrigin(d.Cfg.URLs.PublicBackendURL); configured != "" {
			return configured
		}
		if d.Cfg.Server.Env == config.EnvProduction {
			if configured := normalizeConfiguredPanelOrigin(d.Cfg.URLs.FrontendURL); configured != "" {
				return configured
			}
		}
	}

	protocol := "http"
	if r.TLS != nil {
		protocol = "https"
	} else if d.Cfg != nil && d.Cfg.Server.TrustProxy {
		proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
		if strings.EqualFold(proto, "https") {
			protocol = "https"
		}
	}

	var allowedOrigins []string
	port := 8080
	if d.Cfg != nil {
		allowedOrigins = d.Cfg.CORS.Origins
		if d.Cfg.Server.Port > 0 {
			port = d.Cfg.Server.Port
		}
	}

	if isValidLoopbackOrAllowedHost(r.Host, allowedOrigins) {
		return fmt.Sprintf("%s://%s", protocol, strings.TrimSpace(r.Host))
	}
	return fmt.Sprintf("%s://localhost:%d", protocol, port)
}

// RegisterNodes mounts /api/nodes (ports routes/nodes.ts).
func (d *Deps) RegisterNodes(r chi.Router) {
	svc := d.Nodes
	manager := svc.Manager()

	nodeAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "nodes", resourceID, details)
	}

	r.Route("/nodes", func(r chi.Router) {
		// Public endpoints - before /{id} routes to avoid conflicts.

		// POST /api/nodes/register (daemon exchanges one-time registration JWT + public key)
		r.With(d.withAuthRateLimit()).Post("/register", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				Token     string `json:"token"`
				PublicKey string `json:"publicKey"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Token == "" || body.PublicKey == "" {
				validationFailed(w)
				return
			}
			data, svcErr := svc.Register(r.Context(), body.Token, body.PublicKey)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// GET /api/nodes/daemon-settings (requires nodes.read)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/daemon-settings", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.DaemonSettings(r.Context())
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// GET /api/nodes
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			pq, ok := parseOptionalPagination(r.URL.Query())
			if !ok {
				respondInvalidPagination(w)
				return
			}
			data, svcErr := svc.FindAll(r.Context())
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			page, meta := paginateSlice(data, pq)
			respond.SuccessPaginated(w, page, meta)
		})

		// GET /api/nodes/connections/status
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/connections/status", func(w http.ResponseWriter, _ *http.Request) {
			data, svcErr := svc.ConnectionsStatus()
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// GET /api/nodes/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.FindByID(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// POST /api/nodes
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var raw map[string]any
			if !decodeJSON(w, r, &raw) {
				return
			}
			name, _ := raw["name"].(string)
			name = strings.TrimSpace(name)
			hostname, _ := raw["hostname"].(string)
			hostname = strings.TrimSpace(hostname)
			resources, resourcesOk := raw["resources"].(map[string]any)
			if name == "" || hostname == "" || !resourcesOk ||
				!isIntWithMin(resources["memory"], 512) || !isIntWithMin(resources["disk"], 1024) {
				validationFailed(w)
				return
			}
			if tags, has := raw["tags"]; has {
				if _, isArr := tags.([]any); !isArr {
					validationFailed(w)
					return
				}
			}

			buf, _ := json.Marshal(raw)
			var input nodessvc.CreateNodeInput
			if err := json.Unmarshal(buf, &input); err != nil {
				validationFailed(w)
				return
			}
			input.Name = name
			input.Hostname = hostname
			if input.Location != nil {
				trimmed := strings.TrimSpace(*input.Location)
				input.Location = &trimmed
			}

			data, svcErr := svc.Create(r.Context(), input)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "create", data.ID, map[string]any{"nodeName": name})
			respond.Created(w, data)
		})

		// PUT /api/nodes/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var raw map[string]any
			if !decodeJSON(w, r, &raw) {
				return
			}

			// Port the express-validator constraints.
			if v, has := raw["status"]; has && v != nil {
				str, ok := v.(string)
				if !ok || (str != "maintenance" && str != "error") {
					validationFailed(w)
					return
				}
			}
			if v, has := raw["resources"]; has {
				if _, ok := v.(map[string]any); !ok {
					validationFailed(w)
					return
				}
			}
			if v, has := raw["tags"]; has {
				if _, ok := v.([]any); !ok {
					validationFailed(w)
					return
				}
			}
			if v, has := raw["maxAllocatableRam"]; has && !isIntWithMin(v, 512) {
				validationFailed(w)
				return
			}
			if v, has := raw["maxAllocatableDisk"]; has && !isIntWithMin(v, 1024) {
				validationFailed(w)
				return
			}
			if v, has := raw["maxAllocatableCores"]; has && !isNumberWithMin(v, 0.5) {
				validationFailed(w)
				return
			}
			if v, has := raw["reservedRam"]; has && !isIntWithMin(v, 0) {
				validationFailed(w)
				return
			}
			if v, has := raw["reservedDisk"]; has && !isIntWithMin(v, 0) {
				validationFailed(w)
				return
			}
			if v, has := raw["reservedCores"]; has && !isNumberWithMin(v, 0) {
				validationFailed(w)
				return
			}
			for _, key := range []string{"allowCpuOverallocation", "allowMemoryOverallocation"} {
				if v, has := raw[key]; has {
					if _, ok := v.(bool); !ok {
						validationFailed(w)
						return
					}
				}
			}
			for _, key := range []string{"portRangeStart", "portRangeEnd"} {
				if v, has := raw[key]; has && !isIntInRange(v, 1024, 65535) {
					validationFailed(w)
					return
				}
			}
			if v, has := raw["reservedPorts"]; has {
				if _, ok := v.([]any); !ok {
					validationFailed(w)
					return
				}
			}

			data, svcErr := svc.Update(r.Context(), id, raw)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update", id, map[string]any{"updates": rawKeys(raw)})
			respond.Success(w, data)
		})

		// DELETE /api/nodes/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, _ := svc.FindByID(r.Context(), id)

			if svcErr := svc.Delete(r.Context(), id); svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeName := id
			if existing != nil {
				nodeName = existing.Name
			}
			nodeAudit(r, "delete", id, map[string]any{"nodeName": nodeName})
			respond.Success(w, nil)
		})

		// POST /api/nodes/{id}/cordon (block new placements without evacuating)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/cordon", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				Reason *string `json:"reason"`
			}
			if r.Body != nil {
				_ = json.NewDecoder(r.Body).Decode(&body)
			}
			reason := ""
			if body.Reason != nil {
				reason = strings.TrimSpace(*body.Reason)
			}
			data, svcErr := svc.Cordon(r.Context(), id, reason)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update", id, map[string]any{"action": "cordon", "reason": reason})
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/drain (cordon + active evacuation)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/drain", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				Reason              *string `json:"reason"`
				StopStandalone      bool    `json:"stopStandalone"`
				GraceTimeoutSeconds int     `json:"graceTimeoutSeconds"`
			}
			if r.Body != nil {
				_ = json.NewDecoder(r.Body).Decode(&body)
			}
			reason := ""
			if body.Reason != nil {
				reason = strings.TrimSpace(*body.Reason)
			}
			visible, ok := d.visibleServers(w, r)
			if !ok {
				return
			}
			status, svcErr := svc.Drain(r.Context(), id, nodessvc.DrainOptions{
				Reason:              reason,
				StopStandalone:      body.StopStandalone,
				GraceTimeoutSeconds: body.GraceTimeoutSeconds,
			}, d.nodeDrainEvacuator())
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			if !visible.all {
				status.Restrict(visible.canSee)
			}
			nodeAudit(r, "update", id, map[string]any{
				"action":         "drain",
				"reason":         reason,
				"stopStandalone": body.StopStandalone,
			})
			respond.Success(w, status)
		})

		// GET /api/nodes/{id}/drain-status
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}/drain-status", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			visible, ok := d.visibleServers(w, r)
			if !ok {
				return
			}
			status, svcErr := svc.GetDrainStatus(r.Context(), id)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			if !visible.all {
				status.Restrict(visible.canSee)
			}
			respond.Success(w, status)
		})

		// POST /api/nodes/{id}/drain/start
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/drain/start", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				Reason *string `json:"reason"`
			}
			// Body is optional (reason only); tolerate an empty body.
			if r.Body != nil {
				_ = json.NewDecoder(r.Body).Decode(&body)
			}
			reason := ""
			if body.Reason != nil {
				reason = strings.TrimSpace(*body.Reason)
			}
			data, svcErr := svc.StartDrain(r.Context(), id, reason)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			var reasonDetail any
			if body.Reason != nil {
				reasonDetail = reason
			}
			nodeAudit(r, "update", id, map[string]any{"action": "start_drain", "reason": reasonDetail})
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/drain/stop
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/drain/stop", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			data, svcErr := svc.StopDrain(r.Context(), id)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update", id, map[string]any{"action": "stop_drain"})
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/registration-token
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/registration-token", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			data, svcErr := svc.GenerateRegistrationToken(r.Context(), id)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}

			panelURL := d.resolvePublicPanelURL(r)
			nodeAudit(r, "generate_token", id, map[string]any{
				"nodeName":  data["nodeName"],
				"expiresAt": data["expiresAt"],
			})
			respond.Success(w, map[string]any{
				"token":     data["token"],
				"expiresAt": data["expiresAt"],
				"instructions": fmt.Sprintf(
					"Run on the node: aelion-daemon register --token %q --panel-url %q",
					data["token"], panelURL,
				),
			})
		})

		// POST /api/nodes/{id}/update (superadmin / system.update permission)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("system.update")).Post("/{id}/update", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body nodessvc.TriggerNodeUpdateInput
			if r.Body != nil {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
					validationFailed(w)
					return
				}
			}

			result, svcErr := svc.TriggerDaemonUpdate(r.Context(), id, body, d.nodeDrainEvacuator())
			if svcErr != nil {
				if svcErr.Code == "NOT_CONNECTED" {
					respond.Error(w, http.StatusServiceUnavailable, svcErr.Code, svcErr.Message)
					return
				}
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update_daemon", id, map[string]any{
				"channel":            result.Channel,
				"targetVersion":      result.TargetVersion,
				"drainFirst":         body.DrainFirst,
				"dryRun":             body.DryRun,
				"applied":            result.Applied,
				"autoUndrainPending": result.AutoUndrainPending,
				"status":             result.Status,
			})
			respond.Success(w, result)
		})

		// POST /api/nodes/{id}/daemon-health (Connect-RPC control channel)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Post("/{id}/daemon-health", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			deep := false
			if r.Body != nil {
				var body struct {
					Deep *bool `json:"deep"`
				}
				// Body is optional; malformed JSON keeps the TS behavior of
				// validator defaults (deep=false).
				_ = json.NewDecoder(r.Body).Decode(&body)
				deep = body.Deep != nil && *body.Deep
			}

			result := manager.RequestNodeControl(r.Context(), id, controls.RunHealthCheck(deep), 60*time.Second, false)
			if result == nil {
				respond.Error(w, http.StatusServiceUnavailable, "NOT_CONNECTED", "Node is not connected")
				return
			}
			if !result.Success {
				msg := result.Error
				if msg == "" {
					msg = "Daemon health check failed"
				}
				respond.Error(w, http.StatusBadGateway, "HEALTH_CHECK_FAILED", msg)
				return
			}
			if len(result.Data) > 0 {
				respond.Success(w, result.Data)
				return
			}
			respond.Success(w, map[string]any{"healthy": false, "checks": map[string]any{}})
		})

		// POST /api/nodes/{id}/rotate-keys
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/rotate-keys", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				NewPublicKey string `json:"newPublicKey"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.NewPublicKey == "" {
				validationFailed(w)
				return
			}
			data, svcErr := svc.RotateKeys(r.Context(), id, body.NewPublicKey)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "rotate_keys", id, map[string]any{"nodeName": data["nodeName"]})
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/revoke
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.delete")).Post("/{id}/revoke", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			data, svcErr := svc.Revoke(r.Context(), id)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "revoke", id, map[string]any{"nodeName": data["nodeName"]})
			respond.OK(w, "Node registration revoked. Node must re-register to connect.")
		})

		// GET /api/nodes/{id}/auth-status
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}/auth-status", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.AuthStatus(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// GET /api/nodes/{id}/remote-config
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}/remote-config", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.RemoteConfig(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// PUT /api/nodes/{id}/remote-config
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Put("/{id}/remote-config", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			var body struct {
				Config map[string]any `json:"config"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Config == nil {
				validationFailed(w)
				return
			}
			data, svcErr := svc.UpdateRemoteConfig(r.Context(), id, body.Config)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update", id, map[string]any{
				"action":   "remote_config_update",
				"nodeName": data["nodeName"],
				"version":  data["version"],
			})
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/remote-config/push
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/remote-config/push", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.PushRemoteConfig(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// POST /api/nodes/{id}/migrate (machine migration)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.update")).Post("/{id}/migrate", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			backendURL := d.resolvePublicPanelURL(r)

			data, svcErr := svc.Migrate(r.Context(), id, backendURL)
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			nodeAudit(r, "update", id, map[string]any{
				"action":   "machine_migration",
				"nodeName": data["nodeName"],
			})
			respond.Success(w, data)
		})

		// GET /api/nodes/{id}/daemon-settings
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}/daemon-settings", func(w http.ResponseWriter, r *http.Request) {
			data, svcErr := svc.NodeDaemonSettings(r.Context(), chi.URLParam(r, "id"))
			if svcErr != nil {
				handleNodeServiceErr(w, svcErr)
				return
			}
			respond.Success(w, data)
		})

		// GET /api/nodes/{id}/inventory (heartbeat-backed running server list)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("nodes.read")).Get("/{id}/inventory", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			node, err := d.q().GetNodeByID(r.Context(), id)
			if err != nil {
				respond.NotFound(w, "Node")
				return
			}

			heartbeat := manager.LastHeartbeat(id)
			if heartbeat == nil {
				respond.Success(w, map[string]any{
					"nodeId":         id,
					"runningServers": []any{},
					"timestamp":      nil,
					"message":        "No heartbeat data available (node may be offline)",
				})
				return
			}

			visible, ok := d.visibleServers(w, r)
			if !ok {
				return
			}
			serverIDs := make([]string, 0, len(heartbeat.RunningServers))
			for _, serverID := range heartbeat.RunningServers {
				if visible.canSee(serverID) {
					serverIDs = append(serverIDs, serverID)
				}
			}
			inventory := make([]map[string]any, 0, len(serverIDs))
			if len(serverIDs) > 0 {
				servers, err := d.q().ListServersBasicByIDs(r.Context(), serverIDs)
				if err != nil {
					respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch node inventory")
					return
				}
				byID := map[string]struct {
					Name string
					Port int32
				}{}
				for _, server := range servers {
					byID[server.ID] = struct {
						Name string
						Port int32
					}{server.Name, server.Port}
				}
				for _, serverID := range serverIDs {
					entry := map[string]any{
						"serverId":   serverID,
						"serverName": "unknown",
						"port":       nil,
					}
					if server, ok := byID[serverID]; ok {
						if server.Name != "" {
							entry["serverName"] = server.Name
						}
						if server.Port != 0 {
							entry["port"] = server.Port
						}
					}
					inventory = append(inventory, entry)
				}
			}

			respond.Success(w, map[string]any{
				"nodeId":         id,
				"nodeName":       node.Name,
				"runningServers": inventory,
				"timestamp":      common.ISO(heartbeat.Timestamp),
				"allocated": map[string]any{
					"memory": heartbeat.Allocated.Memory,
					"cpu":    heartbeat.Allocated.Cpu,
					"disk":   heartbeat.Allocated.Disk,
				},
				"total": map[string]any{
					"memory": heartbeat.Total.Memory,
					"cpu":    heartbeat.Total.Cpu,
					"disk":   heartbeat.Total.Disk,
				},
			})
		})
	})
}
