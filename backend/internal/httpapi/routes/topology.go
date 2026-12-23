// topology.go ports backend/services/servers/routes/topology.ts:
// server_relations (proxy parent -> backend child) CRUD, mounted directly on
// /api/servers alongside crud.ts's routes (matching the TS router.use order).
package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	topologysvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
)

// relationResponse ports ServerRelationData's REST shape.
type relationResponse struct {
	ID              string  `json:"id"`
	ParentID        string  `json:"parentId"`
	ChildID         string  `json:"childId"`
	Role            string  `json:"role"`
	ConfigName      *string `json:"configName"`
	RegistryName    string  `json:"registryName"`
	AddressOverride *string `json:"addressOverride"`
	Address         string  `json:"address"`
	ChildName       string  `json:"childName"`
	ChildStatus     string  `json:"childStatus"`
	ParentName      string  `json:"parentName"`
	CreatedAt       string  `json:"createdAt"`
}

func mapRelationResponse(r topologysvc.Relation) relationResponse {
	return relationResponse{
		ID:              r.ID,
		ParentID:        r.ParentID,
		ChildID:         r.ChildID,
		Role:            r.Role,
		ConfigName:      r.ConfigName,
		RegistryName:    r.RegistryName,
		AddressOverride: r.AddressOverride,
		Address:         r.Address,
		ChildName:       r.ChildName,
		ChildStatus:     r.ChildStatus,
		ParentName:      r.ParentName,
		CreatedAt:       common.ISO(r.CreatedAt),
	}
}

type proxyRelationEdgeResponse struct {
	ParentID   string `json:"parentId"`
	ChildID    string `json:"childId"`
	ParentName string `json:"parentName"`
}

// mapTopologyError ports mapTopologyError.
func mapTopologyError(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "NOT_FOUND":
		respond.NotFound(w, "Server")
	case "INVALID_PROXY", "INVALID_RELATION", "ALREADY_ATTACHED", "CONFIG_NAME_CLASH":
		respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
	case "NODE_OFFLINE":
		respond.Error(w, http.StatusServiceUnavailable, err.Code, err.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
	}
}

var validProxyRoles = map[string]bool{"backend": true, "lobby": true, "try": true}

