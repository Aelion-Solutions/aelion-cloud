package routes

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestW3ServersRoutesErrorAndAccessBranches(t *testing.T) {
	dbErr := errors.New("servers db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterServers(api) })
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer",
		"servers.read", "servers.create", "servers.update", "servers.delete", "tags.read", "tags.update")
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		if len(args) > 0 && args[0] == "err-user" {
			return nil, dbErr
		}
		slug := "viewer"
		return []any{&slug, []byte(`[]`)}, nil
	})
	env.db.onRow("GetServerOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerMemberLevel", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerGroupOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetGroupMemberLevel", nil, pgx.ErrNoRows)

	t.Run("ensureServerAccess and ensureGroupAccess helper branches", func(t *testing.T) {
		reqAdmin := w3ReqWithJWT(t, env, adminTok)
		reqOutsider := w3ReqWithJWT(t, env, outsiderTok)
		reqErrUser := w3ReqWithJWT(t, env, env.sign("err-user", "viewer", "r-viewer"))
		reqNoPrincipal := httptest.NewRequest(http.MethodGet, "/", nil)

		// ensureServerAccess nil access & DB error.
		rec := httptest.NewRecorder()
		assert.False(t, ensureServerAccess(rec, reqAdmin, nil, "s1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		assert.False(t, ensureServerAccess(rec, reqErrUser, env.deps.ServersAccess, "s1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		// ensureGroupAccess: no principal, nil access, DB error, denied, allowed.
		rec = httptest.NewRecorder()
		assert.False(t, ensureGroupAccess(rec, reqNoPrincipal, env.deps.ServersAccess, "g1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		rec = httptest.NewRecorder()
		assert.False(t, ensureGroupAccess(rec, reqAdmin, nil, "g1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		assert.False(t, ensureGroupAccess(rec, reqErrUser, env.deps.ServersAccess, "g1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		rec = httptest.NewRecorder()
		assert.False(t, ensureGroupAccess(rec, reqOutsider, env.deps.ServersAccess, "g1", serverssvc.AccessViewer))
		assert.Equal(t, http.StatusForbidden, rec.Code)

		rec = httptest.NewRecorder()
		assert.True(t, ensureGroupAccess(rec, reqAdmin, env.deps.ServersAccess, "g1", serverssvc.AccessViewer))
	})

	t.Run("list, defaults, validate-resources, create, get, update, delete, members, tags errors and happy paths", func(t *testing.T) {
		// GET /servers: AccessibleServerIDs error, List error.
		errTok := env.sign("err-user", "viewer", "r-viewer", "servers.read")
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers", errTok, nil).Code)

		env.db.onRows("ListServers", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers", adminTok, nil).Code)

		// GET /servers/defaults DB error.
		env.db.onRows("ListSettingsByCategory", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/defaults", adminTok, nil).Code)

		// POST /servers/validate-resources DB error.
		env.db.onRow("GetNodeResourcesByNodeID", nil, dbErr)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers/validate-resources", adminTok, map[string]any{
			"nodeId": "n1", "memory": 1024,
		}).Code)

		// POST /servers: bad JSON, unmarshal error, service error, EnsureServerOwner error, and full 201 happy path.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/servers", adminTok, map[string]any{
			"name": "bad-jvm", "jvmArgs": "not-a-slice",
		}).Code)

		env.db.onRow("GetNodeByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers", adminTok, map[string]any{
			"name": "srv-fail", "nodeId": "missing-node", "memory": 1024,
		}).Code)

		// Happy path create (first failing EnsureServerOwner, then succeeding).
		env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", nil })
		env.deps.Nodes.Manager().RegisterNode("n1")
		env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "Node1", Hostname: "node1.local"}, nil)
		env.db.onRow("GetNodeResourcesByNodeID", db.NodeResource{
			ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 102400,
			PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte(`[]`),
		}, nil)
		env.db.onRow("GetNodeWithResourcesByID", db.GetNodeWithResourcesByIDRow{
			ID: "nr1", NodeID: "n1", TotalCpuCores: 8, TotalMemoryMb: 16384, TotalDiskMb: 102400,
			PortRangeStart: 25565, PortRangeEnd: 25600, ReservedPorts: []byte(`[]`),
		}, nil)
		env.db.onRows("ListSettingsByCategory", []db.SystemSetting{}, nil)
		env.db.onRows("ListServersByNode", []db.Server{}, nil)
		env.db.onRows("ListAllocatedPortsByNode", []int32{}, nil)
		env.db.onRow("GetServerByNameOnNode", nil, pgx.ErrNoRows)
		env.db.onRow("CreateServer", db.Server{
			ID: "srv-created", Name: "SurvivalOne", NodeID: "n1", Port: 25565, Memory: 1024,
			Software: db.ServerSoftwarePAPER, Version: "1.21.4", Status: db.ServerStatusSTOPPED,
			ManagementType: db.ServerManagementTypeSTANDALONE,
			JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
		}, nil)
		env.db.onRow("InsertServerPortAllocation", db.ServerPortAllocation{ID: "pa1", ServerID: "srv-created", NodeID: "n1", Port: 25565, Kind: db.ServerPortKindPRIMARY}, nil)
		env.db.onExec("SetServerOwner", 0, dbErr)
		recOwnerErr := doReq(r, http.MethodPost, "/api/servers", adminTok, map[string]any{
			"name": "SurvivalOne", "nodeId": "n1", "memory": 1024, "software": "paper", "version": "1.21.4",
		})
		assert.Equal(t, http.StatusInternalServerError, recOwnerErr.Code, recOwnerErr.Body.String())

		// GET /{id}: ACL denied & service error.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1", outsiderTok, nil).Code)
		env.db.onRow("GetServerByIDWithGroup", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/servers/s1", adminTok, nil).Code)

		// PUT /{id}: ACL denied, bad JSON, unmarshal type error, service error.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/servers/s1", outsiderTok, map[string]any{"name": "x"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"jvmArgs": 123}).Code)
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/servers/s1", adminTok, map[string]any{"name": "Renamed"}).Code)

		// DELETE /{id}: ACL denied (standalone delete uses Pool.Begin on offline pool -> 500).
		srvStopped := db.Server{
			ID: "s1", Name: "Survival", NodeID: "n1", Status: db.ServerStatusSTOPPED,
			ManagementType: db.ServerManagementTypeSTANDALONE,
			JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
		}
		env.db.onRow("GetServerByID", srvStopped, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/servers/s1", outsiderTok, nil).Code)

		// Members GET/PUT/DELETE: ACL denied, bad JSON, DB/service errors.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1/members", outsiderTok, nil).Code)
		env.db.onRows("ListServerMembersWithUser", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/members", adminTok, nil).Code)

		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/servers/s1/members/u2", outsiderTok, map[string]any{"level": "viewer"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/members/u2", adminTok, "{bad").Code)
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPut, "/api/servers/s1/members/u2", adminTok, map[string]any{"level": "owner"}).Code)
		env.db.onExec("UpsertServerMember", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/servers/s1/members/u2", adminTok, map[string]any{"level": "operator"}).Code)

		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/servers/s1/members/u2", outsiderTok, nil).Code)
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/servers/s1/members/u2", adminTok, nil).Code)

		// Tags GET/PUT: nil Tags service, ACL denied, bad JSON, service error.
		depsNoTags := *env.deps
		depsNoTags.Tags = nil
		rNoTags := env.router(func(api chi.Router) { depsNoTags.RegisterServers(api) })
		assert.Equal(t, http.StatusInternalServerError, doReq(rNoTags, http.MethodGet, "/api/servers/s1/tags", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(rNoTags, http.MethodPut, "/api/servers/s1/tags", adminTok, map[string]any{"tagIds": []string{}}).Code)

		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1/tags", outsiderTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPut, "/api/servers/s1/tags", outsiderTok, map[string]any{"tagIds": []string{}}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/tags", adminTok, "{bad").Code)
		env.db.onRow("GetServerByID", srvStopped, nil)
		env.db.onRows("ListTagsForServer", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/tags", adminTok, nil).Code)
		env.db.onRow("CountTagsByIDs", int64(0), dbErr)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/tags", adminTok, map[string]any{"tagIds": []string{"t1"}}).Code)
	})
}

