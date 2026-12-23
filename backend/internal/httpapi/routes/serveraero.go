// serveraero.go ports backend/services/servers/routes/aero.ts (Aero
// player control) and the POST /:id/aero/rotate-tokens route split out of
// backend/services/servers/routes/ports.ts. Both use the standard panel
// success/error envelope (unlike routes/aero.ts's plugin-facing ok/error
// contract) since these are session/JWT-authenticated operator routes.
package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
)

func aeroPlayersListErrStatus(code string) int {
	switch code {
	case "NOT_FOUND":
		return http.StatusNotFound
	case "NO_NODE":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func aeroKickErrStatus(code string) int {
	switch code {
	case "NOT_FOUND":
		return http.StatusNotFound
	case "VALIDATION_ERROR":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

func aeroTransferErrStatus(code string) int {
	switch code {
	case "NOT_FOUND", "NO_CAPACITY":
		return http.StatusNotFound
	case "VALIDATION_ERROR":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}

// RegisterServerAero mounts /api/servers/{id}/aero/* (players/kick/transfer
// from routes/aero.ts, rotate-tokens from ports.ts).
func (d *Deps) RegisterServerAero(r chi.Router) {
	access := d.ServersAccess
	aeroSvc := d.Aero

	// GET /api/servers/{id}/aero/players
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/aero/players", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		players, svcErr := aeroSvc.ListAeroPlayers(r.Context(), serverID)
		if svcErr != nil {
			respond.Error(w, aeroPlayersListErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}
		respond.Success(w, map[string]any{"players": players})
	})

	// POST /api/servers/{id}/aero/players/kick
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/aero/players/kick", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		var body struct {
			UUID    string `json:"uuid"`
			Message string `json:"message"`
		}
		_ = decodeJSONOptional(r, &body)

		if svcErr := aeroSvc.KickAeroPlayer(r.Context(), aerosvc.AeroKickPlayerInput{
			ServerID: serverID,
			UUID:     body.UUID,
			Message:  body.Message,
		}); svcErr != nil {
			respond.Error(w, aeroKickErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}
		if p := principal(r); p != nil {
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "servers", serverID, map[string]any{
				"aeroKick": map[string]any{"uuid": body.UUID},
			})
		}
		respond.Success(w, map[string]any{"ok": true})
	})

	// POST /api/servers/{id}/aero/players/transfer
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/aero/players/transfer", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		var body struct {
			UUID            string `json:"uuid"`
			ProxyServerName string `json:"proxyServerName"`
			ServerID        string `json:"serverId"`
			ServerName      string `json:"serverName"`
			GroupID         string `json:"groupId"`
			GroupName       string `json:"groupName"`
		}
		_ = decodeJSONOptional(r, &body)

		result, svcErr := aeroSvc.TransferAeroPlayer(r.Context(), aerosvc.AeroTransferPlayerInput{
			ServerID:        serverID,
			UUID:            body.UUID,
			ProxyServerName: body.ProxyServerName,
			ServerIDTarget:  body.ServerID,
			ServerName:      body.ServerName,
			GroupID:         body.GroupID,
			GroupName:       body.GroupName,
		})
		if svcErr != nil {
			respond.Error(w, aeroTransferErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}
		if p := principal(r); p != nil {
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "servers", serverID, map[string]any{
				"aeroTransfer": map[string]any{"uuid": body.UUID, "proxyServerName": result.ProxyServerName},
			})
		}
		resp := map[string]any{"ok": true}
		if result.ProxyServerName != "" {
			resp["proxyServerName"] = result.ProxyServerName
		}
		respond.Success(w, resp)
	})

	// POST /api/servers/{id}/aero/rotate-tokens
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/aero/rotate-tokens", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OWNER) {
			return
		}
		rotated, svcErr := aeroSvc.RotateServerAeroTokens(r.Context(), serverID)
		if svcErr != nil {
			respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
			return
		}
		if rotated != nil {
			if _, injectErr := aeroSvc.InjectAeroConfigOnDaemon(r.Context(), serverID); injectErr != nil {
				// Best-effort, matching TS's unguarded await with no error
				// handling around injectAeroConfigOnDaemon here - the
				// rotate-tokens response still reports success.
				_ = injectErr
			}
		}
		if p := principal(r); p != nil {
			d.Audit.FromRequest(r, p.UserID, p.Username, "update", "servers", serverID, map[string]any{"aeroTokensRotated": true})
		}

		resp := map[string]any{"rotated": rotated != nil}
		if rotated != nil {
			resp["prefix"] = rotated.AeroTokenPrefix
			resp["controlPort"] = rotated.AeroControlPort
		}
		respond.Success(w, resp)
	})
}
