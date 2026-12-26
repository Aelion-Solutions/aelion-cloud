package routes

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	servicespb "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	groupssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	templatessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	topologysvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func newWaveERoutesHarness(t *testing.T) (chi.Router, string, string, *bool, *[]string) {
	t.Helper()
	applog.InitTest()

	ownerID := "u-admin"
	grpStaleID := "grp-stale"
	grpRollingID := "grp-rolling"
	tplID := "tpl-1"
	rev1 := int32(1)
	rev3 := int32(3)
	chk := "chk-tpl-1"
	adminSlug := "admin"

	srvProxy := db.Server{
		ID: "proxy-1", Name: "velocity-1", NodeID: "n1",
		Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, Port: 25577,
		Memory: 1024, MaxPlayers: 100, OwnerID: &ownerID,
	}
	srvLobby := db.Server{
		ID: "srv-1", Name: "lobby-1", NodeID: "n1", GroupID: &grpStaleID,
		Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, Port: 25565,
		Memory: 2048, MaxPlayers: 20, OwnerID: &ownerID, TemplateID: &tplID, TemplateRevision: &rev1,
	}
	tplRow := db.Template{
		ID: tplID, Name: "Lobby Template", Revision: rev3, FileCount: 2, Checksum: &chk,
	}

	grpStaleDeploy := []byte(`{"templateId":"tpl-1","revision":1}`)
	grpRollingDeploy := []byte(`{"templateId":"tpl-1","revision":1,"rollout":{"mode":"gradual","targetTemplateId":"tpl-1","targetRevision":3}}`)

	mdb := newMockDB()
	mdb.onRow("GetUserRoleAndPermissions", db.GetUserRoleAndPermissionsRow{Permissions: []byte(`["*"]`), RoleSlug: &adminSlug}, nil)
	mdb.onRows("ListServers", []db.Server{srvProxy, srvLobby}, nil)
	mdb.onRowFn("GetServerByID", func(args ...any) (any, error) {
		id, _ := args[0].(string)
		switch id {
		case "proxy-1":
			return srvProxy, nil
		case "srv-1":
			return srvLobby, nil
		default:
			return nil, assert.AnError
		}
	})
	mdb.onRowFn("GetServerByIDWithGroup", func(args ...any) (any, error) {
		id, _ := args[0].(string)
		if id == "proxy-1" {
			return db.GetServerByIDWithGroupRow{
				ID: srvProxy.ID, Name: srvProxy.Name, Status: srvProxy.Status, Software: srvProxy.Software,
				NodeID: srvProxy.NodeID, MaxPlayers: srvProxy.MaxPlayers,
			}, nil
		}
		return db.GetServerByIDWithGroupRow{
			ID: srvLobby.ID, Name: srvLobby.Name, Status: srvLobby.Status, Software: srvLobby.Software,
			NodeID: srvLobby.NodeID, MaxPlayers: srvLobby.MaxPlayers, GroupID: srvLobby.GroupID,
		}, nil
	})
	mdb.onRowFn("GetAeroActorByID", func(args ...any) (any, error) {
		id, _ := args[0].(string)
		return db.GetAeroActorByIDRow{ID: id, OwnerID: &ownerID}, nil
	})
	mdb.onRows("ListServersByOwnerForAero", []db.ListServersByOwnerForAeroRow{
		{ID: srvProxy.ID, Name: srvProxy.Name, Status: srvProxy.Status, Software: srvProxy.Software, NodeID: srvProxy.NodeID, MaxPlayers: srvProxy.MaxPlayers},
		{ID: srvLobby.ID, Name: srvLobby.Name, Status: srvLobby.Status, Software: srvLobby.Software, NodeID: srvLobby.NodeID, MaxPlayers: srvLobby.MaxPlayers, GroupID: srvLobby.GroupID},
	}, nil)
	mdb.onRowFn("GetTemplateByID", func(args ...any) (any, error) {
		id, _ := args[0].(string)
		if id == tplID {
			return tplRow, nil
		}
		return nil, assert.AnError
	})
	mdb.onRows("ListServerGroups", []db.ListServerGroupsRow{
		{ID: grpStaleID, Name: "lobby-stale", TemplateID: tplID, TemplateDeploy: grpStaleDeploy, Scaling: []byte(`{"enabled":true}`), Status: db.GroupStatusACTIVE, OwnerID: &ownerID},
		{ID: grpRollingID, Name: "lobby-rolling", TemplateID: tplID, TemplateDeploy: grpRollingDeploy, Scaling: []byte(`{"enabled":true}`), Status: db.GroupStatusACTIVE, OwnerID: &ownerID},
	}, nil)
	mdb.onRowFn("GetServerGroupByID", func(args ...any) (any, error) {
		id, _ := args[0].(string)
		deploy := grpStaleDeploy
		name := "lobby-stale"
		if id == grpRollingID {
			deploy = grpRollingDeploy
			name = "lobby-rolling"
		}
		return db.GetServerGroupByIDRow{
			ID: id, Name: name, Type: db.ServerTypeLOBBY, TemplateID: tplID,
			TemplateDeploy: deploy, Scaling: []byte(`{"enabled":true,"minInstances":1,"maxInstances":4}`),
			ServerConfig: []byte(`{"memory":2048}`), Status: db.GroupStatusACTIVE, OwnerID: &ownerID,
			TemplateRowID: &tplID, TemplateName: &tplRow.Name, TemplateRevision: &rev3,
			TemplateFileCount: &tplRow.FileCount, TemplateChecksum: &chk,
		}, nil
	})
	mdb.onRows("ListGroupServersForScaler", []db.ListGroupServersForScalerRow{
		{ID: srvLobby.ID, Name: srvLobby.Name, NodeID: "n1", Status: db.ServerStatusRUNNING, TemplateID: &tplID, TemplateRevision: &rev1, ManagementType: db.ServerManagementTypeGROUP},
	}, nil)
	mdb.onRows("ListGroupServerSummaries", []db.ListGroupServerSummariesRow{
		{ID: srvLobby.ID, TemplateID: &tplID, TemplateRevision: &rev1, Status: db.ServerStatusRUNNING, ManagementType: db.ServerManagementTypeGROUP},
	}, nil)
	mdb.onRows("ListNodesBasic", []db.ListNodesBasicRow{{ID: "n1", Name: "node-1"}}, nil)
	mdb.onRows("ListTemplateNodeSyncRows", []db.ListTemplateNodeSyncRowsRow{
		{ID: "sync-1", TemplateID: tplID, NodeID: "n1", Status: db.TemplateSyncStateSYNCED, Checksum: &chk, NodeName: "node-1"},
	}, nil)

	reg := sessionregistry.New()
	failBroadcast := false
	var (
		mu      sync.Mutex
		actions []string
	)
	reg.Register("n1", func(ev *servicespb.ControlEvent) error {
		mu.Lock()
		fb := failBroadcast
		var payload any
		ok := true
		switch c := ev.Event.(type) {
		case *servicespb.ControlEvent_AeroListPlayers:
			if c.AeroListPlayers.GetServerId() == "proxy-1" {
				payload = map[string]any{
					"players": []map[string]any{{"uuid": "u-player-1", "name": "Alex", "pingMs": 32, "protocolVersion": 767, "connectedAtEpochMs": time.Now().UnixMilli()}},
				}
			} else {
				payload = map[string]any{
					"players": []map[string]any{{"uuid": "u-player-1", "name": "Alex", "pingMs": 30}},
				}
			}
		case *servicespb.ControlEvent_AeroTransferPlayer:
			actions = append(actions, "transfer:"+c.AeroTransferPlayer.GetServerId()+":"+c.AeroTransferPlayer.GetPlayerUuid())
			payload = map[string]any{"ok": true}
		case *servicespb.ControlEvent_AeroKickPlayer:
			actions = append(actions, "kick:"+c.AeroKickPlayer.GetServerId()+":"+c.AeroKickPlayer.GetPlayerUuid())
			payload = map[string]any{"ok": true}
		case *servicespb.ControlEvent_AeroBroadcast:
			actions = append(actions, "aero_broadcast:"+c.AeroBroadcast.GetType())
			if fb {
				ok = false
			}
		case *servicespb.ControlEvent_ConsoleCommand:
			actions = append(actions, "console:"+c.ConsoleCommand.GetCommand())
		}
		mu.Unlock()
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), ok, "unsupported", payload)
		go reg.HandleDaemonEvent("n1", &servicespb.DaemonEvent{
			Event: &servicespb.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	q := db.New(mdb)
	st := &store.Store{Queries: q}
	cfg := &config.Config{JWT: config.JWT{Secret: testJWTSecret, ExpiresIn: "15m"}}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: "r-admin", Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: "r-viewer", Slug: "viewer", Permissions: []string{"servers.read", "templates.read"}, Hierarchy: 100},
	)
	nodeMgr := nodessvc.NewManager(reg, q, events.Nop{}, 2*time.Second)
	nodeMgr.RegisterNode("n1")
	nodeMgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{
		NodeID:         "n1",
		Timestamp:      time.Now().UTC(),
		RunningServers: []string{"proxy-1", "srv-1"},
	})
	settingsSvc := settings.NewService(st, cfg)
	nodesSvc := nodessvc.NewService(st, nodeMgr, settingsSvc, nil, cfg, events.Nop{}, audit.New(st))
	serversSvc := serverssvc.NewService(st, nodeMgr, settingsSvc, nil, nil, events.NopPublisher{})
	accessSvc := serverssvc.NewAccessService(st, rolesSvc)
	aeroSvc := aerosvc.NewService(q, nodeMgr, settingsSvc, nil, serverssvc.NewStatsCache(), nil)
	tplSvc := templatessvc.NewService(q, nodeMgr, t.TempDir())
	topoSvc := topologysvc.NewService(q, nodeMgr, nil)
	grpSvc := groupssvc.NewService(q, nodeMgr, serversSvc, accessSvc, settingsSvc, tplSvc, topoSvc, aeroSvc, events.NopPublisher{}, nil)

	deps := &Deps{
		Cfg:           cfg,
		Store:         st,
		Auth:          auth.NewMiddleware(cfg, st, rolesSvc, audit.New(st)),
		Audit:         audit.New(st),
		Nodes:         nodesSvc,
		Servers:       serversSvc,
		ServersAccess: accessSvc,
		Aero:          aeroSvc,
		Templates:     tplSvc,
		Groups:        grpSvc,
	}

	r := chi.NewRouter()
	r.Route("/api", func(api chi.Router) {
		deps.RegisterPlayers(api)
		api.Route("/servers", func(sr chi.Router) {
			deps.RegisterServerActions(sr)
		})
		deps.RegisterTemplates(api)
	})

	adminTok := issueTestToken(t, testJWTSecret, "admin", []string{"*"})
	viewerTok := issueTestToken(t, testJWTSecret, "viewer", []string{"servers.read", "templates.read"})
	return r, adminTok, viewerTok, &failBroadcast, &actions
}