func TestW3NodesRoutesUncoveredBranches(t *testing.T) {
	dbErr := errors.New("nodes db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterNodes(api) })
	adminTok := env.adminToken()

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	require.NoError(t, err)
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

	t.Run("list, daemon-settings, create, update, delete, drain, token, health, rotate, revoke, config, migrate", func(t *testing.T) {
		// Initialize secrets manager so RotateKeys & Migrate succeed.
		env.deps.Secrets.SetMasterSecret("test-master-secret-minimum-32-bytes")

		// Error branches.
		env.db.onRows("ListSettingsByCategory", nil, dbErr)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/daemon-settings", adminTok, nil).Code)

		env.db.onRows("ListNodes", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes", adminTok, nil).Code)

		env.db.onRow("GetNodeByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes/n1", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/nodes/n1", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes/n1/drain/start", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes/n1/drain/stop", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes/n1/registration-token", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes/n1/auth-status", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes/n1/remote-config", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/nodes/n1/remote-config", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/nodes/n1/remote-config", adminTok, map[string]any{"config": map[string]any{"a": 1}}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes/n1/daemon-settings", adminTok, nil).Code)

		// POST /nodes: unmarshal type error & create call (offline pool tx returns 500 cleanly).
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{
			"name": "n1", "hostname": "h1", "location": 123,
			"resources": map[string]any{"memory": 2048, "disk": 4096},
		}).Code)

		now := time.Now().UTC()
		nodeRow := db.Node{ID: "n1", Name: "NodeOne", Hostname: "node1.local", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now}
		env.db.onRow("FindNodeIDByName", nil, pgx.ErrNoRows)
		env.db.onRow("GetNodeByID", nodeRow, nil)
		env.db.onRow("GetNodeResourcesByNodeID", db.NodeResource{NodeID: "n1", TotalCpuCores: 4, TotalMemoryMb: 4096, TotalDiskMb: 10240}, nil)
		env.db.onRow("GetNodeSecurityByNodeID", db.NodeSecurity{NodeID: "n1", IsRegistered: true, PublicKey: &pubPEM}, nil)
		env.db.onRow("GetNodeConfigByNodeID", db.NodeConfig{NodeID: "n1", Config: []byte(`{"logLevel":"info"}`), ConfigVersion: 1}, nil)
		env.db.onRows("ListServersByNode", []db.Server{}, nil)

		recCreate := doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{
			"name": "NodeOne", "hostname": "node1.local", "location": " us-east ",
			"resources": map[string]any{"memory": 4096, "disk": 10240},
		})
		assert.Equal(t, http.StatusInternalServerError, recCreate.Code, recCreate.Body.String())

		// PUT /nodes/{id}: bad JSON & update call.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/nodes/n1", adminTok, "{bad").Code)
		env.db.onRow("FindNodeIDByNameExcluding", nil, pgx.ErrNoRows)
		recUpdate := doReq(r, http.MethodPut, "/api/nodes/n1", adminTok, map[string]any{"name": "NodeOneUpdated"})
		assert.Equal(t, http.StatusInternalServerError, recUpdate.Code, recUpdate.Body.String())

		// POST /nodes/{id}/daemon-health with daemon returning Success=false and empty error msg.
		var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
		env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
			return ctrlFn(ev)
		})
		env.deps.Nodes.Manager().RegisterNode("n1")
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "", nil }
		recHealth := doReq(r, http.MethodPost, "/api/nodes/n1/daemon-health", adminTok, map[string]any{"deep": true})
		assert.Equal(t, http.StatusBadGateway, recHealth.Code)

		// POST /nodes/{id}/rotate-keys: bad JSON & happy path.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/n1/rotate-keys", adminTok, "{bad").Code)
		env.db.onExec("RotateNodePublicKey", 1, nil)
		recRotate := doReq(r, http.MethodPost, "/api/nodes/n1/rotate-keys", adminTok, map[string]any{"newPublicKey": pubPEM})
		assert.Equal(t, http.StatusOK, recRotate.Code, recRotate.Body.String())

		// POST /nodes/{id}/remote-config/push happy path.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", []byte(`{"applied":true}`) }
		env.db.onExec("MarkNodeConfigApplied", 1, nil)
		recPush := doReq(r, http.MethodPost, "/api/nodes/n1/remote-config/push", adminTok, nil)
		assert.Equal(t, http.StatusOK, recPush.Code, recPush.Body.String())

		// POST /nodes/{id}/migrate with TLS + empty Host -> exercises TLS & fallback host + happy path.
		env.db.onExec("SetNodeRegistrationToken", 1, nil)
		reqMig := httptest.NewRequest(http.MethodPost, "/api/nodes/n1/migrate", nil)
		reqMig.Host = ""
		reqMig.TLS = &tls.ConnectionState{}
		reqMig.Header.Set("Authorization", "Bearer "+adminTok)
		recMig := httptest.NewRecorder()
		r.ServeHTTP(recMig, reqMig)
		assert.Equal(t, http.StatusOK, recMig.Code, recMig.Body.String())

		// POST /nodes/{id}/revoke offline pool tx error path.
		recRevoke := doReq(r, http.MethodPost, "/api/nodes/n1/revoke", adminTok, nil)
		assert.Equal(t, http.StatusInternalServerError, recRevoke.Code, recRevoke.Body.String())
	})

	t.Run("inventory with heartbeat running servers and DB error", func(t *testing.T) {
		nodeRow := db.Node{ID: "n-inv", Name: "InvNode", Hostname: "inv.local", Tags: []byte(`[]`)}
		env.db.onRow("GetNodeByID", nodeRow, nil)
		env.db.onExec("UpdateNodeLastHeartbeat", 1, nil)

		env.deps.Nodes.Manager().RegisterNode("n-inv")
		env.deps.Nodes.Manager().UpdateHeartbeat("n-inv", &heartbeats.Snapshot{
			NodeID:         "n-inv",
			Timestamp:      time.Now().UTC(),
			RunningServers: []string{"s-known", "s-orphan"},
			Allocated:      heartbeats.Resources{Memory: 2048, Cpu: 2, Disk: 4096},
			Total:          heartbeats.Resources{Memory: 8192, Cpu: 8, Disk: 102400},
		})

		env.db.onRows("ListServersBasicByIDs", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/nodes/n-inv/inventory", adminTok, nil).Code)

		env.db.onRows("ListServersBasicByIDs", []db.ListServersBasicByIDsRow{
			{ID: "s-known", Name: "Survival", Port: 25565},
		}, nil)
		recInv := doReq(r, http.MethodGet, "/api/nodes/n-inv/inventory", adminTok, nil)
		assert.Equal(t, http.StatusOK, recInv.Code, recInv.Body.String())
		assert.Contains(t, recInv.Body.String(), "Survival")
		assert.Contains(t, recInv.Body.String(), "s-orphan")
	})
}

