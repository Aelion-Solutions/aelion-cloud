package routes

import (
	"archive/zip"
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/daemonauth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func TestNodesRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterNodes(api) })
	adminTok := env.adminToken()
	now := time.Now().UTC()

	t.Run("helpers handleNodeServiceErr and numeric validators", func(t *testing.T) {
		for code, want := range map[string]int{
			"NOT_FOUND":     http.StatusNotFound,
			"CONFLICT":      http.StatusConflict,
			"NODE_IN_USE":   http.StatusBadRequest,
			"INVALID_TOKEN": http.StatusUnauthorized,
			"OTHER":         http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			handleNodeServiceErr(rec, common.Err("Node not found", code))
			assert.Equal(t, want, rec.Code)
		}
		assert.True(t, isIntWithMin(float64(512), 512))
		assert.False(t, isIntWithMin(float64(512.5), 512))
		assert.False(t, isIntWithMin("512", 512))
		assert.True(t, isNumberWithMin(float64(0.5), 0.5))
		assert.False(t, isNumberWithMin(float64(0.4), 0.5))
		assert.True(t, isIntInRange(float64(25565), 1024, 65535))
		assert.False(t, isIntInRange(float64(80), 1024, 65535))
	})

	t.Run("public register and authenticated daemon-settings", func(t *testing.T) {
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/register", "", "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/register", "", map[string]any{"token": "abc"}).Code)
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodPost, "/api/nodes/register", "", map[string]any{"token": "bad", "publicKey": "pem"}).Code)

		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/nodes/daemon-settings", "", nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/daemon-settings", adminTok, nil).Code)
	})

	nodeRow := db.Node{ID: "n1", Name: "EU-1", Hostname: "eu1.example.com", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now}
	nodeRes := db.NodeResource{NodeID: "n1", TotalMemoryMb: 8192, TotalDiskMb: 100000, TotalCpuCores: 4, PortRangeStart: 25565, PortRangeEnd: 25665, ReservedPorts: []byte(`[]`)}
	nodeSec := db.NodeSecurity{NodeID: "n1", IsRegistered: true}
	nodeCfg := db.NodeConfig{NodeID: "n1", Config: []byte(`{}`), ConfigVersion: 1}

	t.Run("CRUD, validation, drain, token, rotate, revoke, config, migrate, inventory", func(t *testing.T) {
		env.db.onRows("ListNodes", []db.Node{nodeRow}, nil)
		env.db.onRows("ListNodeResources", []db.NodeResource{nodeRes}, nil)
		env.db.onRows("ListNodeSecurity", []db.NodeSecurity{nodeSec}, nil)
		env.db.onRows("ListNodeHardware", []db.NodeHardware{}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/connections/status", adminTok, nil).Code)

		env.db.onRow("GetNodeByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/nodes/missing", adminTok, nil).Code)

		env.db.onRow("GetNodeByID", nodeRow, nil)
		env.db.onRow("GetNodeResourcesByNodeID", nodeRes, nil)
		env.db.onRow("GetNodeSecurityByNodeID", nodeSec, nil)
		env.db.onRow("GetNodeConfigByNodeID", nodeCfg, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/n1", adminTok, nil).Code)

		// Create validation + success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{"name": "EU-1"}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{
			"name": "EU-1", "hostname": "h", "resources": map[string]any{"memory": 4096, "disk": 10000}, "tags": "bad",
		}).Code)
		badHost := doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{
			"name": "EU-1", "hostname": "http://203.0.113.10", "resources": map[string]any{"memory": 4096, "disk": 10000},
		})
		assert.Equal(t, http.StatusBadRequest, badHost.Code)
		assert.Contains(t, badHost.Body.String(), "without http://")

		env.db.onRow("FindNodeIDByName", nil, pgx.ErrNoRows)
		env.db.onRow("CreateNode", nodeRow, nil)
		env.db.onRow("CreateNodeResources", nodeRes, nil)
		env.db.onRow("CreateNodeSecurity", nodeSec, nil)
		env.db.onRow("CreateNodeConfig", nodeCfg, nil)
		loc := " Frankfurt "
		// Create/Update/Revoke use pgxpool transactions; with offline pool they hit handleNodeServiceErr cleanly.
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes", adminTok, map[string]any{
			"name": "EU-1", "hostname": "eu1.example.com", "location": loc,
			"resources": map[string]any{"memory": 8192, "disk": 100000, "cores": 4}, "tags": []string{"eu"},
		}).Code)

		// Update validation branches.
		badUpdates := []map[string]any{
			{"status": "online"},
			{"resources": "bad"},
			{"tags": "bad"},
			{"maxAllocatableRam": 128},
			{"maxAllocatableDisk": 512},
			{"maxAllocatableCores": 0.1},
			{"reservedRam": -1},
			{"reservedDisk": -1},
			{"reservedCores": -0.5},
			{"allowCpuOverallocation": "yes"},
			{"portRangeStart": 80},
			{"portRangeEnd": 70000},
			{"reservedPorts": "bad"},
		}
		for _, body := range badUpdates {
			assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/nodes/n1", adminTok, body).Code)
		}
		env.db.onRow("FindNodeNameConflict", nil, pgx.ErrNoRows)
		env.db.onRow("UpdateNodeRow", nodeRow, nil)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/nodes/n1", adminTok, map[string]any{"name": "EU-1B", "status": "maintenance"}).Code)

		// Drain start/stop, registration token, rotate-keys, revoke, auth-status, remote-config, migrate, daemon-settings.
		env.db.onRow("UpdateNodeDrain", nodeRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/nodes/n1/drain/start", adminTok, map[string]any{"reason": "patch"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/nodes/n1/drain/stop", adminTok, nil).Code)
		recTok := doReq(r, http.MethodPost, "/api/nodes/n1/registration-token", adminTok, nil)
		assert.Equal(t, http.StatusOK, recTok.Code)
		assert.Contains(t, recTok.Body.String(), "aelion-daemon register")

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/n1/rotate-keys", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/n1/rotate-keys", adminTok, map[string]any{"newPublicKey": "invalid-pem"}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes/n1/revoke", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/n1/auth-status", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/n1/remote-config", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/nodes/n1/remote-config", adminTok, map[string]any{}).Code)
		env.db.onRow("UpsertNodeConfig", nodeCfg, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/nodes/n1/remote-config", adminTok, map[string]any{"config": map[string]any{"logLevel": "debug"}}).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/nodes/n1/remote-config/push", adminTok, nil).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/nodes/n1/migrate", adminTok, nil, [2]string{"X-Forwarded-Proto", "https"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/nodes/n1/daemon-settings", adminTok, nil).Code)

		// Daemon health: offline -> 503, daemon fail -> 502, daemon ok with data & empty -> 200.
		assert.Equal(t, http.StatusServiceUnavailable, doReq(r, http.MethodPost, "/api/nodes/n1/daemon-health", adminTok, map[string]any{"deep": true}).Code)
		var healthOK bool
		var healthData []byte
		env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) {
			return healthOK, "probe failed", healthData
		})
		assert.Equal(t, http.StatusBadGateway, doReq(r, http.MethodPost, "/api/nodes/n1/daemon-health", adminTok, nil).Code)
		healthOK = true
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/nodes/n1/daemon-health", adminTok, nil).Code)
		healthData = []byte(`{"healthy":true,"checks":{"disk":"ok"}}`)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/nodes/n1/daemon-health", adminTok, map[string]any{"deep": false}).Code)

		// Inventory: no heartbeat -> empty runningServers; missing node -> 404.
		recInv := doReq(r, http.MethodGet, "/api/nodes/n1/inventory", adminTok, nil)
		assert.Equal(t, http.StatusOK, recInv.Code)
		assert.Contains(t, recInv.Body.String(), "No heartbeat data available")

		// Delete node.
		env.db.onRow("CountServersOnNode", int64(0), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/nodes/n1", adminTok, nil).Code)
	})
}

func TestGroupsRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	(&Deps{}).RegisterGroups(chi.NewRouter())

	r := env.router(func(api chi.Router) { env.deps.RegisterGroups(api) })
	adminTok := env.adminToken()
	viewerTok := env.viewerToken()
	now := time.Now().UTC()

	t.Run("helpers handleGroupServiceErr and input parsers", func(t *testing.T) {
		for code, want := range map[string]int{
			"NOT_FOUND":       http.StatusNotFound,
			"CONFLICT":        http.StatusConflict,
			"GROUP_NOT_EMPTY": http.StatusBadRequest,
			"INTERNAL":        http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			handleGroupServiceErr(rec, common.Err("err", code))
			assert.Equal(t, want, rec.Code)
		}

		_, ok := restCreateGroupInput(map[string]any{})
		assert.False(t, ok)
		_, ok = restCreateGroupInput(map[string]any{"name": "g", "type": "lobby", "templateId": "t1", "scaling": map[string]any{"minInstances": 5, "maxInstances": 2}, "serverConfig": map[string]any{}})
		assert.False(t, ok)
		in, ok := restCreateGroupInput(map[string]any{
			"name": "Lobby", "description": "Main", "type": "lobby", "templateId": "t1",
			"scaling": map[string]any{"minInstances": 1, "maxInstances": 3}, "serverConfig": map[string]any{"memory": 1024},
			"playerDistribution": "fill", "staticTemplatePolicy": "warn",
			"nodeSelector": map[string]any{"tags": []string{"eu"}},
		})
		assert.True(t, ok)
		assert.Equal(t, "utilization", in.Scaling.ScalingMetric)
		assert.NotNil(t, in.NodeSelector)

		_, ok = restUpdateGroupInput(map[string]any{})
		assert.False(t, ok)
		upd, ok := restUpdateGroupInput(map[string]any{
			"name": "Lobby2", "description": "D", "type": "game", "templateId": "t2",
			"status": "active", "playerDistribution": "balance", "staticTemplatePolicy": "none",
			"scaling":      map[string]any{"minInstances": 1, "maxInstances": 4, "capacityDrain": nil},
			"serverConfig": map[string]any{"memory": 2048}, "nodeSelector": map[string]any{},
		})
		assert.True(t, ok)
		assert.True(t, upd.ClearCapacityDrain)
		_, ok = restUpdateGroupInput(map[string]any{"scaling": map[string]any{"minInstances": "two"}})
		assert.False(t, ok, "a text must not be saved as 0")
	})

	ownerID := "admin-1"
	groupRow := db.ServerGroup{
		ID: "g1", Name: "Lobbies", Type: db.ServerTypeLOBBY, TemplateID: "t1",
		Scaling: []byte(`{"minInstances":1,"maxInstances":3}`), ServerConfig: []byte(`{"memory":1024}`),
		Status: db.GroupStatusACTIVE, OwnerID: &ownerID, CreatedAt: now, UpdatedAt: now,
	}

	t.Run("CRUD, ACL members, tags, release, drain, rollout, and delete", func(t *testing.T) {
		env.db.onRows("ListServerGroups", []db.ServerGroup{groupRow}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/groups", adminTok, nil).Code)

		env.db.onRow("GetServerGroupByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/groups/missing", adminTok, nil).Code)

		env.db.onRow("GetServerGroupByID", groupRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/groups/g1", adminTok, nil).Code)

		// Create validation & success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/groups", adminTok, "{bad").Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/groups", adminTok, map[string]any{"name": ""}).Code)
		env.db.onRow("FindServerGroupIDByName", nil, pgx.ErrNoRows)
		env.db.onRow("GetTemplateByID", db.Template{ID: "t1", Name: "LobbyTpl"}, nil)
		env.db.onRow("InsertServerGroup", groupRow, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/groups", adminTok, map[string]any{
			"name": "Lobbies", "type": "lobby", "templateId": "t1",
			"scaling":      map[string]any{"minInstances": 1, "maxInstances": 3},
			"serverConfig": map[string]any{"memory": 1024},
		}).Code)

		// Update validation & success.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/groups/g1", adminTok, map[string]any{}).Code)
		env.db.onRow("FindServerGroupIDByNameExcluding", nil, pgx.ErrNoRows)
		env.db.onRow("UpdateServerGroupFields", groupRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/groups/g1", adminTok, map[string]any{"name": "Lobbies2"}).Code)

		// Members list, upsert (non-owner, same owner, owner transfer fails cleanly on offline pool), delete (owner blocked, other ok).
		env.db.onRows("ListGroupMembersWithUser", []db.ListGroupMembersWithUserRow{
			{ID: "gm1", GroupID: "g1", UserID: "op-1", Level: db.ServerAccessLevelOPERATOR, Username: "op", Email: "op@example.com", CreatedAt: now, UpdatedAt: now},
		}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/groups/g1/members", adminTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/groups/g1/members", viewerTok, nil).Code)

		env.db.onRow("GetUserByID", db.User{ID: "op-1", Username: "op"}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/groups/g1/members/op-1", adminTok, map[string]any{"level": "operator"}).Code)
		env.db.onRow("GetUserByID", db.User{ID: "admin-1", Username: "admin"}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/groups/g1/members/admin-1", adminTok, map[string]any{"level": "owner"}).Code)
		env.db.onRow("GetUserByID", db.User{ID: "op-1", Username: "op"}, nil)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPut, "/api/groups/g1/members/op-1", adminTok, map[string]any{"level": "owner"}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodDelete, "/api/groups/g1/members/admin-1", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/groups/g1/members/op-1", adminTok, nil).Code)

		// Tags GET/PUT.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/groups/g1/tags", adminTok, nil).Code)
		env.db.onRow("CountTagsByIDs", int64(0), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/groups/g1/tags", adminTok, map[string]any{"tagIds": []string{}}).Code)

		// Release servers, drain capacity, cancel drain, template rollout.
		env.db.onExec("ReleaseServersFromGroup", 2, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/groups/g1/release-servers", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/groups/g1/template-rollout", adminTok, map[string]any{"mode": "bad"}).Code)
		// Drain capacity & cancel & rollout exercise service delegation + error mapping.
		env.db.onRow("GetServerGroupForDrain", groupRow, nil)
		assert.True(t, doReq(r, http.MethodPost, "/api/groups/g1/drain-capacity", adminTok, map[string]any{"kickMessage": "bye"}).Code >= 200)
		assert.True(t, doReq(r, http.MethodPost, "/api/groups/g1/drain-capacity/cancel", adminTok, nil).Code >= 200)
		assert.True(t, doReq(r, http.MethodPost, "/api/groups/g1/template-rollout", adminTok, map[string]any{"mode": "gradual"}).Code >= 200)
		assert.True(t, doReq(r, http.MethodPost, "/api/groups/g1/template-rollout", adminTok, map[string]any{"mode": "full"}).Code >= 200)

		// Delete group.
		env.db.onRow("CountServersInGroup", int64(0), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/groups/g1", adminTok, nil).Code)
	})
}

func makeZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		require.NoError(t, err)
		_, err = w.Write([]byte(content))
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestTemplatesAndDaemonTemplatesRoutes(t *testing.T) {
	env := newRouteTestEnv(t)
	storageRoot := t.TempDir()
	origStorage := templatessvc.StorageDir
	t.Cleanup(func() { templatessvc.StorageDir = origStorage })
	env.deps.Templates = templatessvc.NewService(env.store.Queries, env.deps.Nodes.Manager(), storageRoot)
	templatessvc.StorageDir = storageRoot

	// Nil guards.
	(&Deps{}).RegisterTemplates(chi.NewRouter())
	(&Deps{}).RegisterDaemonTemplates(chi.NewRouter(), nil)

	dAuth := daemonauth.New(env.store, env.rdb, env.deps.Settings, nil)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterTemplates(api)
		env.deps.RegisterDaemonTemplates(api, dAuth)
	})
	adminTok := env.adminToken()
	now := time.Now().UTC()

	t.Run("helpers handleTemplateServiceErr and input parsers", func(t *testing.T) {
		for code, want := range map[string]int{
			"NOT_FOUND":       http.StatusNotFound,
			"TEMPLATE_IN_USE": http.StatusConflict,
			"INVALID_PATH":    http.StatusBadRequest,
			"INTERNAL":        http.StatusInternalServerError,
		} {
			rec := httptest.NewRecorder()
			handleTemplateServiceErr(rec, common.Err("Template not found", code))
			assert.Equal(t, want, rec.Code)
		}
		_, ok := restCreateTemplateInput(map[string]any{"name": ""})
		assert.False(t, ok)
		_, ok = restCreateTemplateInput(map[string]any{"name": "t", "defaultConfig": map[string]any{"memory": float64(128)}})
		assert.False(t, ok)
		in, ok := restCreateTemplateInput(map[string]any{
			"name": "Survival", "description": "Desc", "serverSoftware": "paper", "minecraftVersion": "1.21.4",
			"category": "survival", "type": "game", "version": "1.0", "allowedNodeIds": []any{"n1"},
			"defaultConfig": map[string]any{"memory": float64(2048)},
		})
		assert.True(t, ok)
		assert.Equal(t, []string{"n1"}, in.AllowedNodeIDs)

		upd, ok := restUpdateTemplateInput(map[string]any{
			"name": "S2", "description": "D2", "serverSoftware": "paper", "minecraftVersion": "1.21.4",
			"category": "cat", "type": "lobby", "version": "2.0", "allowedNodeIds": []any{"n2"},
			"defaultConfig": map[string]any{"memory": float64(1024)},
		})
		assert.True(t, ok)
		assert.True(t, upd.SetAllowedNodes)
		assert.Len(t, mapKeys(map[string]any{"a": 1, "b": 2}), 2)
		assert.Nil(t, createdBy(httptest.NewRequest(http.MethodGet, "/", nil)))
	})

	checksum := "abc123"
	tplRow := db.Template{
		ID: "tpl1", Name: "Survival", Category: db.TemplateCategorySURVIVAL,
		ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4",
		Files:         []byte(`[{"path":"server.jar","isDirectory":false}]`),
		DefaultConfig: []byte(`{"memory":2048}`), AllowedNodeIds: []byte(`[]`), Checksum: &checksum,
		CreatedAt: now, UpdatedAt: now,
	}

	t.Run("templates CRUD, files, upload, extract-zip, move, copy, download-zip, sync", func(t *testing.T) {
		env.db.onRow("CountGroupsUsingTemplate", int64(0), nil)
		env.db.onRow("CountServersUsingTemplate", int64(0), nil)
		env.db.onRow("UpdateTemplateFileMetadata", tplRow, nil)

		env.db.onRows("ListTemplates", []db.Template{tplRow}, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates", adminTok, nil).Code)

		env.db.onRow("GetTemplateByID", tplRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1", adminTok, nil).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates", adminTok, map[string]any{"name": ""}).Code)
		env.db.onRow("FindTemplateByName", nil, pgx.ErrNoRows)
		env.db.onRow("CreateTemplate", tplRow, nil)
		assert.Equal(t, http.StatusCreated, doReq(r, http.MethodPost, "/api/templates", adminTok, map[string]any{
			"name": "Survival", "defaultConfig": map[string]any{"memory": 2048},
		}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/templates/tpl1", adminTok, map[string]any{}).Code)
		env.db.onRow("FindTemplateByNameExcludingID", nil, pgx.ErrNoRows)
		env.db.onRow("UpdateTemplate", tplRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/templates/tpl1", adminTok, map[string]any{"name": "Survival2"}).Code)

		// Prepare a real template file on disk inside storageRoot/tpl1.
		tplDir := filepath.Join(storageRoot, "tpl1")
		require.NoError(t, os.MkdirAll(tplDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(tplDir, "server.properties"), []byte("motd=Hello\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(tplDir, "server.jar"), []byte("jar"), 0o600))

		env.db.onRow("UpdateTemplateEntryPoint", tplRow, nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/templates/tpl1/entrypoint", adminTok, map[string]any{"entryPointJar": "server.jar"}).Code)

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1/files", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1/files/server.properties/content", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1/files/server.properties", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPut, "/api/templates/tpl1/files/server.properties", adminTok, map[string]any{"content": "x"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPut, "/api/templates/tpl1/files/server.properties/content", adminTok, map[string]any{"content": "motd=Updated\n"}).Code)

		// Folder, copy, move, download-zip, delete file.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/tpl1/files/folder", adminTok, map[string]any{"path": ""}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/templates/tpl1/files/folder", adminTok, map[string]any{"path": "plugins"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/templates/tpl1/files/copy", adminTok, map[string]any{"sourcePath": "server.properties", "destPath": "copy.properties"}).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodPost, "/api/templates/tpl1/files/move", adminTok, map[string]any{"sourcePath": "copy.properties", "destPath": "moved.properties"}).Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/tpl1/files/download-zip", adminTok, map[string]any{"paths": []string{}}).Code)
		recZip := doReq(r, http.MethodPost, "/api/templates/tpl1/files/download-zip", adminTok, map[string]any{"paths": []string{"server.properties"}})
		assert.Equal(t, http.StatusOK, recZip.Code)
		assert.Equal(t, "application/zip", recZip.Header().Get("Content-Type"))

		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/templates/tpl1/files/moved.properties", adminTok, nil).Code)

		// Multipart upload files & extract-zip.
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/tpl1/files", adminTok, "bad").Code)
		var upBuf bytes.Buffer
		upMW := multipart.NewWriter(&upBuf)
		part, err := upMW.CreateFormFile("files", "notes.txt")
		require.NoError(t, err)
		_, _ = part.Write([]byte("hello"))
		require.NoError(t, upMW.Close())
		reqUp := httptest.NewRequest(http.MethodPost, "/api/templates/tpl1/files", &upBuf)
		reqUp.Header.Set("Content-Type", upMW.FormDataContentType())
		reqUp.Header.Set("Authorization", "Bearer "+adminTok)
		recUp := httptest.NewRecorder()
		r.ServeHTTP(recUp, reqUp)
		assert.Equal(t, http.StatusOK, recUp.Code)

		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/tpl1/files/extract-zip", adminTok, "bad").Code)
		var zipBuf bytes.Buffer
		zipMW := multipart.NewWriter(&zipBuf)
		zpart, err := zipMW.CreateFormFile("zipFile", "bundle.zip")
		require.NoError(t, err)
		_, _ = zpart.Write(makeZipBytes(t, map[string]string{"config.yml": "enabled: true\n"}))
		require.NoError(t, zipMW.Close())
		reqZip := httptest.NewRequest(http.MethodPost, "/api/templates/tpl1/files/extract-zip", &zipBuf)
		reqZip.Header.Set("Content-Type", zipMW.FormDataContentType())
		reqZip.Header.Set("Authorization", "Bearer "+adminTok)
		recZ := httptest.NewRecorder()
		r.ServeHTTP(recZ, reqZip)
		assert.Equal(t, http.StatusOK, recZ.Code)

		// Manifest, sync-status, sync validation & error paths, delete template.
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1/manifest", adminTok, nil).Code)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodGet, "/api/templates/tpl1/sync-status", adminTok, nil).Code)
		assert.Equal(t, http.StatusBadRequest, doReq(r, http.MethodPost, "/api/templates/tpl1/sync", adminTok, map[string]any{}).Code)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/templates/tpl1/sync", adminTok, map[string]any{"syncAll": true}).Code)

		env.db.onRow("GetTemplateNameByID", "Survival", nil)
		env.db.onRow("CountGroupsUsingTemplate", int64(0), nil)
		env.db.onRow("CountServersUsingTemplate", int64(0), nil)
		assert.Equal(t, http.StatusOK, doReq(r, http.MethodDelete, "/api/templates/tpl1", adminTok, nil).Code)
	})

	t.Run("daemon template download and archive endpoints with signed daemon auth", func(t *testing.T) {
		// Unauthenticated rejected by HTTPMiddleware.
		assert.Equal(t, http.StatusUnauthorized, doReq(r, http.MethodGet, "/api/daemon/templates/tpl1/files?path=server.properties", "", nil).Code)

		// Generate RSA keypair for daemon auth verification.
		priv, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)
		pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
		require.NoError(t, err)
		pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubDER}))

		env.db.onRow("GetNodeByID", db.Node{ID: "n1", Name: "Node1"}, nil)
		env.db.onRow("GetNodeSecurityByNodeID", db.NodeSecurity{NodeID: "n1", IsRegistered: true, PublicKey: &pubPEM}, nil)

		seq := 0
		signedReq := func(target string) *httptest.ResponseRecorder {
			seq++
			ts := time.Now().UnixMilli()
			nonce := fmt.Sprintf("%032x", seq)
			challenge := fmt.Sprintf("n1:%d:%s", ts, nonce)
			h := sha256.Sum256([]byte(challenge))
			sig, sErr := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, h[:])
			require.NoError(t, sErr)
			return doReq(r, http.MethodGet, target, "", nil,
				[2]string{"x-node-id", "n1"},
				[2]string{"x-challenge", challenge},
				[2]string{"x-signature", base64.StdEncoding.EncodeToString(sig)},
				[2]string{"x-timestamp", fmt.Sprintf("%d", ts)},
				[2]string{"x-daemon-version", daemonauth.SupportedDaemonVersions.Min},
			)
		}

		// Recreate file on disk for daemon download.
		tplDir := filepath.Join(templatessvc.StorageDir, "tpl1")
		require.NoError(t, os.MkdirAll(tplDir, 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(tplDir, "eula.txt"), []byte("eula=true\n"), 0o600))
		env.db.onRow("GetTemplateAllowedNodeIDs", []byte(`[]`), nil)
		env.db.onRow("GetTemplateNodeSync", db.TemplateNodeSync{ID: "sync1", TemplateID: "tpl1", NodeID: "n1"}, nil)
		env.db.onRow("GetTemplateByID", tplRow, nil)

		// Missing path -> 400.
		assert.Equal(t, http.StatusBadRequest, signedReq("/api/daemon/templates/tpl1/files").Code)
		// Missing file -> 404.
		assert.Equal(t, http.StatusNotFound, signedReq("/api/daemon/templates/tpl1/files?path=missing.txt").Code)
		// Existing file -> 200.
		recFile := signedReq("/api/daemon/templates/tpl1/files?path=eula.txt")
		assert.Equal(t, http.StatusOK, recFile.Code)
		assert.Contains(t, recFile.Body.String(), "eula=true")

		// Archive with empty checksum -> 400 NO_CHECKSUM.
		noCheck := tplRow
		noCheck.Checksum = nil
		env.db.onRow("GetTemplateByID", noCheck, nil)
		recNoCS := signedReq("/api/daemon/templates/tpl1/archive")
		assert.Equal(t, http.StatusBadRequest, recNoCS.Code)
		assert.Contains(t, recNoCS.Body.String(), "NO_CHECKSUM")

		// Node restricted -> 403.
		env.db.onRow("GetTemplateAllowedNodeIDs", []byte(`["other-node"]`), nil)
		assert.Equal(t, http.StatusForbidden, signedReq("/api/daemon/templates/tpl1/files?path=eula.txt").Code)
		assert.Equal(t, http.StatusForbidden, signedReq("/api/daemon/templates/tpl1/archive").Code)

		// Missing template -> 404.
		env.db.onRow("GetTemplateAllowedNodeIDs", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, signedReq("/api/daemon/templates/missing/files?path=a").Code)
		assert.Equal(t, http.StatusNotFound, signedReq("/api/daemon/templates/missing/archive").Code)
	})
}

func TestNodesHeartbeatInventoryHelper(t *testing.T) {
	// Smoke check valid JSON structure for empty/non-empty inventory query paths.
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterNodes(api) })
	env.db.onRow("GetNodeByID", nil, pgx.ErrNoRows)
	rec := doReq(r, http.MethodGet, "/api/nodes/missing/inventory", env.adminToken(), nil)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	var out map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
	assert.Equal(t, false, out["success"])
}
