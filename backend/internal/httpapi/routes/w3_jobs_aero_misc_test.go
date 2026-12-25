package routes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func TestW3JobsRoutesErrorsAndScopedAuthz(t *testing.T) {
	dbErr := errors.New("jobs db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) { env.deps.RegisterJobs(api) })
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "operator", "r-op",
		"jobs.read", "jobs.create", "servers.execute", "server_groups.update")

	env.db.onRowFn("GetUserRoleAndPermissions", func(args ...any) (any, error) {
		if len(args) > 0 && args[0] == "admin-1" {
			slug := "admin"
			return []any{&slug, []byte(`["*"]`)}, nil
		}
		slug := "operator"
		return []any{&slug, []byte(`[]`)}, nil
	})
	env.db.onRow("GetServerOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerMemberLevel", nil, pgx.ErrNoRows)
	env.db.onRow("GetServerGroupOwner", nil, pgx.ErrNoRows)
	env.db.onRow("GetGroupMemberLevel", nil, pgx.ErrNoRows)

	// jobs_authz.go nil principal branch.
	assert.True(t, jobCreateExtraPermDenied(nil, jobs.CreateGate{Executable: true, ExtraPerm: "servers.execute"}))

	// GET /jobs & /jobs/stats DB errors.
	env.db.onRows("ListJobs", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/jobs", adminTok, nil).Code)

	env.db.onRows("JobStatusCounts", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/jobs/stats", adminTok, nil).Code)

	// POST /jobs/maintenance DB errors for all 4 actions.
	env.db.onRows("ListStaleTrackingOnlyJobs", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": "recover-tracking"}).Code)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": "recover-stale"}).Code)

	env.db.onExec("ClearTerminalJobs", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": "clear-terminal"}).Code)

	env.db.onExec("ClearAllTrackingJobs", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs/maintenance", adminTok, map[string]any{"action": "clear-tracking", "includeTerminal": true}).Code)

	// GET /jobs/{id} non-ErrNoRows DB error.
	env.db.onRow("GetJobByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/jobs/j1", adminTok, nil).Code)

	// POST /jobs: server-scoped and group-scoped ACL denials + CreateJob DB error.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/jobs", outsiderTok, map[string]any{
		"type": string(db.JobTypeSERVERSTART), "resourceId": "s1",
	}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/jobs", outsiderTok, map[string]any{
		"type": string(db.JobTypeGROUPTEMPLATEROLLOUT), "resourceId": "g1",
	}).Code)

	env.db.onRow("CreateJob", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs", adminTok, map[string]any{
		"type": string(db.JobTypeSERVERSTART), "resourceId": "s1",
	}).Code)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs", adminTok, map[string]any{
		"type": string(db.JobTypeGROUPTEMPLATEROLLOUT), "resourceId": "g1",
	}).Code)

	// DELETE /jobs/{id} non-ErrNoRows DB error.
	env.db.onRow("CancelJob", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodDelete, "/api/jobs/j1", adminTok, nil).Code)

	// POST /jobs/cleanup DB error.
	env.db.onExec("CleanupOldJobs", 0, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/jobs/cleanup", adminTok, nil).Code)
}

