// groups.go ports backend/routes/groups.ts.
package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func handleGroupServiceErr(w http.ResponseWriter, err *common.ServiceError) {
	switch err.Code {
	case "NOT_FOUND":
		respond.NotFound(w, "Group")
	case "FORBIDDEN":
		respond.Forbidden(w, err.Message)
	case "CONFLICT":
		respond.Conflict(w, err.Message)
	case "NO_UPDATES", "INVALID_TEMPLATE", "INVALID_PROXY", "VALIDATION_ERROR",
		"GROUP_STATIC_MEMBERS_BLOCK_AUTOSCALE", "GROUP_NOT_EMPTY", "GROUP_NOT_PAUSED",
		"ROLLOUT_IN_PROGRESS", "NO_ACTIVE_ROLLOUT", "CAPACITY_DRAIN_IN_PROGRESS",
		"CAPACITY_DRAIN_VIA_UPDATE", "TEMPLATE_EMPTY", "NO_DRIFT", "SYNC_IN_PROGRESS":
		respond.Error(w, http.StatusBadRequest, err.Code, err.Message)
	default:
		respond.Error(w, http.StatusInternalServerError, err.Code, err.Message)
	}
}

func requireGroupAccess(w http.ResponseWriter, r *http.Request, access *servers.AccessService, level types.ServerAccessLevel) (groupID, userID string, ok bool) {
	p := principal(r)
	id := chi.URLParam(r, "id")
	allowed, _ := access.CanAccessGroup(r.Context(), p.UserID, id, level)
	if !allowed {
		respond.NotFound(w, "Group")
		return "", "", false
	}
	return id, p.UserID, true
}

