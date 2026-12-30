// Package routes: servers.go ports backend/services/servers/routes/crud.ts
// (mounted at /api/servers per backend/routes/servers.ts).
//
// Scope note (phase 3a): only the CRUD + members endpoints from crud.ts are
// ported. Lifecycle actions, snapshots, console, topology, ports, Aero and
// orphan-cleanup routes are later sub-phases.
package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// handleServersServiceErr is an alias for handleServiceErr (kept for call-site clarity).
func handleServersServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	handleServiceErr(w, err)
}

// mapServerResponse ports mapServerWithLiveStatus for a single server.
func mapServerResponse(server db.Server, group *serverssvc.GroupRef, manager *nodessvc.Manager) serverssvc.Response {
	runtimeMap := serverssvc.BuildRuntimeMap(manager)
	return serverssvc.ToResponse(server, group, serverssvc.RuntimeFor(runtimeMap, server.NodeID))
}

func resolveServerGroupRefs(ctx context.Context, q *db.Queries, rows []db.Server) map[string]*serverssvc.GroupRef {
	if q == nil || len(rows) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	ids := make([]string, 0)
	for _, row := range rows {
		if row.GroupID == nil || *row.GroupID == "" {
			continue
		}
		gid := *row.GroupID
		if _, ok := seen[gid]; !ok {
			seen[gid] = struct{}{}
			ids = append(ids, gid)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	groups, err := q.ListServerGroups(ctx, ids)
	if err != nil || len(groups) == 0 {
		return nil
	}
	out := make(map[string]*serverssvc.GroupRef, len(groups))
	for _, g := range groups {
		out[g.ID] = &serverssvc.GroupRef{ID: g.ID, Name: g.Name}
	}
	return out
}

// ensureServerAccess ports helpers.ensureServerAccess.
func ensureServerAccess(w http.ResponseWriter, r *http.Request, access *serverssvc.AccessService, serverID string, level types.ServerAccessLevel) bool {
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return false
	}
	if access == nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
		return false
	}
	allowed, err := access.CanAccessServer(r.Context(), p.UserID, serverID, level)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
		return false
	}
	if !allowed {
		respond.Forbidden(w, "You do not have access to this server")
		return false
	}
	return true
}

// serverVisibility holds which servers a caller may view.
type serverVisibility struct {
	all bool
	ids map[string]struct{}
}

func (v serverVisibility) canSee(serverID string) bool {
	if v.all {
		return true
	}
	_, found := v.ids[serverID]
	return found
}

// visibleServers resolves which servers the caller may view. Node endpoints use
// it so nodes.read does not reveal servers of other users.
func (d *Deps) visibleServers(w http.ResponseWriter, r *http.Request) (serverVisibility, bool) {
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return serverVisibility{}, false
	}
	if d.ServersAccess == nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
		return serverVisibility{}, false
	}
	all, ids, err := d.ServersAccess.AccessibleServerIDs(r.Context(), p.UserID, serverssvc.AccessViewer)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check server access")
		return serverVisibility{}, false
	}
	allowed := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		allowed[id] = struct{}{}
	}
	return serverVisibility{all: all, ids: allowed}, true
}

// ensureGroupAccess mirrors ensureServerAccess for server groups.
func ensureGroupAccess(w http.ResponseWriter, r *http.Request, access *serverssvc.AccessService, groupID string, level types.ServerAccessLevel) bool {
	p := principal(r)
	if p == nil {
		respond.Unauthorized(w, "")
		return false
	}
	if access == nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check group access")
		return false
	}
	allowed, err := access.CanAccessGroup(r.Context(), p.UserID, groupID, level)
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to check group access")
		return false
	}
	if !allowed {
		respond.Forbidden(w, "You do not have access to this group")
		return false
	}
	return true
}

