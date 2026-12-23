// ports.go ports backend/services/servers/routes/ports.ts: visible
// server port allocations (PRIMARY + EXTRA; AERO_CONTROL stays hidden).
//
// POST /:id/aero/rotate-tokens (also declared in ports.ts) is mounted in
// serveraero.go alongside the other Aero player-control routes.
package routes

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	portssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ports"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// portAllocationResponse ports PortAllocationRow's REST shape.
type portAllocationResponse struct {
	ID       string `json:"id"`
	ServerID string `json:"serverId"`
	NodeID   string `json:"nodeId"`
	Port     int32  `json:"port"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
}

func mapPortAllocation(row db.ServerPortAllocation) portAllocationResponse {
	return portAllocationResponse{
		ID:       row.ID,
		ServerID: row.ServerID,
		NodeID:   row.NodeID,
		Port:     row.Port,
		Kind:     string(row.Kind),
		Label:    row.Label,
	}
}

// RegisterServerPorts mounts /api/servers/{id}/ports* (ports.ts's router).
func (d *Deps) RegisterServerPorts(r chi.Router) {
	access := d.ServersAccess
	q := d.q()

	// GET /api/servers/{id}/ports
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/ports", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		rows, svcErr := portssvc.ListVisiblePortAllocations(r.Context(), q, serverID)
		if svcErr != nil {
			respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
			return
		}
		out := make([]portAllocationResponse, 0, len(rows))
		for _, row := range rows {
			out = append(out, mapPortAllocation(row))
		}
		respond.Success(w, map[string]any{"ports": out})
	})

	// POST /api/servers/{id}/ports
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/ports", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		var body struct {
			Label *string `json:"label"`
		}
		// Body is optional (label is optional); ignore decode errors from an
		// empty body, matching req.body?.label's optional-chaining in TS.
		_ = decodeJSONOptional(r, &body)

		row, svcErr := portssvc.AllocateExtraPort(r.Context(), q, serverID, body.Label)
		if svcErr != nil {
			respond.Error(w, http.StatusInternalServerError, svcErr.Code, svcErr.Message)
			return
		}

		mapped := mapPortAllocation(row)
		if p := principal(r); p != nil {
			d.Audit.FromRequest(r, p.UserID, p.Username, "create", "servers", serverID, map[string]any{"portAllocation": mapped})
		}
		respond.Created(w, map[string]any{"port": mapped})
	})

	// DELETE /api/servers/{id}/ports/{allocationId}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/ports/{allocationId}", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		allocationID := chi.URLParam(r, "allocationId")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		if svcErr := portssvc.ReleaseExtraPort(r.Context(), q, serverID, allocationID); svcErr != nil {
			status := http.StatusInternalServerError
			if svcErr.Code == "NOT_FOUND" {
				status = http.StatusNotFound
			}
			respond.Error(w, status, svcErr.Code, svcErr.Message)
			return
		}

		if p := principal(r); p != nil {
			d.Audit.FromRequest(r, p.UserID, p.Username, "delete", "servers", serverID, map[string]any{"allocationId": allocationID})
		}
		respond.Success(w, map[string]any{"deleted": true})
	})
}

// decodeJSONOptional parses an optional JSON body; a missing/empty body is
// not an error (ports POST's label is optional).
func decodeJSONOptional(r *http.Request, dst any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	return json.NewDecoder(r.Body).Decode(dst)
}