// RegisterServerTopology mounts /api/servers/proxy-relations and
// /api/servers/{id}/proxy-* (ports topology.ts's router).
func (d *Deps) RegisterServerTopology(r chi.Router) {
	access := d.ServersAccess
	topo := d.Topology

	serversAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
	}

	// GET /api/servers/proxy-relations
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/proxy-relations", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}
		all, ids, err := access.AccessibleServerIDs(r.Context(), p.UserID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
			return
		}
		if !all && len(ids) == 0 {
			respond.Success(w, []proxyRelationEdgeResponse{})
			return
		}

		edges, svcErr := topo.ListProxyRelationEdges(r.Context())
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}

		out := make([]proxyRelationEdgeResponse, 0, len(edges))
		allowed := make(map[string]bool, len(ids))
		for _, id := range ids {
			allowed[id] = true
		}
		for _, e := range edges {
			if !all && (!allowed[e.ParentID] || !allowed[e.ChildID]) {
				continue
			}
			out = append(out, proxyRelationEdgeResponse{ParentID: e.ParentID, ChildID: e.ChildID, ParentName: e.ParentName})
		}
		respond.Success(w, out)
	})

	// GET /api/servers/{id}/proxy-children
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/proxy-children", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}

		children, svcErr := topo.ListChildrenOfProxy(r.Context(), serverID)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}
		occupied, svcErr := topo.ListProxyRelationEdges(r.Context())
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}

		p := principal(r)
		all, ids, err := access.AccessibleServerIDs(r.Context(), p.UserID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
			return
		}
		allowed := make(map[string]bool, len(ids))
		for _, id := range ids {
			allowed[id] = true
		}

		childrenOut := make([]relationResponse, 0, len(children))
		for _, c := range children {
			childrenOut = append(childrenOut, mapRelationResponse(c))
		}
		occupiedOut := make([]proxyRelationEdgeResponse, 0, len(occupied))
		for _, o := range occupied {
			if !all && (!allowed[o.ParentID] || !allowed[o.ChildID]) {
				continue
			}
			occupiedOut = append(occupiedOut, proxyRelationEdgeResponse{ParentID: o.ParentID, ChildID: o.ChildID, ParentName: o.ParentName})
		}
		respond.Success(w, map[string]any{"children": childrenOut, "occupiedBackends": occupiedOut})
	})

	// POST /api/servers/{id}/proxy-children
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/proxy-children", func(w http.ResponseWriter, r *http.Request) {
		proxyID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, proxyID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		var body struct {
			ChildID    string                   `json:"childId"`
			Role       *string                  `json:"role"`
			ConfigName apicommon.OptionalString `json:"configName"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.ChildID == "" {
			validationFailed(w)
			return
		}
		if body.Role != nil && !validProxyRoles[*body.Role] {
			validationFailed(w)
			return
		}
		if !ensureServerAccess(w, r, access, body.ChildID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		role := "backend"
		if body.Role != nil {
			role = *body.Role
		}
		result, svcErr := topo.AttachProxyChild(r.Context(), proxyID, body.ChildID, &role, body.ConfigName)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}

		var configNameForAudit any
		if body.ConfigName.Set {
			configNameForAudit = body.ConfigName.Value
		}
		serversAudit(r, "proxy_attach", proxyID, map[string]any{
			"childId": body.ChildID, "role": role, "configName": configNameForAudit,
		})
		respond.Success(w, syncResultResponse(result))
	})

	// PATCH /api/servers/{id}/proxy-children/{childId}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Patch("/{id}/proxy-children/{childId}", func(w http.ResponseWriter, r *http.Request) {
		proxyID := chi.URLParam(r, "id")
		childID := chi.URLParam(r, "childId")
		if !ensureServerAccess(w, r, access, proxyID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		if !ensureServerAccess(w, r, access, childID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		var body struct {
			Role            *string                  `json:"role"`
			ConfigName      apicommon.OptionalString `json:"configName"`
			AddressOverride apicommon.OptionalString `json:"addressOverride"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.Role != nil && !validProxyRoles[*body.Role] {
			validationFailed(w)
			return
		}
		if body.Role == nil && !body.ConfigName.Set && !body.AddressOverride.Set {
			respond.Error(w, http.StatusBadRequest, "INVALID_RELATION", "No fields to update")
			return
		}

		result, svcErr := topo.UpdateProxyChildRelation(r.Context(), proxyID, childID, body.Role, body.ConfigName, body.AddressOverride)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}

		serversAudit(r, "proxy_child_update", proxyID, map[string]any{
			"childId": childID, "role": body.Role, "configName": optionalAuditValue(body.ConfigName),
		})
		respond.Success(w, syncResultResponse(result))
	})

	// DELETE /api/servers/{id}/proxy-children/{childId}
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/proxy-children/{childId}", func(w http.ResponseWriter, r *http.Request) {
		proxyID := chi.URLParam(r, "id")
		childID := chi.URLParam(r, "childId")
		if !ensureServerAccess(w, r, access, proxyID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		if !ensureServerAccess(w, r, access, childID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}

		result, svcErr := topo.UnlinkChildFromProxy(r.Context(), childID, proxyID)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}

		serversAudit(r, "proxy_detach", proxyID, map[string]any{"childId": childID})
		respond.Success(w, syncResultResponse(result))
	})

	// GET /api/servers/{id}/proxy-parents
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/proxy-parents", func(w http.ResponseWriter, r *http.Request) {
		serverID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, serverID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_VIEWER) {
			return
		}
		parents, svcErr := topo.ListParentsOfServer(r.Context(), serverID)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}
		out := make([]relationResponse, 0, len(parents))
		for _, p := range parents {
			out = append(out, mapRelationResponse(p))
		}
		respond.Success(w, out)
	})

	// POST /api/servers/{id}/proxy-resync
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/proxy-resync", func(w http.ResponseWriter, r *http.Request) {
		proxyID := chi.URLParam(r, "id")
		if !ensureServerAccess(w, r, access, proxyID, types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OPERATOR) {
			return
		}
		result, svcErr := topo.ResyncProxyBackends(r.Context(), proxyID)
		if svcErr != nil {
			mapTopologyError(w, svcErr)
			return
		}
		respond.Success(w, syncResultResponse(result))
	})
}

func syncResultResponse(r topologysvc.SyncResult) map[string]any {
	return map[string]any{"count": r.Count, "activeCount": r.ActiveCount, "aeroApplied": r.AeroApplied}
}

func optionalAuditValue(o apicommon.OptionalString) any {
	if !o.Set {
		return nil
	}
	return o.Value
}