func TestW3AeroAndServerAeroBranches(t *testing.T) {
	dbErr := errors.New("aero db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterAeroV1(api)
		api.Route("/servers", func(sr chi.Router) { env.deps.RegisterServerAero(sr) })
	})
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer", "servers.read", "servers.update")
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

	// Authenticate Aero plugin server token.
	aeroToken := "aero-plugin-token-w3"
	sum := sha256.Sum256([]byte(aeroToken))
	tokHash := hex.EncodeToString(sum[:])
	env.db.onRow("FindServerByAeroTokenHash", db.FindServerByAeroTokenHashRow{
		ID: "proxy-1", Name: "VelocityProxy", Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING,
	}, nil)
	_ = tokHash

	// AeroV1 error paths on GET /servers, GET /servers/{id}, GET /groups, POST /groups.
	env.db.onRow("GetAeroActorByID", nil, dbErr)
	env.db.onRow("GetServerByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/aero/v1/servers", aeroToken, nil).Code)
	assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodGet, "/api/aero/v1/servers/proxy-1", aeroToken, nil).Code)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/aero/v1/groups", aeroToken, nil).Code)

	ownerID := "admin-1"
	env.db.onRow("GetAeroActorByID", db.GetAeroActorByIDRow{ID: "proxy-1", OwnerID: &ownerID}, nil)
	env.db.onRow("GetServerByID", db.Server{
		ID: "proxy-1", Name: "VelocityProxy", NodeID: "n1",
		Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, OwnerID: &ownerID,
	}, nil)
	recBadGrp := doReq(r, http.MethodPost, "/api/aero/v1/groups", aeroToken, map[string]any{"name": ""})
	assert.Equal(t, http.StatusInternalServerError, recBadGrp.Code, recBadGrp.Body.String())

	// ServerAero ACL denied (403) across all 4 operator/owner endpoints.
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1/aero/players", outsiderTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/aero/players/kick", outsiderTok, map[string]any{"uuid": "u1"}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/aero/players/transfer", outsiderTok, map[string]any{"uuid": "u1", "proxyServerName": "lobby"}).Code)
	assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/aero/rotate-tokens", outsiderTok, nil).Code)

	// ServerAero happy paths: list players, kick player, transfer player (with proxyServerName), and rotate-tokens DB error.
	env.db.onRow("GetServerByID", db.Server{
		ID: "s1", Name: "Proxy1", NodeID: "n1",
		Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING,
	}, nil)
	var ctrlFn func(ev *services.ControlEvent) (bool, string, []byte)
	env.registerDaemon("n1", func(ev *services.ControlEvent) (bool, string, []byte) {
		return ctrlFn(ev)
	})

	ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
		return true, "", []byte(`{"players":[{"uuid":"u-1","name":"Alex"}]}`)
	}
	recPlayers := doReq(r, http.MethodGet, "/api/servers/s1/aero/players", adminTok, nil)
	assert.Equal(t, http.StatusOK, recPlayers.Code, recPlayers.Body.String())
	assert.Contains(t, recPlayers.Body.String(), "Alex")

	ctrlFn = func(_ *services.ControlEvent) (bool, string, []byte) {
		return true, "", []byte(`{"ok":true}`)
	}
	recKick := doReq(r, http.MethodPost, "/api/servers/s1/aero/players/kick", adminTok, map[string]any{
		"uuid": "u-1", "message": "bye",
	})
	assert.Equal(t, http.StatusOK, recKick.Code, recKick.Body.String())

	// Transfer resolves target via proxyServerName directly on the proxy server.
	env.db.onRow("GetServerByID", db.Server{
		ID: "s1", Name: "Proxy1", NodeID: "n1",
		Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, AeroEnabled: true,
	}, nil)
	env.db.onRow("GetServerByIDWithGroup", db.GetServerByIDWithGroupRow{
		ID: "s1", Name: "Proxy1", NodeID: "n1",
		Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, AeroEnabled: true,
	}, nil)
	recTransfer := doReq(r, http.MethodPost, "/api/servers/s1/aero/players/transfer", adminTok, map[string]any{
		"uuid": "u-1", "proxyServerName": "lobby-1",
	})
	assert.Equal(t, http.StatusOK, recTransfer.Code, recTransfer.Body.String())
	assert.Contains(t, recTransfer.Body.String(), `"proxyServerName":"lobby-1"`)

	// Rotate tokens DB error -> 500.
	env.db.onRow("GetServerByID", nil, dbErr)
	assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/aero/rotate-tokens", adminTok, nil).Code)
}