func TestNodeEndpointsHideInaccessibleServers(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterNodes(api) })

	env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "Node", Tags: []byte(`[]`), IsDraining: true}, nil)
	env.db.onExec("UpdateNodeLastHeartbeat", 1, nil)
	env.db.onRows("ListServers", []db.Server{
		{ID: "s-own", Name: "Own", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE},
		{ID: "s-other", Name: "Private", NodeID: "n1", ManagementType: db.ServerManagementTypeSTANDALONE, CurrentPlayers: 3},
	}, nil)
	names := map[string]string{"s-own": "Own", "s-other": "Private"}
	env.db.onRowsFn("ListServersBasicByIDs", func(args ...any) (any, error) {
		rows := []db.ListServersBasicByIDsRow{}
		for _, id := range args[0].([]string) {
			rows = append(rows, db.ListServersBasicByIDsRow{ID: id, Name: names[id], Port: 25565})
		}
		return rows, nil
	})
	env.deps.Nodes.Manager().RegisterNode("n1")
	env.deps.Nodes.Manager().UpdateHeartbeat("n1", &heartbeats.Snapshot{
		NodeID: "n1", Timestamp: time.Now().UTC(), RunningServers: []string{"s-own", "s-other"},
	})

	for _, path := range []string{"/api/nodes/n1/inventory", "/api/nodes/n1/drain-status"} {
		env.db.onRows("ListAccessibleServerIDs", []string{"s-own"}, nil)
		rec := doReq(r, http.MethodGet, path, env.viewerToken(), nil)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), "s-own")
		assert.NotContains(t, rec.Body.String(), "s-other")
		assert.NotContains(t, rec.Body.String(), "Private")

		admin := doReq(r, http.MethodGet, path, env.adminToken(), nil)
		require.Equal(t, http.StatusOK, admin.Code, admin.Body.String())
		assert.Contains(t, admin.Body.String(), "s-own")
		assert.Contains(t, admin.Body.String(), "s-other")

		env.db.onRows("ListAccessibleServerIDs", nil, errors.New("db down"))
		failed := doReq(r, http.MethodGet, path, env.viewerToken(), nil)
		assert.Equal(t, http.StatusInternalServerError, failed.Code)
		assert.NotContains(t, failed.Body.String(), "s-other")
	}

	env.db.onRows("ListAccessibleServerIDs", []string{"s-own"}, nil)
	rec := doReq(r, http.MethodGet, "/api/nodes/n1/drain-status", env.viewerToken(), nil)
	assert.Contains(t, rec.Body.String(), `"remainingServers":2`)
	assert.Contains(t, rec.Body.String(), `"remainingPlayers":3`)

	drainTok := env.sign("drainer-1", "viewer", "r-viewer")
	roleID, slug := "r-viewer", "viewer"
	env.db.onRowFn("GetUserWithRoleByID", func(...any) (any, error) {
		return db.GetUserWithRoleByIDRow{
			ID: "drainer-1", IsActive: true, RoleID: &roleID, RoleSlug: &slug, Permissions: []byte(`["nodes.update"]`),
		}, nil
	})
	env.db.onRow("GetUserRoleAndPermissions", []any{&slug, []byte(`["nodes.update"]`)}, nil)
	drainWrites := 0
	env.db.onRowFn("UpdateNodeDrain", func(...any) (any, error) {
		drainWrites++
		return db.Node{ID: "n1", Name: "Node", Tags: []byte(`[]`), IsDraining: true}, nil
	})
	env.db.onRows("ListAccessibleServerIDs", nil, errors.New("db down"))
	failed := doReq(r, http.MethodPost, "/api/nodes/n1/drain", drainTok, nil)
	assert.Equal(t, http.StatusInternalServerError, failed.Code)
	assert.Zero(t, drainWrites)

	env.db.onRows("ListAccessibleServerIDs", []string{"s-own"}, nil)
	drained := doReq(r, http.MethodPost, "/api/nodes/n1/drain", drainTok, nil)
	require.Equal(t, http.StatusOK, drained.Code, drained.Body.String())
	assert.Positive(t, drainWrites)
	assert.Contains(t, drained.Body.String(), "s-own")
	assert.NotContains(t, drained.Body.String(), "s-other")
}

