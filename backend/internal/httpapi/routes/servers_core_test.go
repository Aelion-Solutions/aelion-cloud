package routes

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	apicommon "github.com/Aelion-Solutions/aelion-cloud/backend/internal/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	topologysvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestServersCRUDActionsOrphansPortsSFTP(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterServers(api) })
	adminTok := env.adminToken()
	opTok := env.opToken()
	viewerTok := env.viewerToken()
	now := time.Now().UTC()

	srvRow := db.Server{
		ID: "s1", Name: "Survival", NodeID: "n1",
		Software: db.ServerSoftwarePAPER, Version: "1.21.4", Port: 25565,
		Memory: 2048, MaxPlayers: 20, Status: db.ServerStatusSTOPPED,
		ManagementType: db.ServerManagementTypeSTANDALONE,
		JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
		CreatedAt: now, UpdatedAt: now,
	}

	t.Run("ensureServerAccess and ensureGroupAccess edge cases", func(t *testing.T) {
		rec := httptest.NewRecorder()
		assert.False(t, ensureServerAccess(rec, httptest.NewRequest(http.MethodGet, "/", nil), env.deps.ServersAccess, "s1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		rec2 := httptest.NewRecorder()
		assert.False(t, ensureGroupAccess(rec2, httptest.NewRequest(http.MethodGet, "/", nil), env.deps.ServersAccess, "g1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusUnauthorized, rec2.Code)
	})

	t.Run("GET /api/servers, defaults, validate-resources, GET/POST/PUT/DELETE, members, tags", func(t *testing.T) {
		env.db.onRows("ListServers", []db.Server{srvRow}, nil)
		recList := doReq(r, http.MethodGet, "/api/servers?groupId=g1&nodeId=n1&type=game&status=stopped", adminTok, nil)
		assert.Equal(t, http.StatusOK, recList.Code)
		assert.Contains(t, recList.Body.String(), "Survival")

		// Non-admin with no accessible servers receives empty list.
		env.db.onRows("ListAccessibleServerIDs", []string{}, nil)
		recEmpty := doReq(r, http.MethodGet, "/api/servers", viewerTok, nil)
		assert.Equal(t, http.StatusOK, recEmpty.Code)
		assert.Contains(t, recEmpty.Body.String(), `"data":[]`)

		// Defaults & validate-resources.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/defaults", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/validate-resources", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/validate-resources", adminTok, map[string]any{"nodeId": "", "memory": 256}).Code)
		env.db.onRow("GetNodeWithResourcesByID", db.GetNodeWithResourcesByIDRow{
			ID: "nr1", NodeID: "n1", TotalMemoryMb: 8192, TotalDiskMb: 100000, TotalCpuCores: 4, PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte(`[]`),
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/validate-resources", adminTok, map[string]any{"nodeId": "n1", "memory": 1024}).Code)

		// Create validation branches.
		badCreates := []map[string]any{
			{"name": ""},
			{"name": "s", "memory": 128},
			{"name": "s", "disk": -1},
			{"name": "s", "cores": -1},
			{"name": "s", "port": 99999},
			{"name": "s", "maxPlayers": 0},
			{"name": "s", "maxRestarts": -1},
			{"name": "s", "groupId": "g1"},
			{"name": "s", "managementType": "GROUP"},
		}
		for _, body := range badCreates {
			assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers", adminTok, body).Code)
		}

		// GET /{id} with group.
		gid := "g1"
		gname := "Lobbies"
		env.db.onRow("GetServerByIDWithGroup", db.GetServerByIDWithGroupRow{
			ID: "s1", Name: "Survival", NodeID: "n1",
			Software: db.ServerSoftwarePAPER, Version: "1.21.4", Port: 25565,
			Memory: 2048, MaxPlayers: 20, Status: db.ServerStatusSTOPPED,
			ManagementType: db.ServerManagementTypeSTANDALONE,
			JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
			GroupID: &gid, GroupName: &gname, CreatedAt: now, UpdatedAt: now,
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1", adminTok, nil).Code)

		// PUT /{id} validation + groupId blocked + valid update.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"memory": 100}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"maxPlayers": 0}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"port": 0}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"groupId": "g1"}).Code)
		env.db.onRow("GetServerByID", srvRow, nil)
		env.db.onRow("UpdateServerRow", srvRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"name": "Survival2", "memory": 4096}).Code)

		// Members GET, PUT, DELETE.
		env.db.onRows("ListServerMembersWithUser", []db.ListServerMembersWithUserRow{
			{ID: "m1", ServerID: "s1", UserID: "op-1", Level: db.ServerAccessLevelOPERATOR, Username: "op", Email: "op@example.com", CreatedAt: now, UpdatedAt: now},
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/members", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/members/op-1", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/servers/s1/members/op-1", adminTok, map[string]any{"level": "operator"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/s1/members/op-1", adminTok, nil).Code)

		// Tags GET/PUT.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/tags", adminTok, nil).Code)
		env.db.onRow("CountTagsByIDs", int64(0), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/servers/s1/tags", adminTok, map[string]any{"tagIds": []string{}}).Code)

		// Delete: 404, group-managed blocked, standalone deleted.
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/servers/missing", adminTok, nil).Code)
		groupSrv := srvRow
		groupSrv.ManagementType = db.ServerManagementTypeGROUP
		env.db.onRow("GetServerByID", groupSrv, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/servers/s1", adminTok, nil).Code)
		env.db.onRow("GetServerByID", srvRow, nil)
		// Offline pool transaction in servers.Service.Delete maps cleanly through handleServersServiceErr.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/servers/s1?force=true", adminTok, nil).Code)
	})

	t.Run("lifecycle actions, change-version, idempotency replay, and throttle", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/change-version", adminTok, "{bad").Code)
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/servers/s1/change-version", adminTok, map[string]any{"version": "1.21.4"}).Code)

		// Invalid lifecycle action -> 400.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/s1/explode", adminTok, nil).Code)

		// Missing server -> 404.
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/servers/missing/start", adminTok, nil).Code)

		// Valid start with connected daemon + idempotency replay.
		env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", nil
		})
		env.db.onRow("GetServerByID", srvRow, nil)
		env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "N1"}, nil)
		idemHdr := [2]string{"Idempotency-Key", "idem-start-1"}
		recStart := doReq(r, http.MethodPost, "/api/servers/s1/start", adminTok, nil, idemHdr)
		assert.Equal(t, http.StatusOK, recStart.Code)

		// Replay hits idempotency cache immediately without hitting throttle.
		recReplay := doReq(r, http.MethodPost, "/api/servers/s1/start", adminTok, nil, idemHdr)
		assert.Equal(t, http.StatusOK, recReplay.Code)

		// Second distinct action on same server within throttle window -> 400 ACTION_THROTTLED.
		recThrot := doReq(r, http.MethodPost, "/api/servers/s1/stop", adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, recThrot.Code)
		assert.Contains(t, recThrot.Body.String(), "ACTION_THROTTLED")

		// Pre-populated ReplayCreated and ReplaySuccess variants.
		scopeCreated := serverssvc.BuildScope("admin-1", http.MethodPost, "/api/servers/s2/start", "k-created")
		env.deps.Idempotency.SetReplay(t.Context(), scopeCreated, serverssvc.IdempotencyReplay{Kind: serverssvc.ReplayCreated, Body: []byte(`{"id":"s2"}`)})
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/servers/s2/start", adminTok, nil, [2]string{"Idempotency-Key", "k-created"}).Code)

		scopeSuccess := serverssvc.BuildScope("admin-1", http.MethodPost, "/api/servers/s2/start", "k-success")
		env.deps.Idempotency.SetReplay(t.Context(), scopeSuccess, serverssvc.IdempotencyReplay{Kind: serverssvc.ReplaySuccess, Body: []byte(`{"ok":true}`)})
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/s2/start", adminTok, nil, [2]string{"Idempotency-Key", "k-success"}).Code)

		// Unauthorized operator without grant.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/change-version", opTok, map[string]any{}).Code)
		assert.Equal(t, "", idempotencyUserID(httptest.NewRequest(http.MethodPost, "/", nil)))
	})

	t.Run("orphans cleanup preview and execute", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", adminTok, "{bad").Code)

		// No connected nodes -> empty summary.
		env2 := newRouteTestEnv(t)
		r2 := env2.router(func(api chi.Router) { api.Route("/servers", func(sr chi.Router) { env2.deps.RegisterOrphans(sr) }) })
		recNone := doReq(r2, http.MethodPost, "/api/servers/orphans/cleanup", env2.adminToken(), map[string]any{})
		assert.Equal(t, http.StatusOK, recNone.Code)
		assert.Contains(t, recNone.Body.String(), `"nodesProcessed":0`)

		// Specific node with mock daemon dryRun=true and dryRun=false.
		env.db.onRows("ListServersForDesiredSync", []db.Server{srvRow}, nil)
		recDry := doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", adminTok, map[string]any{"nodeId": "n1", "dryRun": true})
		assert.Equal(t, http.StatusOK, recDry.Code)
		recExec := doReq(r, http.MethodPost, "/api/servers/orphans/cleanup", adminTok, map[string]any{"dryRun": false})
		assert.Equal(t, http.StatusOK, recExec.Code)
	})

	t.Run("ports list, allocate, release, and SFTP server info", func(t *testing.T) {
		env.db.onRows("ListVisiblePortAllocations", []db.ServerPortAllocation{
			{ID: "pa1", ServerID: "s1", NodeID: "n1", Port: 25565, Kind: db.ServerPortKindPRIMARY, Label: "primary"},
		}, nil)
		recPorts := doReq(r, http.MethodGet, "/api/servers/s1/ports", adminTok, nil)
		assert.Equal(t, http.StatusOK, recPorts.Code)
		assert.Contains(t, recPorts.Body.String(), "25565")

		// Allocate extra port.
		env.db.onRow("GetServerByID", srvRow, nil)
		env.db.onRow("GetNodeResourcesByNodeID", db.NodeResource{NodeID: "n1", PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte(`[]`)}, nil)
		env.db.onRows("ListAllocatedPortsForNode", []int32{25565}, nil)
		env.db.onRows("ListServerPortsForNode", []int32{25565}, nil)
		env.db.onRow("CreateExtraPortAllocation", db.ServerPortAllocation{
			ID: "pa2", ServerID: "s1", NodeID: "n1", Port: 25566, Kind: db.ServerPortKindEXTRA, Label: "bluemap",
		}, nil)
		recAlloc := doReq(r, http.MethodPost, "/api/servers/s1/ports", adminTok, map[string]any{"label": "bluemap"})
		assert.Equal(t, http.StatusCreated, recAlloc.Code)

		// Delete extra port: 404 & 200.
		env.db.onRow("GetExtraPortAllocation", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/servers/s1/ports/missing", adminTok, nil).Code)
		env.db.onRow("GetExtraPortAllocation", db.ServerPortAllocation{ID: "pa2", ServerID: "s1", Kind: db.ServerPortKindEXTRA}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/s1/ports/pa2", adminTok, nil).Code)

		// SFTP server endpoint (nil guard + wired).
		(&Deps{}).RegisterServerSftp(chi.NewRouter())
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/servers/missing/sftp", adminTok, nil).Code)
		env.db.onRow("GetServerByID", srvRow, nil)
		env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "N1", Hostname: "n1.example.com"}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/s1/sftp", adminTok, nil).Code)
	})
}

func TestTopologyRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerTopology(sr) })
	})
	adminTok := env.adminToken()
	viewerTok := env.viewerToken()
	now := time.Now().UTC()

	t.Run("helpers mapTopologyError, mapRelationResponse, optionalAuditValue", func(t *testing.T) {
		for code, want := range map[string]int{
			"NOT_FOUND":     http.StatusNotFound,
			"INVALID_PROXY": http.StatusBadRequest,
			"NODE_OFFLINE":  http.StatusServiceUnavailable,
			"INTERNAL":      http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			mapTopologyError(rec, common.Err("err", code))
			assert.Equal(t, want, rec.Code)
		}
		mapped := mapRelationResponse(topologysvc.Relation{ID: "rel1", ParentID: "p1", ChildID: "c1", Role: "lobby", CreatedAt: now})
		assert.Equal(t, "rel1", mapped.ID)
		assert.Nil(t, optionalAuditValue(apicommon.OptionalString{}))
		v := "lobby"
		assert.Equal(t, &v, optionalAuditValue(apicommon.OptionalString{Set: true, Value: &v}))
	})

	proxySrv := db.Server{ID: "p1", Name: "Velocity", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusSTOPPED}
	childSrv := db.Server{ID: "c1", Name: "Lobby", NodeID: "n1", Software: db.ServerSoftwarePAPER, Status: db.ServerStatusSTOPPED}

	t.Run("proxy relations, children, attach, patch, detach, parents, resync", func(t *testing.T) {
		env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", []byte(`{"content":"[servers]\n","encoding":"utf-8"}`)
		})
		env.db.onRows("ListProxyRelationEdges", []db.ListProxyRelationEdgesRow{
			{ParentID: "p1", ChildID: "c1", ParentName: "Velocity"},
		}, nil)
		recEdges := doReq(r, http.MethodGet, "/api/servers/proxy-relations", adminTok, nil)
		assert.Equal(t, http.StatusOK, recEdges.Code)
		assert.Contains(t, recEdges.Body.String(), "Velocity")

		// Viewer with no accessible servers gets empty array.
		env.db.onRows("ListAccessibleServerIDs", []string{}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/proxy-relations", viewerTok, nil).Code)

		// GET proxy-children and proxy-parents.
		env.db.onRow("GetServerByID", proxySrv, nil)
		env.db.onRows("ListChildrenOfProxy", []db.ListChildrenOfProxyRow{
			{ID: "rel1", ParentID: "p1", ChildID: "c1", Role: db.ProxyRelationRoleLOBBY, ChildName: "Lobby", ChildStatus: db.ServerStatusSTOPPED, ChildPort: 25565, ChildHostname: "n1.example.com", ParentName: "Velocity", CreatedAt: now},
		}, nil)
		recCh := doReq(r, http.MethodGet, "/api/servers/p1/proxy-children", adminTok, nil)
		assert.Equal(t, http.StatusOK, recCh.Code)
		assert.Contains(t, recCh.Body.String(), "occupiedBackends")

		env.db.onRows("ListParentsOfServer", []db.ListParentsOfServerRow{
			{ID: "rel1", ParentID: "p1", ChildID: "c1", Role: db.ProxyRelationRoleLOBBY, ParentName: "Velocity", ChildName: "Lobby", ChildStatus: db.ServerStatusSTOPPED, ChildPort: 25565, ChildHostname: "n1.example.com", CreatedAt: now},
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/servers/c1/proxy-parents", adminTok, nil).Code)

		// POST proxy-children validation & attach.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", adminTok, map[string]any{"childId": "c1", "role": "invalid"}).Code)

		env.db.onRowFn("GetServerByID", func(args ...any) (any, error) {
			if args[0] == "p1" {
				return proxySrv, nil
			}
			if args[0] == "c1" {
				return childSrv, nil
			}
			return nil, pgx.ErrNoRows
		})
		env.db.onRow("FindOtherProxyParentForChild", nil, pgx.ErrNoRows)
		env.db.onRows("ListSiblingRelations", []db.ListSiblingRelationsRow{}, nil)
		env.db.onRow("UpsertServerRelation", db.ServerRelation{ID: "rel1", ParentID: "p1", ChildID: "c1"}, nil)
		recAttach := doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", adminTok, map[string]any{
			"childId": "c1", "role": "lobby", "configName": "lobby1",
		})
		assert.Equal(t, http.StatusOK, recAttach.Code)

		// PATCH proxy-children validation + update.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c1", adminTok, map[string]any{"role": "bogus"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c1", adminTok, map[string]any{}).Code)
		env.db.onRow("GetServerRelation", db.ServerRelation{ID: "rel1", ParentID: "p1", ChildID: "c1", Role: db.ProxyRelationRoleBACKEND}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c1", adminTok, map[string]any{"role": "try", "configName": "lobby2"}).Code)

		// DELETE proxy-children & POST proxy-resync.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/servers/p1/proxy-children/c1", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/servers/p1/proxy-resync", adminTok, nil).Code)

		// DB error mapping check.
		env.db.onRows("ListProxyRelationEdges", nil, errors.New("db fail"))
		require.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/proxy-relations", adminTok, nil).Code)
	})
}