func (d *Deps) transferGroupOwnership(ctx context.Context, groupID, currentOwner, newOwner string) error {
	tx, err := d.Store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := d.q().WithTx(tx)

	if err := qtx.SetServerGroupOwner(ctx, db.SetServerGroupOwnerParams{ID: groupID, OwnerID: &newOwner}); err != nil {
		return err
	}
	if currentOwner != "" {
		if err := qtx.UpsertGroupMember(ctx, db.UpsertGroupMemberParams{
			ID: store.NewID(), GroupID: groupID, UserID: currentOwner, Level: db.ServerAccessLevelOPERATOR,
		}); err != nil {
			return err
		}
	}
	if err := qtx.UpsertGroupMember(ctx, db.UpsertGroupMemberParams{
		ID: store.NewID(), GroupID: groupID, UserID: newOwner, Level: db.ServerAccessLevelOWNER,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (d *Deps) upsertGroupMemberLevel(w http.ResponseWriter, r *http.Request, access *servers.AccessService, groupID, userID string, ownerID *string, level types.ServerAccessLevel) bool {
	var err error
	if level == types.ServerAccessLevel_SERVER_ACCESS_LEVEL_OWNER {
		currentOwner := ""
		if ownerID != nil {
			currentOwner = *ownerID
		}
		if currentOwner != userID {
			err = d.transferGroupOwnership(r.Context(), groupID, currentOwner, userID)
		} else {
			err = access.UpsertGroupMember(r.Context(), groupID, userID, servers.AccessOwner)
		}
	} else {
		err = access.UpsertGroupMember(r.Context(), groupID, userID, level)
	}
	if err != nil {
		respond.Error(w, http.StatusInternalServerError, "UPDATE_ERROR", "Failed to update group member")
		return false
	}
	return true
}

func ensureProxyServerConfigAccess(w http.ResponseWriter, r *http.Request, access *servers.AccessService, serverCfg map[string]any) bool {
	if serverCfg == nil {
		return true
	}
	raw, ok := serverCfg["proxyServerId"]
	if !ok || raw == nil {
		return true
	}
	proxyID, ok := raw.(string)
	if !ok {
		return true
	}
	proxyID = strings.TrimSpace(proxyID)
	if proxyID == "" {
		return true
	}
	return ensureServerAccess(w, r, access, proxyID, servers.AccessOperator)
}

// RegisterGroups mounts /api/groups.
func (d *Deps) RegisterGroups(r chi.Router) {
	svc := d.Groups
	if svc == nil {
		return
	}
	access := d.ServersAccess

	groupAudit := func(r *http.Request, action, resourceID string, details map[string]any) {
		p := principal(r)
		if p == nil {
			return
		}
		d.Audit.FromRequest(r, p.UserID, p.Username, action, "server_groups", resourceID, details)
	}

	r.Route("/groups", func(r chi.Router) {
		d.registerGroupModules(r)
		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.read")).Get("/", func(w http.ResponseWriter, r *http.Request) {
			pq, ok := parseOptionalPagination(r.URL.Query())
			if !ok {
				respondInvalidPagination(w)
				return
			}
			data, err := svc.FindAll(r.Context(), principal(r).UserID)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			page, meta := paginateSlice(data, pq)
			respond.SuccessPaginated(w, page, meta)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.read")).Get("/{id}", func(w http.ResponseWriter, r *http.Request) {
			data, err := svc.FindByID(r.Context(), chi.URLParam(r, "id"), principal(r).UserID)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.create")).Post("/", func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if !decodeJSON(w, r, &body) {
				return
			}
			input, ok := restCreateGroupInput(body)
			if !ok {
				validationFailed(w)
				return
			}
			if !ensureProxyServerConfigAccess(w, r, access, input.ServerConfig) {
				return
			}
			input.CreatorUserID = principal(r).UserID
			data, err := svc.Create(r.Context(), input)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "create", data.ID, map[string]any{"groupName": data.Name})
			respond.Created(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Put("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, userID, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			var body map[string]any
			if !decodeJSON(w, r, &body) {
				return
			}
			input, ok := restUpdateGroupInput(body)
			if !ok {
				validationFailed(w)
				return
			}
			if !ensureProxyServerConfigAccess(w, r, access, input.ServerConfig) {
				return
			}
			input.ActorUserID = userID
			data, err := svc.Update(r.Context(), id, input)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"groupName": data.Name})
			respond.Success(w, data)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.read")).Get("/{id}/members", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessViewer)
			if !ok {
				return
			}
			members, err := d.q().ListGroupMembersWithUser(r.Context(), id)
			if err != nil {
				respond.Internal(w, "FETCH_ERROR", "Failed to fetch group members")
				return
			}
			out := make([]map[string]any, 0, len(members))
			for _, m := range members {
				out = append(out, map[string]any{
					"id": m.ID, "groupId": m.GroupID, "userId": m.UserID,
					"level":    mappers.ServerAccessLevelToJSON(mappers.ServerAccessLevelFromDb(string(m.Level))),
					"username": m.Username, "email": m.Email,
					"createdAt": m.CreatedAt, "updatedAt": m.UpdatedAt,
				})
			}
			respond.Success(w, out)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Put("/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
			groupID, _, ok := requireGroupAccess(w, r, access, servers.AccessOwner)
			if !ok {
				return
			}
			userID := chi.URLParam(r, "userId")
			var body struct {
				Level string `json:"level"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			row, err := d.q().GetServerGroupByID(r.Context(), groupID)
			if err != nil {
				respond.NotFound(w, "Group")
				return
			}
			if _, err := d.q().GetUserByID(r.Context(), userID); err != nil {
				respond.NotFound(w, "User")
				return
			}
			if !d.upsertGroupMemberLevel(w, r, access, groupID, userID, row.OwnerID, servers.ParseAccessLevel(body.Level)) {
				return
			}
			groupAudit(r, "update_acl", groupID, map[string]any{"memberUserId": userID, "level": body.Level})
			respond.OK(w, "Group member updated")
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Delete("/{id}/members/{userId}", func(w http.ResponseWriter, r *http.Request) {
			groupID, _, ok := requireGroupAccess(w, r, access, servers.AccessOwner)
			if !ok {
				return
			}
			userID := chi.URLParam(r, "userId")
			row, err := d.q().GetServerGroupByID(r.Context(), groupID)
			if err != nil {
				respond.NotFound(w, "Group")
				return
			}
			if row.OwnerID != nil && *row.OwnerID == userID {
				respond.Error(w, http.StatusBadRequest, "OWNER_REQUIRED", "Cannot remove current group owner. Transfer ownership first.")
				return
			}
			if err := d.q().DeleteGroupMember(r.Context(), db.DeleteGroupMemberParams{GroupID: groupID, UserID: userID}); err != nil {
				respond.Error(w, http.StatusInternalServerError, "DELETE_ERROR", "Failed to remove group member")
				return
			}
			groupAudit(r, "remove_acl", groupID, map[string]any{"memberUserId": userID})
			respond.OK(w, "Group member removed")
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("tags.read")).Get("/{id}/tags", func(w http.ResponseWriter, r *http.Request) {
			if d.Tags == nil {
				respond.Error(w, http.StatusInternalServerError, "TAGS_UNAVAILABLE", "Tags service unavailable")
				return
			}
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessViewer)
			if !ok {
				return
			}
			rows, svcErr := d.Tags.ListForGroup(r.Context(), id)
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
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			var body struct {
				TagIDs []string `json:"tagIds"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			rows, svcErr := d.Tags.SetForGroup(r.Context(), id, body.TagIDs)
			if svcErr != nil {
				handleTagsErr(w, svcErr.Code, svcErr.Message)
				return
			}
			respond.Success(w, rows)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/release-servers", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			released, err := svc.ReleaseServers(r.Context(), id)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "release_servers", "released": released})
			respond.Success(w, map[string]any{"released": released})
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/drain-capacity", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			var body struct {
				KickMessage *string `json:"kickMessage"`
			}
			if !decodeOptionalJSONResponse(w, r, &body) {
				return
			}
			data, err := svc.StartCapacityDrain(r.Context(), id, body.KickMessage)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "drain_capacity_start"})
			respond.Success(w, groupssvc.DataToRestGroup(data))
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/drain-capacity/cancel", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			data, err := svc.CancelCapacityDrain(r.Context(), id)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "drain_capacity_cancel"})
			respond.Success(w, groupssvc.DataToRestGroup(data))
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/template-rollout", func(w http.ResponseWriter, r *http.Request) {
			id, userID, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			var body struct {
				Mode                string `json:"mode"`
				MaxSurge            int    `json:"maxSurge"`
				DrainStrategy       string `json:"drainStrategy"`
				DrainTimeoutSeconds int    `json:"drainTimeoutSeconds"`
				DrainPlayers        *bool  `json:"drainPlayers"`
			}
			if !decodeJSON(w, r, &body) {
				return
			}
			if body.Mode != "gradual" && body.Mode != "full" {
				validationFailed(w)
				return
			}
			if body.DrainStrategy != "" && body.DrainStrategy != "passive" && body.DrainStrategy != "transfer" {
				validationFailed(w)
				return
			}
			opts := groupssvc.RolloutOptions{
				MaxSurge:            body.MaxSurge,
				DrainStrategy:       body.DrainStrategy,
				DrainTimeoutSeconds: body.DrainTimeoutSeconds,
				DrainPlayers:        body.DrainPlayers,
			}
			if body.Mode == "gradual" {
				result, err := svc.StartGradualRolloutWithOptions(r.Context(), id, opts)
				if err != nil {
					handleGroupServiceErr(w, err)
					return
				}
				groupAudit(r, "update", id, map[string]any{"action": "template_rollout_gradual"})
				respond.Success(w, result)
				return
			}
			result, err := svc.StartFullRolloutWithOptions(r.Context(), id, userID, opts)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "template_rollout_full", "jobId": result.JobID})
			respond.Success(w, result)
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/template-rollout/cancel", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			data, err := svc.CancelRollout(r.Context(), id)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "template_rollout_cancel"})
			respond.Success(w, groupssvc.DataToRestGroup(data))
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.update")).Post("/{id}/heal-circuit/reset", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOperator)
			if !ok {
				return
			}
			data, err := svc.ResetHealCircuit(r.Context(), id)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "update", id, map[string]any{"action": "heal_circuit_reset"})
			respond.Success(w, groupssvc.DataToRestGroup(data))
		})

		r.With(d.Auth.Authenticate, d.Auth.Authorize("server_groups.delete")).Delete("/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, _, ok := requireGroupAccess(w, r, access, servers.AccessOwner)
			if !ok {
				return
			}
			name, err := svc.DeleteGroup(r.Context(), id)
			if err != nil {
				handleGroupServiceErr(w, err)
				return
			}
			groupAudit(r, "delete", id, map[string]any{"groupName": name})
			respond.OK(w, "")
		})
	})
}

