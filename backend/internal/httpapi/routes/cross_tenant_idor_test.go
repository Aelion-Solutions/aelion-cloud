package routes

import (
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestCrossTenantDestinationAndProxyIDORBlocked(t *testing.T) {
	env := newRouteTestEnv(t)

	customRoles := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{
			ID:   "r-op",
			Slug: "operator",
			Permissions: []string{
				"servers.read", "servers.update", "servers.execute",
				"server_groups.read", "server_groups.create", "server_groups.update",
			},
			Hierarchy: 200,
		},
	)
	env.deps.Roles = customRoles
	env.deps.Auth = auth.NewMiddleware(env.cfg, env.store, customRoles, env.deps.Audit)
	env.deps.ServersAccess = serverssvc.NewAccessService(env.store, customRoles)

	opRoleID := "r-op"
	opSlug := "operator"
	ownerOp := "op-1"
	ownerVictim := "victim-1"

	env.db.onRowFn("GetUserWithRoleByID", func(args ...any) (any, error) {
		if args[0].(string) == "op-1" {
			return db.GetUserWithRoleByIDRow{ID: "op-1", Username: "op", IsActive: true, RoleID: &opRoleID, RoleSlug: &opSlug}, nil
		}
		return nil, pgx.ErrNoRows
	})
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if args[0].(string) == "op-1" {
			return []any{&opSlug, []byte(`[]`)}, nil
		}
		return nil, pgx.ErrNoRows
	})

	env.db.onRowFn("GetServerAccessContext", func(args ...any) (any, error) {
		switch args[1].(string) {
		case "srv-a", "proxy-a":
			return db.GetServerAccessContextRow{ServerOwnerID: &ownerOp}, nil
		case "srv-b", "proxy-victim":
			return db.GetServerAccessContextRow{ServerOwnerID: &ownerVictim}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetGroupAccessContext", func(args ...any) (any, error) {
		switch args[1].(string) {
		case "grp-a":
			return db.GetGroupAccessContextRow{OwnerID: &ownerOp}, nil
		case "grp-b":
			return db.GetGroupAccessContextRow{OwnerID: &ownerVictim}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRowFn("GetServerByID", func(args ...any) (any, error) {
		id := args[0].(string)
		switch id {
		case "srv-a":
			return db.Server{ID: "srv-a", Name: "lobby-a", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, OwnerID: &ownerOp}, nil
		case "srv-b":
			return db.Server{ID: "srv-b", Name: "private-b", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, OwnerID: &ownerVictim}, nil
		case "proxy-victim":
			return db.Server{ID: "proxy-victim", Name: "victim-proxy", NodeID: "node-1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, OwnerID: &ownerVictim}, nil
		default:
			return nil, pgx.ErrNoRows
		}
	})
	env.db.onRows("ListAccessibleServerIDs", []string{"srv-a"}, nil)
	env.db.onRows("ListServers", []db.Server{
		{ID: "srv-a", Name: "lobby-a", NodeID: "node-1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, OwnerID: &ownerOp},
	}, nil)
	env.db.onRows("ListServerGroups", []db.ListServerGroupsRow{}, nil)

	// Mock daemon responding to AeroListPlayers so /api/players/{uuid}/transfer locates player on srv-a.
	env.registerDaemon("node-1", func(_ *services.ControlEvent) (bool, string, []byte) {
		return true, "", []byte(`{"players":[{"uuid":"player-1","name":"Steve"}]}`)
	})
	env.deps.Nodes.Manager().RegisterNode("node-1")
	env.deps.Nodes.Manager().UpdateHeartbeat("node-1", &heartbeats.Snapshot{
		NodeID:         "node-1",
		Timestamp:      time.Now().UTC(),
		RunningServers: []string{"srv-a"},
	})

	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) {
			env.deps.RegisterServerAero(sr)
			env.deps.RegisterServerActions(sr)
		})
		env.deps.RegisterPlayers(api)
		env.deps.RegisterGroups(api)
	})

	opTok := env.sign("op-1", "operator", "r-op", "servers.read", "servers.update", "servers.execute", "server_groups.read", "server_groups.create", "server_groups.update")

	t.Run("POST /api/servers/{id}/aero/players/transfer blocks cross-tenant destination server, group, and proxyServerName", func(t *testing.T) {
		recSrv := doReq(r, http.MethodPost, "/api/servers/srv-a/aero/players/transfer", opTok, map[string]any{
			"uuid":     "player-1",
			"serverId": "srv-b",
		})
		assert.Equal(t, http.StatusForbidden, recSrv.Code, "body=%s", recSrv.Body.String())

		recGrp := doReq(r, http.MethodPost, "/api/servers/srv-a/aero/players/transfer", opTok, map[string]any{
			"uuid":    "player-1",
			"groupId": "grp-b",
		})
		assert.Equal(t, http.StatusForbidden, recGrp.Code, "body=%s", recGrp.Body.String())

		recProxyName := doReq(r, http.MethodPost, "/api/servers/srv-a/aero/players/transfer", opTok, map[string]any{
			"uuid":            "player-1",
			"proxyServerName": "private-b",
		})
		assert.Equal(t, http.StatusForbidden, recProxyName.Code, "body=%s", recProxyName.Body.String())
	})

	t.Run("a custom proxy name does not open another server", func(t *testing.T) {
		customName := "private-b"
		env.db.onRowFn("GetAeroActorByID", func(...any) (any, error) {
			return db.GetAeroActorByIDRow{ID: "srv-a", OwnerID: &ownerOp}, nil
		})
		env.db.onRowFn("GetServerByIDWithGroup", func(...any) (any, error) {
			return db.GetServerByIDWithGroupRow{ID: "srv-a", Name: "lobby-a", NodeID: "node-1", OwnerID: &ownerOp}, nil
		})
		env.db.onRows("ListServersByOwnerForAero", []db.ListServersByOwnerForAeroRow{
			{ID: "srv-a", Name: "lobby-a", NodeID: "node-1", ProxyConfigName: &customName},
			{ID: "srv-b", Name: "private-b", NodeID: "node-1"},
		}, nil)
		for target, want := range map[[2]string]int{
			{"serverName", "private-b"}:      http.StatusForbidden,
			{"proxyServerName", "private-b"}: http.StatusForbidden,
			{"proxyServerName", "private b"}: http.StatusForbidden,
			{"serverName", "lobby-a"}:        http.StatusOK,
		} {
			rec := doReq(r, http.MethodPost, "/api/servers/srv-a/aero/players/transfer", opTok, map[string]any{
				"uuid": "player-1", target[0]: target[1],
			})
			assert.Equal(t, want, rec.Code, "%v body=%s", target, rec.Body.String())
		}
	})

	t.Run("POST /api/players/{uuid}/transfer blocks cross-tenant targetServerId and targetGroupId", func(t *testing.T) {
		recSrv := doReq(r, http.MethodPost, "/api/players/player-1/transfer", opTok, map[string]any{
			"targetServerId": "srv-b",
		})
		assert.Equal(t, http.StatusForbidden, recSrv.Code, "body=%s", recSrv.Body.String())

		recGrp := doReq(r, http.MethodPost, "/api/players/player-1/transfer", opTok, map[string]any{
			"targetGroupId": "grp-b",
		})
		assert.Equal(t, http.StatusForbidden, recGrp.Code, "body=%s", recGrp.Body.String())
	})

	t.Run("POST /api/servers/{id}/stop gracefulDrain blocks cross-tenant transferGroupId", func(t *testing.T) {
		rec := doReq(r, http.MethodPost, "/api/servers/srv-a/stop", opTok, map[string]any{
			"gracefulDrain":   true,
			"transferGroupId": "grp-b",
		})
		assert.Equal(t, http.StatusForbidden, rec.Code, "body=%s", rec.Body.String())
	})

	t.Run("POST /api/groups and PUT /api/groups/{id} block cross-tenant serverConfig.proxyServerId", func(t *testing.T) {
		recCreate := doReq(r, http.MethodPost, "/api/groups", opTok, map[string]any{
			"name":       "Attacker Group",
			"type":       "game",
			"templateId": "tpl-1",
			"scaling":    map[string]any{"minInstances": 1, "maxInstances": 2},
			"serverConfig": map[string]any{
				"proxyServerId": "proxy-victim",
			},
		})
		assert.Equal(t, http.StatusForbidden, recCreate.Code, "body=%s", recCreate.Body.String())

		recUpdate := doReq(r, http.MethodPut, "/api/groups/grp-a", opTok, map[string]any{
			"serverConfig": map[string]any{
				"proxyServerId": "proxy-victim",
			},
		})
		assert.Equal(t, http.StatusForbidden, recUpdate.Code, "body=%s", recUpdate.Body.String())
	})
}