// RegisterServers mounts /api/servers (ports routes/servers.ts's crudRouter mount).
func (d *Deps) RegisterServers(r chi.Router) {
	svc := d.Servers
	access := d.ServersAccess

	serversAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "servers", resourceID, details)
	}

	r.Route("/servers", func(r chi.Router) {
		// GET /api/servers
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			pq, ok := parseOptionalPagination(r.URL.Query())
			if !ok {
				respondInvalidPagination(w)
				return
			}
			p := principal(r)
			all, ids, err := access.AccessibleServerIDs(r.Context(), p.UserID, serverssvc.AccessViewer)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch servers")
				return
			}
			if !all && len(ids) == 0 {
				page, meta := paginateSlice([]serverssvc.Response{}, pq)
				respond.SuccessPaginated(w, page, meta)
				return
			}

			query := r.URL.Query()
			filter := serverssvc.ListFilter{}
			if v := query.Get("groupId"); v != "" {
				filter.GroupID = &v
			}
			if v := query.Get("nodeId"); v != "" {
				filter.NodeID = &v
			}
			if v := query.Get("type"); v != "" {
				filter.Type = &v
			}
			if v := query.Get("status"); v != "" {
				filter.Status = &v
			}

			rows, err := svc.List(r.Context(), filter, ids, all)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch servers")
				return
			}
			manager := d.Nodes.Manager()
			runtimeMap := serverssvc.BuildRuntimeMap(manager)
			groupRefs := resolveServerGroupRefs(r.Context(), d.q(), rows)
			mapped := make([]serverssvc.Response, 0, len(rows))
			for _, row := range rows {
				var group *serverssvc.GroupRef
				if row.GroupID != nil {
					group = groupRefs[*row.GroupID]
				}
				mapped = append(mapped, serverssvc.ToResponse(row, group, serverssvc.RuntimeFor(runtimeMap, row.NodeID)))
			}
			page, meta := paginateSlice(mapped, pq)
			respond.SuccessPaginated(w, page, meta)
		})

		// GET /api/servers/defaults (must be registered before /{id})
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.create")).Get("/defaults", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.Defaults(r.Context())
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch server defaults")
				return
			}
			respond.Success(w, data)
		})

		// POST /api/servers/validate-resources
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Post("/validate-resources", func(w http.ResponseWriter, r *http.Request) {
			var body struct {
				NodeID          string   `json:"nodeId"`
				Memory          int32    `json:"memory"`
				Disk            *int64   `json:"disk"`
				Cores           *float64 `json:"cores"`
				Port            *int32   `json:"port"`
				ExcludeServerID string   `json:"excludeServerId"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if strings.TrimSpace(body.NodeID) == "" || body.Memory < 512 {
				validationFailed(w)
				return
			}
			result, err := serverssvc.ValidateResourceAllocation(r.Context(), d.q(), body.NodeID, body.Memory, body.Disk, body.Cores, body.Port, body.ExcludeServerID)
			if err != nil {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "Failed to validate resources")
				return
			}
			respond.Success(w, result)
		})

		// POST /api/servers
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var raw map[string]any
			if !decodeJSON(w, r, &raw) {
				return
			}
			name, _ := raw["name"].(string)
			name = strings.TrimSpace(name)
			if name == "" {
				validationFailed(w)
				return
			}
			if v, has := raw["memory"]; has && !isIntInRange(v, 512, 16384) {
				validationFailed(w)
				return
			}
			if v, has := raw["disk"]; has && !isIntWithMin(v, 0) {
				validationFailed(w)
				return
			}
			if v, has := raw["cores"]; has && !isNumberWithMin(v, 0) {
				validationFailed(w)
				return
			}
			if v, has := raw["port"]; has && !isIntInRange(v, 1, 65535) {
				validationFailed(w)
				return
			}
			if v, has := raw["maxPlayers"]; has && !isIntWithMin(v, 1) {
				validationFailed(w)
				return
			}
			if v, has := raw["maxRestarts"]; has && !isIntWithMin(v, 0) {
				validationFailed(w)
				return
			}

			buf, _ := json.Marshal(raw)
			var body struct {
				Type            *string           `json:"type"`
				Software        *string           `json:"software"`
				Version         *string           `json:"version"`
				ProxyMode       *bool             `json:"proxyMode"`
				Memory          *int32            `json:"memory"`
				Disk            *int64            `json:"disk"`
				Cores           *float64          `json:"cores"`
				NodeID          *string           `json:"nodeId"`
				GroupID         *string           `json:"groupId"`
				Port            *int32            `json:"port"`
				MaxPlayers      *int32            `json:"maxPlayers"`
				TemplateID      *string           `json:"templateId"`
				CustomJarURL    *string           `json:"customJarUrl"`
				JavaPath        *string           `json:"javaPath"`
				JvmArgs         []string          `json:"jvmArgs"`
				ServerArgs      []string          `json:"serverArgs"`
				Environment     map[string]string `json:"environment"`
				AutoStart       *bool             `json:"autoStart"`
				AutoStartOnBoot *bool             `json:"autoStartOnBoot"`
				RestartOnCrash  *bool             `json:"restartOnCrash"`
				MaxRestarts     *int32            `json:"maxRestarts"`
				ManagementType  *string           `json:"managementType"`
			}
			if err := json.Unmarshal(buf, &body); err != nil {
				validationFailed(w)
				return
			}
			// Game Server Groups are ephemeral-only; panel create cannot assign
			// standalones into groups (scaler creates GROUP members internally).
			if body.GroupID != nil && strings.TrimSpace(*body.GroupID) != "" {
				respond.Error(w, http.StatusBadRequest, "GROUP_ASSIGN_REMOVED",
					"Standalone servers cannot be assigned to groups; use tags for organization")
				return
			}
			if body.ManagementType != nil && strings.EqualFold(strings.TrimSpace(*body.ManagementType), "group") {
				respond.Error(w, http.StatusBadRequest, "GROUP_ASSIGN_REMOVED",
					"Group-managed servers are created by the scaler only")
				return
			}
			if body.JavaPath != nil && strings.TrimSpace(*body.JavaPath) != "" {
				jp := strings.TrimSpace(*body.JavaPath)
				grantable, gErr := d.grantablePermissions(r)
				if gErr != nil {
					respond.Error(w, http.StatusInternalServerError, "AUTH_ERROR", "Authorization failed")
					return
				}
				_, isAdmin := grantable["*"]
				if !strings.EqualFold(jp, "java") && !strings.EqualFold(jp, "java.exe") && !isAdmin {
					respond.Forbidden(w, "Only administrators can specify a custom Java path")
					return
				}
				if err := serverssvc.ValidateJavaPath(jp, ""); err != nil {
					respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
					return
				}
			}
			if err := serverssvc.ValidateJvmArgs(body.JvmArgs); err != nil {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
				return
			}
			if err := serverssvc.ValidateProcessEnvironment(body.Environment); err != nil {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
				return
			}

			created, svcErr := svc.Create(r.Context(), serverssvc.CreateInput{
				Name:            name,
				GroupID:         nil,
				NodeID:          body.NodeID,
				ManagementType:  nil,
				Type:            body.Type,
				Software:        body.Software,
				Version:         body.Version,
				ProxyMode:       body.ProxyMode,
				Port:            body.Port,
				Memory:          body.Memory,
				Disk:            body.Disk,
				Cores:           body.Cores,
				MaxPlayers:      body.MaxPlayers,
				TemplateID:      body.TemplateID,
				CustomJarURL:    body.CustomJarURL,
				JavaPath:        body.JavaPath,
				JvmArgs:         body.JvmArgs,
				ServerArgs:      body.ServerArgs,
				Environment:     body.Environment,
				AutoStart:       body.AutoStart,
				AutoStartOnBoot: body.AutoStartOnBoot,
				RestartOnCrash:  body.RestartOnCrash,
				MaxRestarts:     body.MaxRestarts,
			})
			if svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}

			p := principal(r)
			if p != nil {
				if err := access.EnsureServerOwner(r.Context(), created.ID, p.UserID); err != nil {
					respond.Error(w, http.StatusInternalServerError, "CREATE_ERROR", "Failed to set server owner")
					return
				}
			}

			mapped := mapServerResponse(created, nil, d.Nodes.Manager())
			serversAudit(r, "create", created.ID, map[string]any{"serverName": name})
			respond.Created(w, mapped)
		})

		// GET /api/servers/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessViewer) {
				return
			}

			row, svcErr := svc.GetByIDWithGroup(r.Context(), id)
			if svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}
			var group *serverssvc.GroupRef
			if row.GroupID != nil && row.GroupName != nil {
				group = &serverssvc.GroupRef{ID: *row.GroupID, Name: *row.GroupName}
			}
			mapped := mapServerResponse(serverssvc.ServerFromWithGroupRow(row), group, d.Nodes.Manager())
			respond.Success(w, mapped)
		})

		// PUT /api/servers/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
				return
			}

			var raw map[string]any
			if !decodeJSON(w, r, &raw) {
				return
			}
			if v, has := raw["memory"]; has && !isIntWithMin(v, 512) {
				validationFailed(w)
				return
			}
			if v, has := raw["maxPlayers"]; has && !isIntWithMin(v, 1) {
				validationFailed(w)
				return
			}
			if v, has := raw["port"]; has && !isIntInRange(v, 1, 65535) {
				validationFailed(w)
				return
			}

			buf, _ := json.Marshal(raw)
			var body struct {
				Name            *string           `json:"name"`
				ProxyMode       *bool             `json:"proxyMode"`
				Memory          *int32            `json:"memory"`
				Disk            *int64            `json:"disk"`
				Cores           *float64          `json:"cores"`
				MaxPlayers      *int32            `json:"maxPlayers"`
				AutoStart       *bool             `json:"autoStart"`
				AutoStartOnBoot *bool             `json:"autoStartOnBoot"`
				RestartOnCrash  *bool             `json:"restartOnCrash"`
				MaxRestarts     *int32            `json:"maxRestarts"`
				JvmArgs         []string          `json:"jvmArgs"`
				ServerArgs      []string          `json:"serverArgs"`
				Environment     map[string]string `json:"environment"`
			}
			if err := json.Unmarshal(buf, &body); err != nil {
				validationFailed(w)
				return
			}

			input := serverssvc.UpdateInput{
				Name:            body.Name,
				ProxyMode:       body.ProxyMode,
				Memory:          body.Memory,
				Disk:            body.Disk,
				Cores:           body.Cores,
				MaxPlayers:      body.MaxPlayers,
				AutoStart:       body.AutoStart,
				AutoStartOnBoot: body.AutoStartOnBoot,
				RestartOnCrash:  body.RestartOnCrash,
				MaxRestarts:     body.MaxRestarts,
				JvmArgs:         body.JvmArgs,
				ServerArgs:      body.ServerArgs,
				Environment:     body.Environment,
			}
			if _, has := raw["groupId"]; has {
				respond.Error(w, http.StatusBadRequest, "GROUP_ASSIGN_REMOVED",
					"Standalone servers cannot be assigned to groups; use tags for organization")
				return
			}
			if _, has := raw["javaPath"]; has {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "javaPath cannot be modified on update")
				return
			}
			if err := serverssvc.ValidateProcessEnvironment(body.Environment); err != nil {
				respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", err.Error())
				return
			}

			updated, svcErr := svc.Update(r.Context(), id, input)
			if svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}

			mapped := mapServerResponse(updated, nil, d.Nodes.Manager())
			serversAudit(r, "update", id, map[string]any{"updates": rawKeys(raw)})
			respond.Success(w, mapped)
		})

		// POST /api/servers/{id}/release
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Post("/{id}/release", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			existing, err := d.q().GetServerByID(r.Context(), id)
			if err != nil {
				respond.NotFound(w, "Server")
				return
			}
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
				return
			}
			if existing.ManagementType != db.ServerManagementTypeGROUP {
				respond.Error(w, http.StatusBadRequest, "NOT_GROUP_MANAGED", "Server is not managed by a group")
				return
			}
			updated, err := d.q().ReleaseServerFromGroup(r.Context(), id)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "RELEASE_ERROR", "Failed to release server from group")
				return
			}
			serversAudit(r, "release", id, map[string]any{"serverName": existing.Name, "previousGroupId": existing.GroupID})
			respond.Success(w, mapServerResponse(updated, nil, d.Nodes.Manager()))
		})

		// DELETE /api/servers/{id}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			force := r.URL.Query().Get("force") == "true"

			existing, err := d.q().GetServerByID(r.Context(), id)
			if err != nil {
				respond.NotFound(w, "Server")
				return
			}
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
				return
			}

			if existing.ManagementType == db.ServerManagementTypeGROUP {
				respond.Error(w, http.StatusBadRequest, "GROUP_MANAGED_SERVER",
					"Cannot delete group-managed servers directly. Release them from the group first.")
				return
			}

			if svcErr := svc.Delete(r.Context(), id, force); svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}

			serversAudit(r, "delete", id, map[string]any{"serverName": existing.Name, "force": force})
			respond.Success(w, nil)
		})

		// GET /api/servers/{id}/members
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/{id}/members", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessViewer) {
				return
			}
			members, err := svc.ListMembers(r.Context(), id)
			if err != nil {
				respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to fetch server members")
				return
			}
			respond.Success(w, members)
		})

		// PUT /api/servers/{id}/members/{userId} (add or update member ACL level)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Put("/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			userID := chi.URLParam(r, "userId")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
				return
			}

			var body struct {
				Level string `json:"level"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Level == "" {
				validationFailed(w)
				return
			}
			level := serverssvc.ParseAccessLevel(body.Level)

			if level == serverssvc.AccessOwner {
				if svcErr := access.TransferServerOwnership(r.Context(), id, userID); svcErr != nil {
					handleServersServiceErr(w, svcErr)
					return
				}
				d.Aero.InvalidateAllFleetCache() // the server's Aero token now sees the new owner's fleet
			} else if err := access.UpsertServerMember(r.Context(), id, userID, level); err != nil {
				respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update server member")
				return
			}

			serversAudit(r, "update_acl", id, map[string]any{"memberUserId": userID, "level": body.Level})
			respond.OK(w, "Server member updated")
		})

		// DELETE /api/servers/{id}/members/{userId}
		r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.update")).Delete("/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
			id := chi.URLParam(r, "id")
			userID := chi.URLParam(r, "userId")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOwner) {
				return
			}

			if svcErr := access.RemoveServerMember(r.Context(), id, userID); svcErr != nil {
				handleServersServiceErr(w, svcErr)
				return
			}

			serversAudit(r, "remove_acl", id, map[string]any{"memberUserId": userID})
			respond.OK(w, "Server member removed")
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.read")).Get("/{id}/tags", func(w http.ResponseWriter, r *http.Request) {
			if d.Tags == nil {
				respond.Error(w, http.StatusInternalServerError, "TAGS_UNAVAILABLE", "Tags service unavailable")
				return
			}
			id := chi.URLParam(r, "id")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessViewer) {
				return
			}
			rows, svcErr := d.Tags.ListForServer(r.Context(), id)
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, rows)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.update")).Put("/{id}/tags", func(w http.ResponseWriter, r *http.Request) {
			if d.Tags == nil {
				respond.Error(w, http.StatusInternalServerError, "TAGS_UNAVAILABLE", "Tags service unavailable")
				return
			}
			id := chi.URLParam(r, "id")
			if !ensureServerAccess(w, r, access, id, serverssvc.AccessOperator) {
				return
			}
			var body struct {
				TagIDs []string `json:"tagIds"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			rows, svcErr := d.Tags.SetForServer(r.Context(), id, body.TagIDs)
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, rows)
		})

		d.RegisterOrphans(r)
		d.RegisterServerTopology(r)
		d.RegisterServerPorts(r)
		d.RegisterServerActions(r)
		d.RegisterServerCommand(r)
		d.RegisterServerFiles(r)
		d.RegisterServerSnapshots(r)
		d.RegisterServerSftp(r)
		d.RegisterServerAero(r)
		d.registerServerModules(r)
	})
}