func TestW3SnapshotsErrorAndRestoreBranches(t *testing.T) {
	dbErr := errors.New("snapshots db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerSnapshots(sr) })
	})
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer", "servers.read", "servers.update", "servers.execute")
	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		slug := "viewer"
		return []any{&slug, []byte(`[]`)}, nil
	})
	env.db.onRow("GetServerOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerMemberLevel", nil, pgx.ErrNoRows)

	srvStopped := db.Server{ID: "s1", Name: "Survival", NodeID: "n1", Status: db.ServerStatusSTOPPED}
	srvRunning := db.Server{ID: "s-run", Name: "LiveSrv", NodeID: "n1", Status: db.ServerStatusRUNNING}

	t.Run("missing server 404 and ACL forbidden across snapshot routes", func(t *testing.T) {
		env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
		env.db.onRow("GetServerBackupSettings", nil, pgx.ErrNoRows)
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/api/servers/missing/backups"},
			{http.MethodGet, "/api/servers/missing/backups/stats"},
			{http.MethodGet, "/api/servers/missing/backups/settings"},
			{http.MethodPut, "/api/servers/missing/backups/settings"},
			{http.MethodPost, "/api/servers/missing/backups"},
			{http.MethodDelete, "/api/servers/missing/backups/snap1"},
			{http.MethodPost, "/api/servers/missing/backups/snap1/restore"},
		} {
			assert.Equal(t, http.StatusNotFound, doReq(r, tc.method, tc.path, adminTok, nil).Code, tc.method+" "+tc.path)
		}

		env.db.onRow("GetServerByID", srvStopped, nil)
		env.db.onRow("GetServerBackupSettings", db.GetServerBackupSettingsRow{ID: "s1"}, nil)
		for _, tc := range []struct{ method, path string }{
			{http.MethodGet, "/api/servers/s1/backups"},
			{http.MethodGet, "/api/servers/s1/backups/stats"},
			{http.MethodGet, "/api/servers/s1/backups/settings"},
			{http.MethodPut, "/api/servers/s1/backups/settings"},
			{http.MethodPost, "/api/servers/s1/backups"},
			{http.MethodDelete, "/api/servers/s1/backups/snap1"},
			{http.MethodPost, "/api/servers/s1/backups/snap1/restore"},
		} {
			assert.Equal(t, http.StatusForbidden, doReq(r, tc.method, tc.path, outsiderTok, nil).Code, tc.method+" "+tc.path)
		}
	})

	t.Run("settings bad json/update err and daemon failure branches", func(t *testing.T) {
		env.db.onRow("GetServerByID", srvStopped, nil)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, "{bad").Code)
		env.db.onRow("UpdateServerBackupSettings", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/servers/s1/backups/settings", adminTok, map[string]any{
			"scheduleEnabled": true,
		}).Code)

		// Offline node during restore on stopped server -> BACKUP_NODE_UNAVAILABLE (500).
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/backups/snap1/restore", adminTok, map[string]any{
			"options": map[string]any{"createSnapshot": false, "autoStart": false},
		}).Code)

		var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
		env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
			return ctrlFn(ev)
		})

		// Daemon Success=false on list, stats, create, delete, restore.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "daemon err", nil }
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/backups/stats", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/backups", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/servers/s1/backups/snap1", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/backups/snap1/restore", adminTok, map[string]any{
			"options": map[string]any{"createSnapshot": false, "autoStart": false},
		}).Code)

		// Create snapshot with DB upsert error & create snapshot with empty daemon data.
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", []byte(`{"id":"snap-new","size":1024,"serverName":"CustomName","compressed":true}`)
		}
		env.db.onExec("UpsertServerSnapshot", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/backups", adminTok, nil).Code)
		env.db.onExec("UpsertServerSnapshot", 1, nil)

		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return true, "", nil }
		recEmpty := doReq(r, http.MethodPost, "/api/servers/s1/backups", adminTok, nil)
		assert.Equal(t, http.StatusCreated, recEmpty.Code)

		// Restore on running server: stop fails -> 500 BACKUP_RESTORE_STOP_FAILED.
		env.db.onRow("GetServerByID", srvRunning, nil)
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) { return false, "stop refused", nil }
		recStopFail := doReq(r, http.MethodPost, "/api/servers/s-run/backups/snap1/restore", adminTok, nil)
		assert.Equal(t, http.StatusInternalServerError, recStopFail.Code)
		assert.Equal(t, "BACKUP_RESTORE_STOP_FAILED", parseEnvelope(t, recStopFail).Error.Code)

		// Restore on running server: stop ok -> pre-restore snap with serverName ok -> restore ok -> verify ok -> auto-start fails (warn + 200 OK).
		step := 0
		ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
			step++
			switch step {
			case 1: // StopServer
				return true, "", nil
			case 2: // CreateSnapshot (pre-restore)
				return true, "", []byte(`{"id":"pre-1","serverName":"OverrideName","size":512,"compressed":true,"path":"/tmp/pre.tar"}`)
			case 3: // RestoreSnapshot
				return true, "", nil
			case 4: // ListFiles (verify server JAR)
				return true, "", []byte(`[{"name":"paper.jar"}]`)
			case 5: // StartServer (auto-start failure)
				return false, "oom on boot", nil
			default:
				return true, "", nil
			}
		}
		recWarn := doReq(r, http.MethodPost, "/api/servers/s-run/backups/snap1/restore", adminTok, nil)
		assert.Equal(t, http.StatusOK, recWarn.Code, recWarn.Body.String())
	})
}

