package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	services "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/heartbeats"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

// waveEStubDB wraps mcpStubDB with additional Wave E query handlers (node
// inventory, metrics, notifications, schedules, group rollout, aero fleet).
type waveEStubDB struct {
	*mcpStubDB
	channels   []db.NotificationChannel
	deliveries []db.NotificationDelivery
	tasks      []db.ScheduledTask
	srvSamples []db.ServerMetricsSample
	fleetPts   []db.ListFleetMetricsSamplesRow
}

func (d *waveEStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListServersBasicByIDs"):
		out := make([]any, 0, len(d.servers))
		for _, s := range d.servers {
			out = append(out, db.ListServersBasicByIDsRow{ID: s.ID, Name: s.Name, Port: s.Port})
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListNotificationChannels"):
		out := make([]any, 0, len(d.channels))
		for _, c := range d.channels {
			out = append(out, c)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListNotificationDeliveries"):
		out := make([]any, 0, len(d.deliveries))
		for _, dl := range d.deliveries {
			out = append(out, dl)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListScheduledTasks"):
		out := make([]any, 0, len(d.tasks))
		for _, task := range d.tasks {
			out = append(out, task)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListServerMetricsSamples"):
		out := make([]any, 0, len(d.srvSamples))
		for _, s := range d.srvSamples {
			out = append(out, s)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListFleetMetricsSamples"):
		out := make([]any, 0, len(d.fleetPts))
		for _, fp := range d.fleetPts {
			out = append(out, fp)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListGroupServerSummaries"):
		out := make([]any, 0, len(d.servers))
		for _, s := range d.servers {
			out = append(out, db.ListGroupServerSummariesRow{
				ID: s.ID, TemplateID: s.TemplateID, TemplateRevision: s.TemplateRevision,
				Status: s.Status, CurrentPlayers: s.CurrentPlayers, ManagementType: s.ManagementType,
			})
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListTemplateNodeSyncRows"):
		chk := "chk-1"
		return &mcpRows{items: []any{db.ListTemplateNodeSyncRowsRow{
			ID: "sync-1", TemplateID: "tpl-1", NodeID: "n1", Status: db.TemplateSyncStateSYNCED,
			Checksum: &chk, NodeName: "node-1",
		}}}, nil
	case strings.Contains(sql, "ListServersByOwnerForAero"):
		out := make([]any, 0, len(d.servers))
		for _, s := range d.servers {
			out = append(out, db.ListServersByOwnerForAeroRow{
				ID: s.ID, Name: s.Name, Status: s.Status, Software: s.Software,
				NodeID: s.NodeID, MaxPlayers: s.MaxPlayers, CurrentPlayers: s.CurrentPlayers,
				GroupID: s.GroupID,
			})
		}
		return &mcpRows{items: out}, nil
	default:
		return d.mcpStubDB.Query(ctx, sql, args...)
	}
}

func (d *waveEStubDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	switch {
	case strings.Contains(sql, "GetServerByIDWithGroup"):
		id, _ := args[0].(string)
		if s, ok := d.servers[id]; ok {
			return scanStructRow(db.GetServerByIDWithGroupRow{
				ID: s.ID, Name: s.Name, Status: s.Status, Software: s.Software,
				NodeID: s.NodeID, MaxPlayers: s.MaxPlayers, CurrentPlayers: s.CurrentPlayers,
				GroupID: s.GroupID,
			})
		}
		return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetAeroActorByID"):
		id, _ := args[0].(string)
		if s, ok := d.servers[id]; ok {
			return scanStructRow(db.GetAeroActorByIDRow{ID: s.ID, OwnerID: s.OwnerID})
		}
		return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetServerGroupForDrain"):
		id, _ := args[0].(string)
		if g, ok := d.groups[id]; ok {
			return scanStructRow(db.GetServerGroupForDrainRow{
				ID: g.ID, Name: g.Name, Status: g.Status, Scaling: g.Scaling, TemplateDeploy: g.TemplateDeploy,
			})
		}
		return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "UpdateNodeDrain"):
		id, _ := args[0].(string)
		if n, ok := d.nodes[id]; ok {
			return scanStructRow(n)
		}
		return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
	case strings.Contains(sql, "GetServerGroupByID"):
		id, _ := args[0].(string)
		if g, ok := d.groups[id]; ok {
			tpl := d.templates[g.TemplateID]
			rev := tpl.Revision
			fc := tpl.FileCount
			return scanStructRow(db.GetServerGroupByIDRow{
				ID: g.ID, Name: g.Name, Description: g.Description, Type: g.Type,
				TemplateID: g.TemplateID, TemplateDeploy: g.TemplateDeploy, Scaling: g.Scaling,
				ServerConfig: g.ServerConfig, NodeSelector: g.NodeSelector,
				PlayerDistribution: g.PlayerDistribution, StaticTemplatePolicy: g.StaticTemplatePolicy,
				Status: g.Status, OwnerID: g.OwnerID, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
				TemplateRowID: &tpl.ID, TemplateName: &tpl.Name, TemplateRevision: &rev,
				TemplateFileCount: &fc, TemplateChecksum: tpl.Checksum,
			})
		}
		return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
	default:
		return d.mcpStubDB.QueryRow(ctx, sql, args...)
	}
}

func (d *waveEStubDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return d.mcpStubDB.Exec(ctx, sql, args...)
}

func newWaveEMCPHandler(t *testing.T, allowMutations bool) (*Handler, string, string, *[]string) {
	t.Helper()
	applog.InitTest()

	origStorage := templates.StorageDir
	tplRoot := t.TempDir()
	t.Cleanup(func() { templates.StorageDir = origStorage })

	const secret = "mcp-wave-e-jwt-secret-32-chars!!"
	adminKey := "aelion_wavee_admin_key"
	roKey := "aelion_wavee_ro_key"

	adminRoleID := "r-admin"
	adminSlug := "admin"
	viewerRoleID := "r-viewer"
	viewerSlug := "viewer"
	ownerID := "u-admin"
	grpID := "grp-1"
	tplID := "tpl-1"
	oldRev := int32(1)
	chk := "chk-1"
	now := time.Now().UTC()

	base := &mcpStubDB{
		keys: map[string]db.ApiKey{
			auth.HashAPIKey(auth.StripAPIKeyPrefix(adminKey)): {
				ID: "k-adm", UserID: "u-admin", Permissions: []byte(`["*"]`),
			},
			auth.HashAPIKey(auth.StripAPIKeyPrefix(roKey)): {
				ID: "k-ro", UserID: "u-viewer", Permissions: []byte(`["servers.read"]`),
			},
		},
		users: map[string]db.GetUserWithRoleByIDRow{
			"u-admin":  {ID: "u-admin", Username: "admin", IsActive: true, RoleID: &adminRoleID, RoleSlug: &adminSlug},
			"u-viewer": {ID: "u-viewer", Username: "viewer", IsActive: true, RoleID: &viewerRoleID, RoleSlug: &viewerSlug},
		},
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin":  {Permissions: []byte(`["*"]`), RoleSlug: &adminSlug},
			"u-viewer": {Permissions: []byte(`["servers.read"]`), RoleSlug: &viewerSlug},
		},
		nodes: map[string]db.Node{
			"n1": {ID: "n1", Name: "node-1", Hostname: "node1.local", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now},
		},
		servers: map[string]db.Server{
			"proxy-1": {
				ID: "proxy-1", Name: "velocity-1", NodeID: "n1",
				Software: db.ServerSoftwareVELOCITY, Status: db.ServerStatusRUNNING, Port: 25577,
				Memory: 1024, MaxPlayers: 200, OwnerID: &ownerID,
			},
			"srv-1": {
				ID: "srv-1", Name: "lobby-1", NodeID: "n1", GroupID: &grpID,
				Software: db.ServerSoftwarePAPER, Status: db.ServerStatusRUNNING, Port: 25565,
				Memory: 2048, MaxPlayers: 20, OwnerID: &ownerID, TemplateID: &tplID, TemplateRevision: &oldRev,
			},
		},
		groups: map[string]db.ServerGroup{
			"grp-1": {
				ID: "grp-1", Name: "lobby", Type: db.ServerTypeLOBBY, TemplateID: "tpl-1",
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":1}`),
				Scaling:        []byte(`{"enabled":true,"minInstances":1,"maxInstances":4}`),
				ServerConfig:   []byte(`{"memory":2048}`), Status: db.GroupStatusACTIVE, OwnerID: &ownerID,
			},
			"grp-paused": {
				ID: "grp-paused", Name: "lobby-paused", Type: db.ServerTypeLOBBY, TemplateID: "tpl-1",
				TemplateDeploy: []byte(`{"templateId":"tpl-1","revision":2}`),
				Scaling:        []byte(`{"enabled":false,"minInstances":0,"maxInstances":4}`),
				ServerConfig:   []byte(`{"memory":2048}`), Status: db.GroupStatusPAUSED, OwnerID: &ownerID,
			},
		},
		templates: map[string]db.Template{
			"tpl-1": {
				ID: "tpl-1", Name: "Lobby Tpl", Revision: 2, FileCount: 1, Checksum: &chk,
				Files: []byte(`[{"path":"server.properties","size":11}]`), DefaultConfig: []byte(`{"memory":2048}`),
			},
		},
		auditRows: []db.AuditLog{{ID: "a-1", Action: "login", Resource: "auth", CreatedAt: now}},
	}

	stub := &waveEStubDB{
		mcpStubDB: base,
		channels: []db.NotificationChannel{
			{ID: "ch-1", Name: "Ops Discord", Type: "discord", UrlDisplay: "https://discord.com/...", Events: []string{"server.crashed"}, Enabled: true, MinSeverity: "warning", CooldownSec: 300, CreatedAt: now, UpdatedAt: now},
		},
		deliveries: []db.NotificationDelivery{
			{ID: "del-1", ChannelName: "Ops Discord", EventType: "server.crashed", Severity: "critical", PayloadSummary: "lobby-1 crashed", Status: "sent", Attempts: 1, DeliveredAt: now},
		},
		tasks: []db.ScheduledTask{
			{ID: "st-1", Name: "Daily Restart", CronExpr: "0 4 * * *", Timezone: "UTC", TargetType: "fleet", Action: "graceful_restart", PayloadJson: []byte(`{}`), Enabled: true, CreatedAt: now, UpdatedAt: now},
		},
		srvSamples: []db.ServerMetricsSample{
			{ServerID: "srv-1", SampledAt: now, CpuPercent: 18.5, MemoryBytes: 1024 * 1024 * 512, Players: 3},
		},
		fleetPts: []db.ListFleetMetricsSamplesRow{
			{BucketTs: now, TotalPlayers: 3, RunningServers: 2, TotalCpuPercent: 25.0, AvgCpuPercent: 12.5, TotalMemoryBytes: 1024 * 1024 * 768},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	cfg := &config.Config{JWT: config.JWT{Secret: secret}}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: adminRoleID, Slug: "admin", Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: viewerRoleID, Slug: "viewer", Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	reg := sessionregistry.New()
	var (
		ctlMu   sync.Mutex
		actions []string
	)
	reg.Register("n1", func(ev *services.ControlEvent) error {
		var (
			ok      = true
			payload any
		)
		ctlMu.Lock()
		switch c := ev.Event.(type) {
		case *services.ControlEvent_AeroListPlayers:
			actions = append(actions, "aero_list_players:"+c.AeroListPlayers.GetServerId())
			if c.AeroListPlayers.GetServerId() == "proxy-1" {
				payload = map[string]any{
					"players": []map[string]any{{"uuid": "p-1", "name": "Steve", "pingMs": 30, "protocolVersion": 767}},
				}
			} else {
				payload = map[string]any{
					"players": []map[string]any{{"uuid": "p-1", "name": "Steve", "pingMs": 28}},
				}
			}
		case *services.ControlEvent_AeroTransferPlayer:
			actions = append(actions, "aero_transfer:"+c.AeroTransferPlayer.GetPlayerUuid())
			payload = map[string]any{"ok": true}
		case *services.ControlEvent_StopServer:
			actions = append(actions, "stop:"+c.StopServer.GetServerId())
		case *services.ControlEvent_CreateSnapshot:
			actions = append(actions, "create_snap:"+c.CreateSnapshot.GetServerId())
			payload = map[string]any{"id": "pre-snap"}
		case *services.ControlEvent_RestoreSnapshot:
			actions = append(actions, "restore_snap:"+c.RestoreSnapshot.GetSnapshotId())
		case *services.ControlEvent_StartServer:
			actions = append(actions, "start:"+c.StartServer.GetId())
		}
		ctlMu.Unlock()
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), ok, "", payload)
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})

	nodeMgr := nodes.NewManager(reg, q, events.Nop{}, 2*time.Second)
	nodeMgr.RegisterNode("n1")
	nodeMgr.UpdateHeartbeat("n1", &heartbeats.Snapshot{
		NodeID:         "n1",
		Timestamp:      now,
		RunningServers: []string{"proxy-1", "srv-1"},
		Total:          heartbeats.Resources{Memory: 8192, Cpu: 4, Disk: 50000},
		Allocated:      heartbeats.Resources{Memory: 3072, Cpu: 2, Disk: 10000},
	})
	settingsSvc := settings.NewService(st, cfg)
	nodesSvc := nodes.NewService(st, nodeMgr, settingsSvc, nil, cfg, events.Nop{}, audit.New(st))
	serversSvc := servers.NewService(st, nodeMgr, settingsSvc, nil, nil, events.NopPublisher{})
	serversAccess := servers.NewAccessService(st, rolesSvc)
	lifecycleSvc := servers.NewLifecycleService(q, nodeMgr, nil, events.NopPublisher{})
	tplSvc := templates.NewService(q, nodeMgr, tplRoot)
	require.NoError(t, os.MkdirAll(filepath.Join(templates.StorageDir, "tpl-1"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(templates.StorageDir, "tpl-1", "server.properties"), []byte("motd=Hello\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(templates.StorageDir, "tpl-1", ".aelion-secret"), []byte("top-secret\n"), 0o644))
	topoSvc := topology.NewService(q, nodeMgr, nil)
	aeroSvc := aero.NewService(q, nodeMgr, settingsSvc, nil, servers.NewStatsCache(), nil)
	grpSvc := groups.NewService(q, nodeMgr, serversSvc, serversAccess, settingsSvc, tplSvc, topoSvc, aeroSvc, events.NopPublisher{}, nil)
	metricsSvc := metrics.NewService(q, servers.NewStatsCache(), nodeMgr, nil)
	notifSvc := notifications.NewService(q, notifications.NewCrypto(nil, secret), notifications.Options{})
	schedSvc := schedules.NewService(schedules.Deps{Queries: q})
	updateChecker := updater.NewStatusChecker(updater.StatusCheckerConfig{
		CurrentVersion: "0.8.0-nightly.1",
		HTTPClient: &http.Client{
			Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				body := `[{"tag_name":"v0.8.1","html_url":"https://github.com/Aelion-Solutions/aelion-cloud/releases/tag/v0.8.1","prerelease":false,"draft":false}]`
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			}),
		},
	})

	h := NewHandler(Deps{
		JWTSecret:      secret,
		StrictAuth:     true,
		AllowMutations: allowMutations,
		Queries:        q,
		Roles:          rolesSvc,
		Audit:          audit.New(st),
		Nodes:          nodesSvc,
		Servers:        serversSvc,
		ServersAccess:  serversAccess,
		Lifecycle:      lifecycleSvc,
		Console:        console.New(q),
		Bus:            eventbus.NewBus(),
		Groups:         grpSvc,
		Templates:      tplSvc,
		Files:          files.NewService(nodeMgr, q),
		Plugins:        plugins.NewService(q, nodeMgr, settingsSvc, "", t.TempDir()),
		Logs:           logs.New(q),
		Jobs:           jobs.NewDispatcher(st, nil),
		Aero:           aeroSvc,
		Metrics:        metricsSvc,
		Notifications:  notifSvc,
		Schedules:      schedSvc,
		UpdateChecker:  updateChecker,
	})

	return h, adminKey, roKey, &actions
}

func TestMCPWaveE_ResourcesPromptsAndNewReadTools(t *testing.T) {
	h, adminKey, roKey, _ := newWaveEMCPHandler(t, false)
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}
	roHdr := http.Header{"X-Api-Key": []string{roKey}}

	// All 7 resources listed & aelion://audit/recent readable by admin, denied to roKey.
	recRes := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "resources/list"})
	var resList struct {
		Result struct {
			Resources []resourceDefinition `json:"resources"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recRes.Body.Bytes(), &resList))
	assert.Len(t, resList.Result.Resources, 7)
	assert.Contains(t, recRes.Body.String(), "aelion://audit/recent")

	recAuditRead := postMCP(t, h, admHdr, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "resources/read",
		"params": map[string]any{"uri": "aelion://audit/recent"},
	})
	assert.NotContains(t, recAuditRead.Body.String(), `"error"`)
	assert.Contains(t, recAuditRead.Body.String(), "aelion://audit/recent")

	recAuditDenied := postMCP(t, h, roHdr, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "resources/read",
		"params": map[string]any{"uri": "aelion://audit/recent"},
	})
	assert.Contains(t, recAuditDenied.Body.String(), `"error"`)

	// All 6 canonical prompts listed & retrievable.
	recPrompts := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 4, "method": "prompts/list"})
	var pList struct {
		Result struct {
			Prompts []promptDefinition `json:"prompts"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recPrompts.Body.Bytes(), &pList))
	assert.Len(t, pList.Result.Prompts, 6)

	for _, tc := range []struct {
		name string
		args map[string]string
	}{
		{"triage-fleet", nil},
		{"capacity-review", nil},
		{"capacity-review", map[string]string{"groupId": "grp-1"}},
	} {
		rec := postMCP(t, h, admHdr, map[string]any{
			"jsonrpc": "2.0", "id": 5, "method": "prompts/get",
			"params": map[string]any{"name": tc.name, "arguments": tc.args},
		})
		assert.NotContains(t, rec.Body.String(), `"error"`, tc.name)
	}

	callTool := func(hdr http.Header, name string, args map[string]any) toolCallResult {
		rec := postMCP(t, h, hdr, map[string]any{
			"jsonrpc": "2.0", "id": 10, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Result toolCallResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.Result
	}

	// All 9 new read tools succeed for admin.
	inv := callTool(admHdr, "get_node_inventory", map[string]any{"nodeId": "n1"})
	assert.False(t, inv.IsError, "%+v", inv.Content)
	assert.Contains(t, inv.Content[0].Text, "lobby-1")

	players := callTool(admHdr, "list_aero_players", map[string]any{"search": "steve"})
	assert.False(t, players.IsError, "%+v", players.Content)
	assert.Contains(t, players.Content[0].Text, `"proxyServerId": "proxy-1"`)
	assert.Contains(t, players.Content[0].Text, `"serverId": "srv-1"`)

	tplFiles := callTool(admHdr, "list_template_files", map[string]any{"templateId": "tpl-1"})
	assert.False(t, tplFiles.IsError, "%+v", tplFiles.Content)
	assert.Contains(t, tplFiles.Content[0].Text, "server.properties")

	tplRead := callTool(admHdr, "read_template_file", map[string]any{"templateId": "tpl-1", "path": "server.properties"})
	assert.False(t, tplRead.IsError, "%+v", tplRead.Content)
	assert.Contains(t, tplRead.Content[0].Text, "motd=Hello")

	// Secret .aelion-* files blocked in read_template_file!
	tplBlocked := callTool(admHdr, "read_template_file", map[string]any{"templateId": "tpl-1", "path": ".aelion-secret"})
	assert.True(t, tplBlocked.IsError)

	srvMetrics := callTool(admHdr, "get_server_metrics", map[string]any{"serverId": "srv-1", "range": "1h"})
	assert.False(t, srvMetrics.IsError, "%+v", srvMetrics.Content)
	assert.Contains(t, srvMetrics.Content[0].Text, "18.5")

	fleetMetrics := callTool(admHdr, "get_fleet_metrics", map[string]any{"range": "1h"})
	assert.False(t, fleetMetrics.IsError, "%+v", fleetMetrics.Content)
	assert.Contains(t, fleetMetrics.Content[0].Text, "totalPlayers")

	upd := callTool(admHdr, "get_update_status", map[string]any{"channel": "stable"})
	assert.False(t, upd.IsError, "%+v", upd.Content)
	assert.Contains(t, upd.Content[0].Text, "0.8.1")
	assert.True(t, callTool(admHdr, "get_update_status", map[string]any{"channel": "invalid"}).IsError)

	alerts := callTool(admHdr, "list_alerts", map[string]any{"limit": 10})
	assert.False(t, alerts.IsError, "%+v", alerts.Content)
	assert.Contains(t, alerts.Content[0].Text, "Ops Discord")

	scheds := callTool(admHdr, "list_schedules", map[string]any{"limit": 10, "offset": 0})
	assert.False(t, scheds.IsError, "%+v", scheds.Content)
	assert.Contains(t, scheds.Content[0].Text, "Daily Restart")

	// Read-only key (only servers.read) denied on nodes/templates/settings tools.
	assert.True(t, callTool(roHdr, "get_node_inventory", map[string]any{"nodeId": "n1"}).IsError)
	assert.True(t, callTool(roHdr, "list_template_files", map[string]any{"templateId": "tpl-1"}).IsError)
	assert.True(t, callTool(roHdr, "get_update_status", nil).IsError)
	assert.True(t, callTool(roHdr, "list_alerts", nil).IsError)
	assert.True(t, callTool(roHdr, "list_schedules", nil).IsError)
	assert.False(t, callTool(roHdr, "list_aero_players", nil).IsError)
	assert.False(t, callTool(roHdr, "get_fleet_metrics", nil).IsError)
}

func TestMCPWaveE_NewMutationToolsAndConfirmGuard(t *testing.T) {
	h, adminKey, roKey, actions := newWaveEMCPHandler(t, true)
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}
	roHdr := http.Header{"X-Api-Key": []string{roKey}}

	callTool := func(hdr http.Header, name string, args map[string]any) toolCallResult {
		rec := postMCP(t, h, hdr, map[string]any{
			"jsonrpc": "2.0", "id": 20, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Result toolCallResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.Result
	}

	// Read-only key denied on all 7 new mutation tools.
	assert.True(t, callTool(roHdr, "trigger_template_rollout", map[string]any{"groupId": "grp-1"}).IsError)
	assert.True(t, callTool(roHdr, "drain_node", map[string]any{"nodeId": "n1"}).IsError)
	assert.True(t, callTool(roHdr, "undrain_node", map[string]any{"nodeId": "n1"}).IsError)
	assert.True(t, callTool(roHdr, "drain_group_capacity", map[string]any{"groupId": "grp-1"}).IsError)
	assert.True(t, callTool(roHdr, "transfer_aero_player", map[string]any{"uuid": "p-1", "targetServerId": "srv-1"}).IsError)
	assert.True(t, callTool(roHdr, "prefetch_plugin", map[string]any{"packageId": "aero"}).IsError)
	assert.True(t, callTool(roHdr, "restore_server_backup", map[string]any{"serverId": "srv-1", "snapshotId": "snap-1", "confirm": true}).IsError)

	// restore_server_backup MUST refuse without explicit confirm: true!
	noConfirm := callTool(admHdr, "restore_server_backup", map[string]any{"serverId": "srv-1", "snapshotId": "snap-1"})
	assert.True(t, noConfirm.IsError)
	assert.Contains(t, noConfirm.Content[0].Text, "confirm: true")

	falseConfirm := callTool(admHdr, "restore_server_backup", map[string]any{"serverId": "srv-1", "snapshotId": "snap-1", "confirm": false})
	assert.True(t, falseConfirm.IsError)

	// With confirm: true, restore_server_backup runs stop -> snapshot -> restore -> auto-start!
	okRestore := callTool(admHdr, "restore_server_backup", map[string]any{
		"serverId": "srv-1", "snapshotId": "snap-1", "confirm": true,
	})
	assert.False(t, okRestore.IsError, "%+v", okRestore.Content)
	assert.Contains(t, okRestore.Content[0].Text, `"restored": true`)
	assert.Contains(t, *actions, "restore_snap:snap-1")

	// trigger_template_rollout (gradual) succeeds for stale group.
	rollout := callTool(admHdr, "trigger_template_rollout", map[string]any{"groupId": "grp-1", "mode": "gradual"})
	assert.False(t, rollout.IsError, "%+v", rollout.Content)
	assert.True(t, callTool(admHdr, "trigger_template_rollout", map[string]any{"groupId": "grp-1", "mode": "invalid"}).IsError)

	// drain_node and undrain_node succeed.
	drained := callTool(admHdr, "drain_node", map[string]any{"nodeId": "n1", "reason": "kernel patch"})
	assert.False(t, drained.IsError, "%+v", drained.Content)
	undrained := callTool(admHdr, "undrain_node", map[string]any{"nodeId": "n1"})
	assert.False(t, undrained.IsError, "%+v", undrained.Content)

	// drain_group_capacity succeeds on paused group.
	grpDrain := callTool(admHdr, "drain_group_capacity", map[string]any{"groupId": "grp-paused", "kickMessage": "Draining"})
	assert.False(t, grpDrain.IsError, "%+v", grpDrain.Content)

	// transfer_aero_player auto-locates Steve on proxy-1 and transfers to srv-1.
	xfer := callTool(admHdr, "transfer_aero_player", map[string]any{"uuid": "p-1", "targetServerId": "srv-1"})
	assert.False(t, xfer.IsError, "%+v", xfer.Content)
	assert.Contains(t, xfer.Content[0].Text, `"transferred": true`)
	assert.Contains(t, *actions, "aero_transfer:p-1")

	// prefetch_plugin validation branches.
	assert.True(t, callTool(admHdr, "prefetch_plugin", map[string]any{}).IsError)
	assert.True(t, callTool(admHdr, "prefetch_plugin", map[string]any{"packageId": "unknown-pkg"}).IsError)

	// Missing argument validation & nil-service guards on all new Wave E tools.
	assert.True(t, callTool(admHdr, "get_node_inventory", nil).IsError)
	assert.True(t, callTool(admHdr, "get_node_inventory", map[string]any{"nodeId": "missing"}).IsError)
	assert.True(t, callTool(admHdr, "list_template_files", nil).IsError)
	assert.True(t, callTool(admHdr, "read_template_file", map[string]any{"templateId": "tpl-1"}).IsError)
	assert.True(t, callTool(admHdr, "read_template_file", nil).IsError)
	assert.True(t, callTool(admHdr, "trigger_template_rollout", nil).IsError)
	assert.True(t, callTool(admHdr, "trigger_template_rollout", map[string]any{"groupId": "grp-1", "drainStrategy": "bad"}).IsError)
	assert.True(t, callTool(admHdr, "drain_node", nil).IsError)
	assert.True(t, callTool(admHdr, "undrain_node", nil).IsError)
	assert.True(t, callTool(admHdr, "drain_group_capacity", nil).IsError)
	assert.True(t, callTool(admHdr, "transfer_aero_player", nil).IsError)
	assert.True(t, callTool(admHdr, "transfer_aero_player", map[string]any{"uuid": "p-1"}).IsError)
	assert.True(t, callTool(admHdr, "transfer_aero_player", map[string]any{"uuid": "offline", "targetServerId": "srv-1"}).IsError)
	assert.True(t, callTool(admHdr, "restore_server_backup", map[string]any{"serverId": "srv-1", "confirm": true}).IsError)

	bare := NewHandler(Deps{JWTSecret: "mcp-wave-e-jwt-secret-32-chars!!", AllowMutations: true})
	admPrincipal := &auth.Principal{UserID: "u-admin", Username: "admin", Role: "admin", Permissions: []string{"*"}, Method: auth.MethodAPIKey}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"get_node_inventory", map[string]any{"nodeId": "n1"}},
		{"list_aero_players", nil},
		{"list_template_files", map[string]any{"templateId": "tpl-1"}},
		{"read_template_file", map[string]any{"templateId": "tpl-1", "path": "server.properties"}},
		{"get_fleet_metrics", nil},
		{"list_alerts", nil},
		{"list_schedules", nil},
		{"trigger_template_rollout", map[string]any{"groupId": "grp-1"}},
		{"drain_node", map[string]any{"nodeId": "n1"}},
		{"undrain_node", map[string]any{"nodeId": "n1"}},
		{"drain_group_capacity", map[string]any{"groupId": "grp-1"}},
		{"transfer_aero_player", map[string]any{"uuid": "p-1", "targetServerId": "srv-1"}},
		{"prefetch_plugin", map[string]any{"packageId": "aero"}},
		{"prefetch_plugin", map[string]any{"sourceId": "custom-1"}},
		{"restore_server_backup", map[string]any{"serverId": "srv-1", "snapshotId": "s1", "confirm": true}},
	} {
		assert.True(t, bare.byID[tc.name].run(context.Background(), admPrincipal, tc.args).IsError, "expected unavailable error for %s", tc.name)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
