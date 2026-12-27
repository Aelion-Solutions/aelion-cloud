// actions.go ports backend/services/servers/routes/actions.ts: the
// generic lifecycle action route and change-version.
// Business logic lives in internal/services/servers (LifecycleService,
// ChangeVersionService); this file only decodes,
// checks access/idempotency/throttle, delegates and shapes responses.
package routes

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

var lifecycleActions = map[string]serverssvc.LifecycleAction{
	"start":   serverssvc.ActionStart,
	"stop":    serverssvc.ActionStop,
	"restart": serverssvc.ActionRestart,
	"kill":    serverssvc.ActionKill,
}

// RegisterServerActions mounts the lifecycle/change-version
// routes (ports routes/servers.ts's actionsRouter mount, minus orphans.ts -
// see RegisterOrphans).
func (d *Deps) RegisterServerActions(r chi.Router) {
	access := d.ServersAccess

	serversAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
	}

	// POST /api/servers/{id}/change-version
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/change-version", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
			return
		}

		var body struct {
			Version      *string `json:"version"`
			CustomJarURL *string `json:"customJarUrl"`
			StartAfter   bool    `json:"startAfter"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}

		mapped, svcErr := d.ChangeVersion.ChangeServerVersion(r.Context(), id, serverssvc.ChangeVersionInput{
			Version:      body.Version,
			CustomJarURL: body.CustomJarURL,
			StartAfter:   body.StartAfter,
		})
		if svcErr != nil {
			handleServersServiceErr(w, svcErr)
			return
		}

		serversAudit(r, "change_version", id, map[string]any{
			"version": body.Version, "customJarUrl": body.CustomJarURL, "startAfter": body.StartAfter,
		})
		respond.Success(w, mapped)
	})

	// POST /api/servers/{id}/broadcast (Aero /v1/broadcast with daemon console fallback)
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/broadcast", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, id, serverssvc.AccessOperator) {
			return
		}
		var body aerosvc.BroadcastInput
		if !decodeJSON(w, r, &body) {
			return
		}
		if d.Aero == nil {
			respond.Error(w, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Broadcast service unavailable")
			return
		}
		res, svcErr := d.Aero.BroadcastToServer(r.Context(), id, body)
		if svcErr != nil {
			handleServersServiceErr(w, svcErr)
			return
		}
		serversAudit(r, "broadcast", id, map[string]any{
			"type":   res.Type,
			"method": res.Method,
		})
		respond.Success(w, res)
	})

	// POST /api/servers/{id}/{action} (start|stop|restart|kill)
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		actionParam := chi.URLParam(r, "action")
		action, valid := lifecycleActions[actionParam]
		if !valid {
			validationFailed(w)
			return
		}

		idempotencyScope := serverssvc.BuildScope(idempotencyUserID(r), r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"))
		if replay := d.Idempotency.GetReplay(r.Context(), idempotencyScope); replay != nil {
			switch replay.Kind {
			case serverssvc.ReplayCreated:
				respond.Created(w, replay.Body)
			case serverssvc.ReplaySuccess:
				respond.Success(w, replay.Body)
			default:
				respond.OK(w, replay.Message)
			}
			return
		}

		server, err := d.q().GetServerByID(r.Context(), id)
		if err != nil {
			respond.NotFound(w, "Server")
			return
		}
		if !ensureServerAccess(w, r, access, server.ID, serverssvc.AccessOperator) {
			return
		}

		if !d.ActionThrottle.Allow(r.Context(), id) {
			respond.BadRequest(w, "Too many actions on this server. Please wait before trying again.", "ACTION_THROTTLED")
			return
		}

		var drainOpts serverssvc.GracefulDrainOptions
		if (action == serverssvc.ActionStop || action == serverssvc.ActionRestart) && r.Body != nil {
			if decErr := json.NewDecoder(r.Body).Decode(&drainOpts); decErr != nil && !errors.Is(decErr, io.EOF) {
				validationFailed(w)
				return
			}
		}

		if drainOpts.GracefulDrain && strings.TrimSpace(drainOpts.TransferGroupID) != "" {
			if !ensureGroupAccess(w, r, access, strings.TrimSpace(drainOpts.TransferGroupID), serverssvc.AccessOperator) {
				return
			}
		}

		liveStatus := serverssvc.ComputeLiveStatus(server, d.Nodes.Manager())
		if svcErr := serverssvc.ValidateAction(action, liveStatus); svcErr != nil {
			handleServersServiceErr(w, svcErr)
			return
		}

		if drainOpts.GracefulDrain && (action == serverssvc.ActionStop || action == serverssvc.ActionRestart) {
			message, svcErr := d.Lifecycle.StartGracefulAction(r.Context(), server, action, drainOpts)
			if svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}
			serversAudit(r, actionParam, id, map[string]any{
				"serverName":       server.Name,
				"gracefulDrain":    true,
				"countdownSeconds": drainOpts.CountdownSeconds,
				"transferGroupId":  drainOpts.TransferGroupID,
			})
			d.Idempotency.SetReplay(r.Context(), idempotencyScope, serverssvc.IdempotencyReplay{Kind: serverssvc.ReplayOK, Message: message})
			respond.OK(w, message)
			return
		}

		message, _, svcErr := d.Lifecycle.PerformAction(r.Context(), server, action)
		if svcErr != nil {
			handleServersServiceErr(w, svcErr)
			return
		}

		serversAudit(r, actionParam, id, map[string]any{"serverName": server.Name})
		d.Idempotency.SetReplay(r.Context(), idempotencyScope, serverssvc.IdempotencyReplay{Kind: serverssvc.ReplayOK, Message: message})
		respond.OK(w, message)
	})
}

func idempotencyUserID(r *http.Request) string {
	p := principal(r)
	if p == nil {
		return ""
	}
	return p.UserID
}
