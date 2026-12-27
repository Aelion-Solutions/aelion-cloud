package routes

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/httpapi/respond"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

var playerLogSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizePlayerAuditVal(s string) string {
	return strings.TrimSpace(playerLogSanitizer.Replace(s))
}

func (d *Deps) loadAccessibleAeroServers(ctx context.Context, userID string, level db.ServerAccessLevel) ([]aerosvc.LivePlayerServer, error) {
	if d.Servers == nil || d.ServersAccess == nil {
		return nil, nil
	}
	accessLevel := serverssvc.AccessViewer
	if level == db.ServerAccessLevelOPERATOR {
		accessLevel = serverssvc.AccessOperator
	}
	all, ids, err := d.ServersAccess.AccessibleServerIDs(ctx, userID, accessLevel)
	if err != nil {
		return nil, err
	}
	if !all && len(ids) == 0 {
		return []aerosvc.LivePlayerServer{}, nil
	}
	rows, err := d.Servers.List(ctx, serverssvc.ListFilter{}, ids, all)
	if err != nil {
		return nil, err
	}
	groupNames := make(map[string]string)
	if d.Store != nil && d.Store.Queries != nil {
		if groups, gErr := d.Store.Queries.ListServerGroups(ctx, nil); gErr == nil {
			for _, g := range groups {
				groupNames[g.ID] = g.Name
			}
		}
	}

	var runtimeMap livestatus.RuntimeMap
	if d.Nodes != nil {
		runtimeMap = serverssvc.BuildRuntimeMap(d.Nodes.Manager())
	}
	out := make([]aerosvc.LivePlayerServer, 0, len(rows))
	for _, row := range rows {
		if !aerosvc.SoftwareSupportsAero(row.Software) {
			continue
		}
		mapped := serverssvc.ToResponse(row, nil, serverssvc.RuntimeFor(runtimeMap, row.NodeID))
		if !strings.EqualFold(mapped.LiveStatus, "running") {
			continue
		}
		var groupName *string
		if row.GroupID != nil {
			if gn, ok := groupNames[*row.GroupID]; ok && gn != "" {
				nameCopy := gn
				groupName = &nameCopy
			}
		}
		out = append(out, aerosvc.LivePlayerServer{
			ID:        row.ID,
			Name:      row.Name,
			NodeID:    row.NodeID,
			Software:  row.Software,
			GroupID:   row.GroupID,
			GroupName: groupName,
		})
	}
	return out, nil
}