func TestWaveE_PlayersBroadcastAndTemplateDriftRoutes(t *testing.T) {
	r, adminTok, viewerTok, failBroadcast, actions := newWaveERoutesHarness(t)

	doReq := func(method, path, tok string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			require.NoError(t, json.NewEncoder(&buf).Encode(body))
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// 1. GET /api/players -> aggregates & deduplicates proxy + backend.
	recList := doReq(http.MethodGet, "/api/players?search=alex", adminTok, nil)
	require.Equal(t, http.StatusOK, recList.Code, recList.Body.String())
	var listResp struct {
		Success bool `json:"success"`
		Data    struct {
			Total   int                       `json:"total"`
			Players []aerosvc.LivePlayerEntry `json:"players"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recList.Body.Bytes(), &listResp))
	assert.True(t, listResp.Success)
	require.Equal(t, 1, listResp.Data.Total)
	assert.Equal(t, "srv-1", listResp.Data.Players[0].ServerID)
	require.NotNil(t, listResp.Data.Players[0].ProxyServerID)
	assert.Equal(t, "proxy-1", *listResp.Data.Players[0].ProxyServerID)

	// 2. POST /api/players/{uuid}/transfer -> viewer denied (403), admin transfers via proxy-1.
	assert.Equal(t, http.StatusForbidden, doReq(http.MethodPost, "/api/players/u-player-1/transfer", viewerTok, map[string]any{"targetServerId": "srv-1"}).Code)
	assert.Equal(t, http.StatusBadRequest, doReq(http.MethodPost, "/api/players/u-player-1/transfer", adminTok, map[string]any{}).Code)
	assert.Equal(t, http.StatusNotFound, doReq(http.MethodPost, "/api/players/offline-uuid/transfer", adminTok, map[string]any{"targetServerId": "srv-1"}).Code)

	recXfer := doReq(http.MethodPost, "/api/players/u-player-1/transfer", adminTok, map[string]any{"targetServerId": "srv-1"})
	require.Equal(t, http.StatusOK, recXfer.Code, recXfer.Body.String())
	assert.Contains(t, recXfer.Body.String(), `"transferred":true`)
	assert.Contains(t, *actions, "transfer:proxy-1:u-player-1")

	// 3. POST /api/players/{uuid}/kick -> admin kicks via proxy-1, offline player returns 404.
	assert.Equal(t, http.StatusNotFound, doReq(http.MethodPost, "/api/players/offline-uuid/kick", adminTok, map[string]any{"reason": "bye"}).Code)
	recKick := doReq(http.MethodPost, "/api/players/u-player-1/kick", adminTok, map[string]any{"reason": "Maintenance"})
	require.Equal(t, http.StatusOK, recKick.Code, recKick.Body.String())
	assert.Contains(t, recKick.Body.String(), `"kicked":true`)
	assert.Contains(t, *actions, "kick:proxy-1:u-player-1")

	// 4. POST /api/servers/{id}/broadcast -> Aero path first, then console fallback.
	recBcast := doReq(http.MethodPost, "/api/servers/srv-1/broadcast", adminTok, map[string]any{
		"type": "title", "message": "Event starting", "subtitle": "Join lobby",
	})
	require.Equal(t, http.StatusOK, recBcast.Code, recBcast.Body.String())
	assert.Contains(t, recBcast.Body.String(), `"method":"aero"`)

	*failBroadcast = true
	recFallback := doReq(http.MethodPost, "/api/servers/srv-1/broadcast", adminTok, map[string]any{
		"type": "actionbar", "message": "Fallback notice",
	})
	require.Equal(t, http.StatusOK, recFallback.Code, recFallback.Body.String())
	assert.Contains(t, recFallback.Body.String(), `"method":"console_fallback"`)
	assert.Equal(t, http.StatusBadRequest, doReq(http.MethodPost, "/api/servers/srv-1/broadcast", adminTok, map[string]any{"type": "invalid", "message": "x"}).Code)

	// 5. GET /api/templates/{id}/drift -> returns drift report across groups.
	recDrift := doReq(http.MethodGet, "/api/templates/tpl-1/drift", viewerTok, nil)
	require.Equal(t, http.StatusOK, recDrift.Code, recDrift.Body.String())
	assert.Contains(t, recDrift.Body.String(), `"staleGroups":2`)
	assert.Contains(t, recDrift.Body.String(), `"latestRevision":3`)

	// 6. POST /api/templates/{id}/rollout-stale -> triggers stale non-rolling group, skips mid-rollout group!
	assert.Equal(t, http.StatusForbidden, doReq(http.MethodPost, "/api/templates/tpl-1/rollout-stale", viewerTok, map[string]any{"mode": "gradual"}).Code)
	assert.Equal(t, http.StatusBadRequest, doReq(http.MethodPost, "/api/templates/tpl-1/rollout-stale", adminTok, map[string]any{"mode": "bogus"}).Code)

	recRollout := doReq(http.MethodPost, "/api/templates/tpl-1/rollout-stale", adminTok, map[string]any{})
	require.Equal(t, http.StatusOK, recRollout.Code, recRollout.Body.String())
	var rolloutResp struct {
		Data templatessvc.RolloutStaleResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recRollout.Body.Bytes(), &rolloutResp))
	require.Len(t, rolloutResp.Data.TriggeredGroups, 1)
	assert.Equal(t, "grp-stale", rolloutResp.Data.TriggeredGroups[0].GroupID)
	assert.Equal(t, "gradual", rolloutResp.Data.TriggeredGroups[0].Mode)
	require.Len(t, rolloutResp.Data.SkippedGroups, 1)
	assert.Equal(t, "grp-rolling", rolloutResp.Data.SkippedGroups[0].GroupID)
	assert.Equal(t, "rollout_active", rolloutResp.Data.SkippedGroups[0].Reason)
}