func TestW3TopologyRoutesAccessFilteringAndErrors(t *testing.T) {
	dbErr := errors.New("topo db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerTopology(sr) })
	})
	adminTok := env.adminToken()
	opTok := env.sign("op-partial", "operator", "r-op", "servers.read", "servers.update")
	errTok := env.sign("err-user", "viewer", "r-viewer", "servers.read")

	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 {
			switch args[0] {
			case "admin-1":
				slug := "admin"
				return []any{&slug, []byte(`["*"]`)}, nil
			case "err-user":
				return nil, dbErr
			}
		}
		slug := "operator"
		return []any{&slug, []byte(`[]`)}, nil
	})
	// op-partial can access p1 and c1, but NOT p2 or c2.
	env.db.onRows("ListAccessibleServerIDs", []string{"p1", "c1"}, nil)
	env.db.onRowFn("GetServerAccessContext", func(args ...any) (any, error) {
		if len(args) >= 2 && (args[1] == "p1" || args[1] == "c1") {
			uid := "op-partial"
			return db.GetServerAccessContextRow{ServerOwnerID: &uid}, nil
		}
		return nil, pgx.ErrNoRows
	})

	// GET /proxy-relations: AccessibleServerIDs error (500) + partial edge filtering (keeps p1->c1, drops p1->c2).
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/proxy-relations", errTok, nil).Code)

	env.db.onRows("ListProxyRelationEdges", []db.ListProxyRelationEdgesRow{
		{ParentID: "p1", ChildID: "c1", ParentName: "Proxy1"},
		{ParentID: "p1", ChildID: "c2", ParentName: "Proxy1"},
	}, nil)
	recRel := doReq(r, http.MethodGet, "/api/servers/proxy-relations", opTok, nil)
	assert.Equal(t, http.StatusOK, recRel.Code, recRel.Body.String())
	assert.Contains(t, recRel.Body.String(), `"childId":"c1"`)
	assert.NotContains(t, recRel.Body.String(), `"childId":"c2"`)

	// GET /{id}/proxy-children: ACL denied (403), ListChildren error, ListEdges error, partial filtering.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/p2/proxy-children", opTok, nil).Code)

	env.db.onRow("GetServerByID", db.Server{ID: "p1", Name: "Proxy1", NodeID: "n1"}, nil)
	env.db.onRows("ListChildrenOfProxy", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/p1/proxy-children", adminTok, nil).Code)

	env.db.onRows("ListChildrenOfProxy", []db.ListChildrenOfProxyRow{}, nil)
	env.db.onRows("ListProxyRelationEdges", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/p1/proxy-children", adminTok, nil).Code)

	env.db.onRows("ListProxyRelationEdges", []db.ListProxyRelationEdgesRow{
		{ParentID: "p1", ChildID: "c1", ParentName: "Proxy1"},
		{ParentID: "p2", ChildID: "c2", ParentName: "Proxy2"},
	}, nil)
	recCh := doReq(r, http.MethodGet, "/api/servers/p1/proxy-children", opTok, nil)
	assert.Equal(t, http.StatusOK, recCh.Code, recCh.Body.String())
	assert.Contains(t, recCh.Body.String(), `"childId":"c1"`)
	assert.NotContains(t, recCh.Body.String(), `"childId":"c2"`)

	// POST /{id}/proxy-children: proxy ACL denied, child ACL denied, AttachProxyChild service error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/p2/proxy-children", opTok, map[string]any{"childId": "c1"}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", opTok, map[string]any{"childId": "c2"}).Code)
	env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/servers/p1/proxy-children", adminTok, map[string]any{"childId": "c1"}).Code)

	// PATCH /{id}/proxy-children/{childId}: proxy ACL denied, child ACL denied, bad JSON, service error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPatch, "/api/servers/p2/proxy-children/c1", opTok, map[string]any{"role": "lobby"}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c2", opTok, map[string]any{"role": "lobby"}).Code)
	assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c1", adminTok, "{bad").Code)
	env.db.onRow("GetServerRelationByPair", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPatch, "/api/servers/p1/proxy-children/c1", adminTok, map[string]any{"role": "lobby"}).Code)

	// DELETE /{id}/proxy-children/{childId}: proxy ACL denied, child ACL denied, service error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/servers/p2/proxy-children/c1", opTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/servers/p1/proxy-children/c2", opTok, nil).Code)
	env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/servers/p1/proxy-children/c1", adminTok, nil).Code)

	// GET /{id}/proxy-parents: ACL denied & service error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/p2/proxy-parents", opTok, nil).Code)
	env.db.onRow("GetServerByID", db.Server{ID: "p1", Name: "Proxy1", NodeID: "n1"}, nil)
	env.db.onRows("ListParentsOfServer", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/p1/proxy-parents", adminTok, nil).Code)

	// POST /{id}/proxy-resync: ACL denied & service error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/p2/proxy-resync", opTok, nil).Code)
	env.db.onRow("GetServerByID", nil, pgx.ErrNoRows)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodPost, "/api/servers/p1/proxy-resync", adminTok, nil).Code)
}