// RegisterPlayers mounts live network player directory & action routes directly
// on r (avoiding middleware-only chi groups).
func (d *Deps) RegisterPlayers(r chi.Router) {
	// GET /api/players/{uuid}/avatar — mounted before the Aero guard so
	// console player heads work on all servers regardless of Aero config.
	d.registerPlayerAvatar(r)

	if d.Aero == nil {
		return
	}

	// GET /api/players?search=&serverId=&groupId=
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.read")).Get("/players", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}
		targets, err := d.loadAccessibleAeroServers(r.Context(), p.UserID, db.ServerAccessLevelVIEWER)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to list live players")
			return
		}
		q := r.URL.Query()
		result := d.Aero.ListLiveNetworkPlayers(r.Context(), targets, aerosvc.LivePlayersFilter{
			Search:   q.Get("search"),
			ServerID: q.Get("serverId"),
			GroupID:  q.Get("groupId"),
		})
		respond.Success(w, result)
	})

	// POST /api/players/{uuid}/transfer
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/players/{uuid}/transfer", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}
		playerUUID := strings.TrimSpace(chi.URLParam(r, "uuid"))
		if playerUUID == "" {
			validationFailed(w)
			return
		}

		var body struct {
			TargetServerID string `json:"targetServerId"`
			TargetGroupID  string `json:"targetGroupId"`
			ServerID       string `json:"serverId"`
			GroupID        string `json:"groupId"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		targetServerID := strings.TrimSpace(body.TargetServerID)
		if targetServerID == "" {
			targetServerID = strings.TrimSpace(body.ServerID)
		}
		targetGroupID := strings.TrimSpace(body.TargetGroupID)
		if targetGroupID == "" {
			targetGroupID = strings.TrimSpace(body.GroupID)
		}
		if targetServerID == "" && targetGroupID == "" {
			respond.Error(w, http.StatusBadRequest, "VALIDATION_ERROR", "targetServerId or targetGroupId is required")
			return
		}

		targets, err := d.loadAccessibleAeroServers(r.Context(), p.UserID, db.ServerAccessLevelOPERATOR)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to locate player")
			return
		}
		found := d.Aero.LocateLivePlayer(r.Context(), targets, playerUUID)
		if found == nil {
			respond.Error(w, http.StatusNotFound, "PLAYER_NOT_FOUND", "Player is not currently online on any accessible server")
			return
		}
		actorServerID := found.PreferredControlServerID()
		if !ensureServerAccess(w, r, d.ServersAccess, actorServerID, serverssvc.AccessOperator) {
			return
		}
		if !d.ensureTransferDestinationAccess(w, r, actorServerID, targetServerID, "", targetGroupID, "", "") {
			return
		}

		res, svcErr := d.Aero.TransferAeroPlayer(r.Context(), aerosvc.AeroTransferPlayerInput{
			ServerID:       actorServerID,
			UUID:           found.UUID,
			ServerIDTarget: targetServerID,
			GroupID:        targetGroupID,
		})
		if svcErr != nil {
			respond.Error(w, aeroTransferErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}

		targetLabel := res.ProxyServerName
		if targetLabel == "" {
			if targetServerID != "" {
				targetLabel = targetServerID
			} else {
				targetLabel = targetGroupID
			}
		}
		if d.Audit != nil {
			d.Audit.FromRequest(r, p.UserID, sanitizePlayerAuditVal(p.Username), "player.transfer", "players", sanitizePlayerAuditVal(found.UUID), map[string]any{
				"uuid":           sanitizePlayerAuditVal(found.UUID),
				"username":       sanitizePlayerAuditVal(found.Username),
				"sourceServerId": sanitizePlayerAuditVal(actorServerID),
				"target":         sanitizePlayerAuditVal(targetLabel),
			})
		}
		respond.Success(w, map[string]any{
			"transferred": true,
			"target":      targetLabel,
		})
	})

	// POST /api/players/{uuid}/kick
	r.With(d.Auth.Authenticate, d.Auth.Authorize("servers.execute")).Post("/players/{uuid}/kick", func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		if p == nil {
			respond.Unauthorized(w, "")
			return
		}
		playerUUID := strings.TrimSpace(chi.URLParam(r, "uuid"))
		if playerUUID == "" {
			validationFailed(w)
			return
		}

		var body struct {
			Reason  string `json:"reason"`
			Message string `json:"message"`
		}
		_ = decodeJSONOptional(r, &body)
		reason := sanitizePlayerAuditVal(body.Reason)
		if reason == "" {
			reason = sanitizePlayerAuditVal(body.Message)
		}

		targets, err := d.loadAccessibleAeroServers(r.Context(), p.UserID, db.ServerAccessLevelOPERATOR)
		if err != nil {
			respond.Error(w, http.StatusInternalServerError, "FETCH_ERROR", "Failed to locate player")
			return
		}
		found := d.Aero.LocateLivePlayer(r.Context(), targets, playerUUID)
		if found == nil {
			respond.Error(w, http.StatusNotFound, "PLAYER_NOT_FOUND", "Player is not currently online on any accessible server")
			return
		}
		actorServerID := found.PreferredControlServerID()
		if !ensureServerAccess(w, r, d.ServersAccess, actorServerID, serverssvc.AccessOperator) {
			return
		}

		if svcErr := d.Aero.KickAeroPlayer(r.Context(), aerosvc.AeroKickPlayerInput{
			ServerID: actorServerID,
			UUID:     found.UUID,
			Message:  reason,
		}); svcErr != nil {
			respond.Error(w, aeroKickErrStatus(svcErr.Code), svcErr.Code, svcErr.Message)
			return
		}
		if d.Audit != nil {
			d.Audit.FromRequest(r, p.UserID, sanitizePlayerAuditVal(p.Username), "player.kick", "players", sanitizePlayerAuditVal(found.UUID), map[string]any{
				"uuid":           sanitizePlayerAuditVal(found.UUID),
				"username":       sanitizePlayerAuditVal(found.Username),
				"sourceServerId": sanitizePlayerAuditVal(actorServerID),
				"reason":         reason,
			})
		}
		respond.Success(w, map[string]any{"kicked": true})
	})
}