func restCreateGroupInput(body map[string]any) (groupssvc.CreateInput, bool) {
	name, _ := body["name"].(string)
	if strings.TrimSpace(name) == "" {
		return groupssvc.CreateInput{}, false
	}
	typeStr, _ := body["type"].(string)
	templateID, _ := body["templateId"].(string)
	if typeStr == "" || templateID == "" {
		return groupssvc.CreateInput{}, false
	}
	scalingRaw, ok := body["scaling"].(map[string]any)
	if !ok {
		return groupssvc.CreateInput{}, false
	}
	scaling, ok := mapScalingConfig(scalingRaw)
	if !ok || scaling.MinInstances > scaling.MaxInstances {
		return groupssvc.CreateInput{}, false
	}
	serverCfg, ok := body["serverConfig"].(map[string]any)
	if !ok {
		return groupssvc.CreateInput{}, false
	}
	input := groupssvc.CreateInput{
		Name: name, Type: typeStr, TemplateID: templateID,
		Scaling: scaling, ServerConfig: serverCfg,
		PlayerDistribution: "balance", StaticTemplatePolicy: "none",
	}
	if desc, ok := body["description"].(string); ok {
		input.Description = &desc
	}
	if pd, ok := body["playerDistribution"].(string); ok {
		input.PlayerDistribution = pd
	}
	if stp, ok := body["staticTemplatePolicy"].(string); ok {
		input.StaticTemplatePolicy = stp
	}
	if ns, ok := body["nodeSelector"].(map[string]any); ok {
		input.NodeSelector = mapNodeSelector(ns)
	}
	return input, true
}