func TestW3PluginsActionsPortsBackupLogsCommandHealthTagsBranches(t *testing.T) {
	dbErr := errors.New("misc db boom")
	env := newRouteTestEnv(t)
	r := env.router(func(api chi.Router) {
		env.deps.RegisterPlugins(api)
		env.deps.RegisterBackup(api)
		env.deps.RegisterSoftwareVersions(api)
		env.deps.RegisterLogs(api)
		env.deps.RegisterClientHealth(api)
		env.deps.RegisterTags(api)
		api.Route("/servers", func(sr chi.Router) {
			env.deps.RegisterServerActions(sr)
			env.deps.RegisterServerPorts(sr)
			env.deps.RegisterServerCommand(sr)
			env.deps.RegisterServerSftp(sr)
		})
	})
	adminTok := env.adminToken()
	outsiderTok := env.sign("outsider-1", "viewer", "r-viewer",
		"servers.read", "servers.update", "servers.execute", "servers.console")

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

	t.Run("plugins custom prefetch and custom install 502 error", func(t *testing.T) {
		// Enabled custom source with cancelled context fails upstream release fetch -> 500 on prefetch, 502 on install.
		enabledJSON, err := json.Marshal([]map[string]any{{
			"id": "custom-1", "displayName": "Custom", "githubRepo": "org/repo",
			"enabled": true, "softwares": []string{"paper"}, "assetPrefixes": map[string]string{"paper": "plugin-"},
		}})
		require.NoError(t, err)
		env.db.onRow("GetSetting", db.SystemSetting{Key: "plugins.customSources", Value: string(enabledJSON), Type: "json"}, nil)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		reqCustPref := httptest.NewRequest(http.MethodPost, "/api/plugins/custom/custom-1/prefetch", nil).WithContext(ctx)
		reqCustPref.Header.Set("Authorization", "Bearer "+adminTok)
		recCustPref := httptest.NewRecorder()
		r.ServeHTTP(recCustPref, reqCustPref)
		assert.Equal(t, http.StatusOK, recCustPref.Code, recCustPref.Body.String())
		assert.Contains(t, recCustPref.Body.String(), `"sourceId":"custom-1"`)

		env.db.onRow("GetServerByID", db.Server{ID: "s1", Name: "S1", NodeID: "n1", Software: db.ServerSoftwarePAPER}, nil)
		reqCustInst := httptest.NewRequest(http.MethodPost, "/api/plugins/custom/custom-1/install/s1", nil).WithContext(ctx)
		reqCustInst.Header.Set("Authorization", "Bearer "+adminTok)
		recCustInst := httptest.NewRecorder()
		r.ServeHTTP(recCustInst, reqCustInst)
		assert.Equal(t, http.StatusBadGateway, recCustInst.Code, recCustInst.Body.String())
	})

	t.Run("actions change-version happy path and lifecycle ACL/validation/perform errors", func(t *testing.T) {
		srvStopped := db.Server{
			ID: "s1", Name: "PaperSrv", NodeID: "n1", Software: db.ServerSoftwarePAPER,
			Version: "1.21.3", Status: db.ServerStatusSTOPPED,
			ManagementType: db.ServerManagementTypeSTANDALONE,
			JvmArgs:        []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`),
		}
		srvRunning := srvStopped
		srvRunning.ID = "s-run"
		srvRunning.Status = db.ServerStatusRUNNING
		srvOffline := srvStopped
		srvOffline.ID = "s-off"
		srvOffline.NodeID = "n-off"

		// ACL denied on start.
		env.db.onRow("GetServerByID", srvStopped, nil)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/start", outsiderTok, nil).Code)

		// Register n1 with s-run in heartbeat so ComputeLiveStatus reports RUNNING -> ValidateAction rejects start with 400.
		env.registerDaemon("n1", func(_ *services.ControlEvent) (bool, string, []byte) {
			return true, "", []byte(`{"downloaded":true}`)
		})
		env.deps.Nodes.Manager().RegisterNode("n1")
		env.db.onExec("UpdateNodeLastHeartbeat", 1, nil)
		env.deps.Nodes.Manager().UpdateHeartbeat("n1", &heartbeats.Snapshot{
			NodeID:         "n1",
			Timestamp:      time.Now().UTC(),
			RunningServers: []string{"s-run"},
		})

		env.db.onRow("GetServerByID", srvRunning, nil)
		recInvalid := doReq(r, http.MethodPost, "/api/servers/s-run/start", adminTok, nil)
		assert.Equal(t, http.StatusBadRequest, recInvalid.Code, recInvalid.Body.String())

		// PerformAction error: distinct server on offline node -> 500 ACTION_NODE_UNAVAILABLE.
		env.db.onRow("GetServerByID", srvOffline, nil)
		recOffline := doReq(r, http.MethodPost, "/api/servers/s-off/start", adminTok, nil)
		assert.Equal(t, http.StatusInternalServerError, recOffline.Code, recOffline.Body.String())

		// Change-version happy path via registered daemon + UpdateServerVersionRecord.
		updatedSrv := srvStopped
		updatedSrv.Version = "1.21.4"
		env.db.onRow("GetServerByID", srvStopped, nil)
		env.db.onRow("UpdateServerVersionRecord", updatedSrv, nil)
		recCV := doReq(r, http.MethodPost, "/api/servers/s1/change-version", adminTok, map[string]any{
			"version": "1.21.4",
		})
		assert.Equal(t, http.StatusOK, recCV.Code, recCV.Body.String())
	})

	t.Run("ports ACL denied and service errors", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1/ports", outsiderTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodPost, "/api/servers/s1/ports", outsiderTok, nil).Code)
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodDelete, "/api/servers/s1/ports/alloc-1", outsiderTok, nil).Code)

		env.db.onRows("ListVisiblePortAllocations", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/servers/s1/ports", adminTok, nil).Code)

		env.db.onRow("GetServerByID", nil, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/servers/s1/ports", adminTok, nil).Code)
	})

	t.Run("backup restore error propagates 500 RESTORE_ERROR", func(t *testing.T) {
		env.db.onRow("GetSetting", nil, pgx.ErrNoRows)
		env.db.onRow("UpsertSetting", nil, dbErr)
		recRestore := doReq(r, http.MethodPost, "/api/backup/restore", adminTok, map[string]any{
			"backup": map[string]any{
				"version":    "2.0",
				"exportedAt": time.Now().UTC().Format(time.RFC3339),
				"settings":   map[string]any{"branding.siteName": "Aelion"},
			},
			"options": map[string]any{"restoreSettings": true},
		})
		assert.Equal(t, http.StatusInternalServerError, recRestore.Code, recRestore.Body.String())
	})

	t.Run("logs, servercommand, client-health, serversftp, and tags error branches", func(t *testing.T) {
		// Logs stats & create errors.
		env.db.onRow("CountAuditLogsTotal", int64(0), dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/logs/audit/stats", adminTok, nil).Code)

		env.db.onRow("CountSystemLogsTotal", int64(0), dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodGet, "/api/logs/system/stats", adminTok, nil).Code)

		env.db.onExec("InsertSystemLog", 0, dbErr)
		assert.Equal(t, http.StatusInternalServerError, doReq(r, http.MethodPost, "/api/logs/system", adminTok, map[string]any{
			"source": "api", "level": "info", "message": "hello",
		}).Code)

		// ServerCommand: AddMessage DB error + daemon returns Success=false.
		env.db.onRow("GetServerByID", db.Server{ID: "s-cmd", Name: "CmdSrv", NodeID: "n-cmd"}, nil)
		env.db.onExec("InsertConsoleLog", 0, dbErr)
		env.registerDaemon("n-cmd", func(_ *services.ControlEvent) (bool, string, []byte) {
			return false, "", nil
		})
		recCmd := doReq(r, http.MethodPost, "/api/servers/s-cmd/command", adminTok, map[string]any{"command": "say hi"})
		assert.Equal(t, http.StatusBadGateway, recCmd.Code)

		// Server SFTP ACL denied.
		assert.Equal(t, http.StatusForbidden, doReq(r, http.MethodGet, "/api/servers/s1/sftp", outsiderTok, nil).Code)

		// Tags DELETE service error (NOT_FOUND).
		env.db.onRow("GetTagByID", nil, pgx.ErrNoRows)
		assert.Equal(t, http.StatusNotFound, doReq(r, http.MethodDelete, "/api/tags/missing", adminTok, nil).Code)
	})
}