func restUpdateGroupInput(body map[string]any) (groupssvc.UpdateInput, bool) {
	if len(body) == 0 {
		return groupssvc.UpdateInput{}, false
	}
	var input groupssvc.UpdateInput
	if v, ok := body["name"].(string); ok {
		input.Name = &v
	}
	if v, ok := body["description"].(string); ok {
		input.Description = &v
	}
	if v, ok := body["type"].(string); ok {
		input.Type = &v
	}
	if v, ok := body["templateId"].(string); ok {
		input.TemplateID = &v
	}
	if v, ok := body["status"].(string); ok {
		input.Status = &v
	}
	if v, ok := body["playerDistribution"].(string); ok {
		input.PlayerDistribution = &v
	}
	if v, ok := body["staticTemplatePolicy"].(string); ok {
		input.StaticTemplatePolicy = &v
	}
	if raw, ok := body["scaling"].(map[string]any); ok {
		sc, ok := mapScalingConfig(raw)
		if !ok {
			return groupssvc.UpdateInput{}, false
		}
		input.Scaling = &sc
		if _, clear := raw["capacityDrain"]; clear && raw["capacityDrain"] == nil {
			input.ClearCapacityDrain = true
		}
	}
	if raw, ok := body["serverConfig"].(map[string]any); ok {
		input.ServerConfig = raw
	}
	if raw, ok := body["nodeSelector"].(map[string]any); ok {
		input.NodeSelector = mapNodeSelector(raw)
	}
	return input, true
}

func mapScalingConfig(raw map[string]any) (groupssvc.ScalingConfig, bool) {
	var sc groupssvc.ScalingConfig
	b, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(b, &sc) != nil {
		return groupssvc.ScalingConfig{}, false
	}
	if sc.ScalingMetric == "" {
		sc.ScalingMetric = "utilization"
	}
	return sc, true
}

func mapNodeSelector(raw map[string]any) *groupssvc.NodeSelector {
	b, _ := json.Marshal(raw)
	var ns groupssvc.NodeSelector
	if json.Unmarshal(b, &ns) != nil {
		return nil
	}
	return &ns
}
