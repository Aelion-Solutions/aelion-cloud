package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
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
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/sessionregistry"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/settings"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/topology"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type mcpRow struct{ scan func(...any) error }

func (r mcpRow) Scan(dest ...any) error { return r.scan(dest...) }

type mcpRows struct {
	items []any
	idx   int
}

func (r *mcpRows) Close()                                       {}
func (r *mcpRows) Err() error                                   { return nil }
func (r *mcpRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *mcpRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *mcpRows) Next() bool {
	if r.idx < len(r.items) {
		r.idx++
		return true
	}
	return false
}
func (r *mcpRows) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	if len(dest) == 1 {
		reflect.ValueOf(dest[0]).Elem().Set(reflect.ValueOf(item))
		return nil
	}
	rv := reflect.ValueOf(item)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	for i := 0; i < rv.NumField() && i < len(dest); i++ {
		reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
	}
	return nil
}
func (r *mcpRows) Values() ([]any, error) { return nil, nil }
func (r *mcpRows) RawValues() [][]byte    { return nil }
func (r *mcpRows) Conn() *pgx.Conn        { return nil }

func scanStructRow(v any) mcpRow {
	return mcpRow{scan: func(dest ...any) error {
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Ptr {
			rv = rv.Elem()
		}
		for i := 0; i < rv.NumField() && i < len(dest); i++ {
			reflect.ValueOf(dest[i]).Elem().Set(rv.Field(i))
		}
		return nil
	}}
}

type mcpStubDB struct {
	keys      map[string]db.ApiKey
	users     map[string]db.GetUserWithRoleByIDRow
	userPerms map[string]db.GetUserRoleAndPermissionsRow
	nodes     map[string]db.Node
	servers   map[string]db.Server
	groups    map[string]db.ServerGroup
	templates map[string]db.Template
	snapshots []db.ServerSnapshot
	logs      []db.ConsoleLog
	auditRows []db.AuditLog
	jobs      []db.Job
}

func (d *mcpStubDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.NewCommandTag("OK 1"), nil
}

func (d *mcpStubDB) Query(_ context.Context, sql string, _ ...any) (pgx.Rows, error) {
	switch {
	case strings.Contains(sql, "ListNodesBasic"):
		out := make([]any, 0, len(d.nodes))
		for _, n := range d.nodes {
			out = append(out, db.ListNodesBasicRow{ID: n.ID, Name: n.Name, Status: n.Status})
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListNodes"):
		out := make([]any, 0, len(d.nodes))
		for _, n := range d.nodes {
			out = append(out, n)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListServers"):
		out := make([]any, 0, len(d.servers))
		for _, s := range d.servers {
			out = append(out, s)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListServerGroups"):
		out := make([]any, 0, len(d.groups))
		for _, g := range d.groups {
			out = append(out, db.ListServerGroupsRow{
				ID: g.ID, Name: g.Name, Description: g.Description, Type: g.Type,
				TemplateID: g.TemplateID, TemplateDeploy: g.TemplateDeploy, Scaling: g.Scaling,
				ServerConfig: g.ServerConfig, NodeSelector: g.NodeSelector,
				PlayerDistribution: g.PlayerDistribution, StaticTemplatePolicy: g.StaticTemplatePolicy,
				Status: g.Status, OwnerID: g.OwnerID, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
			})
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListTemplates"):
		out := make([]any, 0, len(d.templates))
		for _, tpl := range d.templates {
			out = append(out, tpl)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListLatestConsoleMessages"):
		out := make([]any, 0, len(d.logs))
		for _, l := range d.logs {
			out = append(out, l)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListServerSnapshots"):
		out := make([]any, 0, len(d.snapshots))
		for _, sn := range d.snapshots {
			out = append(out, sn)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListAuditLogs"):
		out := make([]any, 0, len(d.auditRows))
		for _, a := range d.auditRows {
			out = append(out, a)
		}
		return &mcpRows{items: out}, nil
	case strings.Contains(sql, "ListJobs"):
		out := make([]any, 0, len(d.jobs))
		for _, j := range d.jobs {
			out = append(out, j)
		}
		return &mcpRows{items: out}, nil
	default:
		return &mcpRows{}, nil
	}
}

func (d *mcpStubDB) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	arg0 := ""
	if len(args) > 0 {
		arg0, _ = args[0].(string)
	}
	switch {
	case strings.Contains(sql, "GetActiveAPIKeyByHash"):
		if k, ok := d.keys[arg0]; ok {
			return scanStructRow(k)
		}
	case strings.Contains(sql, "GetUserWithRoleByID"):
		if u, ok := d.users[arg0]; ok {
			return scanStructRow(u)
		}
	case strings.Contains(sql, "GetUserRoleAndPermissions"):
		if r, ok := d.userPerms[arg0]; ok {
			return scanStructRow(r)
		}
	case strings.Contains(sql, "GetUserAuthStatus"):
		if u, ok := d.users[arg0]; ok {
			return mcpRow{scan: func(dest ...any) error { *dest[0].(*bool) = u.IsActive; return nil }}
		}
	case strings.Contains(sql, "GetNodeByID"):
		if n, ok := d.nodes[arg0]; ok {
			return scanStructRow(n)
		}
	case strings.Contains(sql, "GetServerByID"):
		if s, ok := d.servers[arg0]; ok {
			return scanStructRow(s)
		}
	case strings.Contains(sql, "GetServerGroupByID"):
		if g, ok := d.groups[arg0]; ok {
			return scanStructRow(db.GetServerGroupByIDRow{
				ID: g.ID, Name: g.Name, Description: g.Description, Type: g.Type,
				TemplateID: g.TemplateID, TemplateDeploy: g.TemplateDeploy, Scaling: g.Scaling,
				ServerConfig: g.ServerConfig, NodeSelector: g.NodeSelector,
				PlayerDistribution: g.PlayerDistribution, StaticTemplatePolicy: g.StaticTemplatePolicy,
				Status: g.Status, OwnerID: g.OwnerID, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
			})
		}
	case strings.Contains(sql, "UpdateServerGroupFields"):
		idArg, _ := args[len(args)-1].(string)
		if g, ok := d.groups[idArg]; ok {
			return scanStructRow(g)
		}
	case strings.Contains(sql, "GetTemplateByID"):
		if tpl, ok := d.templates[arg0]; ok {
			return scanStructRow(tpl)
		}
	case strings.Contains(sql, "CountServersUsingTemplate"), strings.Contains(sql, "CountGroupsUsingTemplate"):
		return scanIntRow(0)
	case strings.Contains(sql, "CountAuditLogs"):
		return scanIntRow(int64(len(d.auditRows)))
	case strings.Contains(sql, "GetMaxConsoleLogID"):
		return scanIntRow(1)
	case strings.Contains(sql, "CountStaticGroupMembers"):
		return scanIntRow(0)
	}
	return mcpRow{scan: func(...any) error { return pgx.ErrNoRows }}
}

func scanIntRow(v int64) mcpRow {
	return mcpRow{scan: func(dest ...any) error {
		switch p := dest[0].(type) {
		case *int32:
			*p = int32(v)
		case *int64:
			*p = v
		}
		return nil
	}}
}

func newTestMCPHandler(t *testing.T, allowMutations bool) (*Handler, string, string, string, string) {
	t.Helper()
	applog.InitTest()
	const secret = "mcp-test-jwt-secret-32-chars-min!"
	now := time.Now().UTC()
	adminSlug := "admin"
	adminRoleID := "r-admin"
	viewerSlug := "viewer"
	viewerRoleID := "r-viewer"

	adminKey := "aelion_adminkey1234567890abcdef"
	readOnlyKey := "aelion_readkey1234567890abcdefg"
	inactiveKey := "aelion_deadkey1234567890abcdefg"

	stub := &mcpStubDB{
		keys: map[string]db.ApiKey{
			auth.HashAPIKey(auth.StripAPIKeyPrefix(adminKey)):    {ID: "k-adm", UserID: "u-admin", Permissions: []byte(`["*"]`), IsActive: true},
			auth.HashAPIKey(auth.StripAPIKeyPrefix(readOnlyKey)): {ID: "k-ro", UserID: "u-admin", Permissions: []byte(`["servers.read","nodes.read"]`), IsActive: true},
			auth.HashAPIKey(auth.StripAPIKeyPrefix(inactiveKey)): {ID: "k-dead", UserID: "u-dead", Permissions: []byte(`["*"]`), IsActive: true},
		},
		users: map[string]db.GetUserWithRoleByIDRow{
			"u-admin":  {ID: "u-admin", Username: "admin", IsActive: true, RoleID: &adminRoleID, RoleSlug: &adminSlug},
			"u-viewer": {ID: "u-viewer", Username: "viewer", IsActive: true, RoleID: &viewerRoleID, RoleSlug: &viewerSlug},
			"u-dead":   {ID: "u-dead", Username: "dead", IsActive: false, RoleID: &adminRoleID, RoleSlug: &adminSlug},
		},
		userPerms: map[string]db.GetUserRoleAndPermissionsRow{
			"u-admin":  {RoleSlug: &adminSlug, Permissions: []byte(`["*"]`)},
			"u-viewer": {RoleSlug: &viewerSlug, Permissions: []byte(`["servers.read"]`)},
		},
		nodes: map[string]db.Node{
			"n1": {ID: "n1", Name: "Node-1", Hostname: "node1.local", Tags: []byte(`[]`), CreatedAt: now, UpdatedAt: now},
		},
		servers: map[string]db.Server{
			"srv-1": {ID: "srv-1", Name: "Lobby", NodeID: "n1", Software: db.ServerSoftwarePAPER, Version: "1.21.4", Status: db.ServerStatusSTOPPED, JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
			"prx-1": {ID: "prx-1", Name: "Proxy", NodeID: "n1", Software: db.ServerSoftwareVELOCITY, Version: "3.4.0", Status: db.ServerStatusRUNNING, AeroEnabled: true, JvmArgs: []byte(`[]`), ServerArgs: []byte(`[]`), Environment: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
		},
		groups: map[string]db.ServerGroup{
			"grp-1": {
				ID: "grp-1", Name: "Lobbies", Type: db.ServerTypeLOBBY, TemplateID: "tpl-1",
				Scaling:      []byte(`{"enabled":false,"minInstances":1,"maxInstances":4,"targetPlayersPerServer":20,"scalingMetric":"players","scaleUpThreshold":80,"scaleDownThreshold":20,"evaluationPeriod":60,"cooldownPeriod":300,"scaleUpIncrement":1,"scaleDownIncrement":1}`),
				ServerConfig: []byte(`{}`), Status: db.GroupStatusACTIVE, CreatedAt: now, UpdatedAt: now,
			},
		},
		templates: map[string]db.Template{
			"tpl-1": {ID: "tpl-1", Name: "PaperBase", ServerSoftware: db.ServerSoftwarePAPER, MinecraftVersion: "1.21.4", Files: []byte(`[]`), DefaultConfig: []byte(`{}`), CreatedAt: now, UpdatedAt: now},
		},
		snapshots: []db.ServerSnapshot{
			{ID: "snap-1", ServerID: "srv-1", NodeID: "n1", SnapshotID: "s-001", BackupCreatedAt: &now, CreatedAt: now, UpdatedAt: now},
		},
		logs: []db.ConsoleLog{
			{ID: 1, ServerID: "srv-1", Type: "STDOUT", Content: "Done (1.2s)!", Timestamp: now},
		},
		auditRows: []db.AuditLog{
			{ID: "a-1", Action: "login", Resource: "auth", Timestamp: now},
		},
		jobs: []db.Job{
			{ID: "j-1", Type: db.JobTypeSERVERSTART, Status: db.JobStatusCOMPLETED, Payload: []byte(`{}`), CreatedAt: now},
		},
	}

	q := db.New(stub)
	st := &store.Store{Queries: q}
	cfg := &config.Config{JWT: config.JWT{Secret: secret}}
	rolesSvc := roles.NewStaticService(
		roles.Role{ID: adminRoleID, Slug: adminSlug, Permissions: []string{"*"}, Hierarchy: 1000},
		roles.Role{ID: viewerRoleID, Slug: viewerSlug, Permissions: []string{"servers.read"}, Hierarchy: 100},
	)
	settingsSvc := settings.NewService(st, cfg)
	reg := sessionregistry.New()
	reg.Register("n1", func(ev *services.ControlEvent) error {
		var data any
		switch ev.GetEvent().(type) {
		case *services.ControlEvent_ListFiles:
			data = []map[string]any{{"name": "server.properties", "type": "file"}}
		case *services.ControlEvent_ReadFile:
			data = map[string]any{"content": "motd=Hello"}
		case *services.ControlEvent_CreateSnapshot:
			data = map[string]any{"id": "snap-new"}
		default:
			data = map[string]any{"ok": true}
		}
		resp := sessionregistry.NewControlResponse(ev.GetCorrelationId(), true, "", data)
		go reg.HandleDaemonEvent("n1", &services.DaemonEvent{
			Event: &services.DaemonEvent_ControlResponse{ControlResponse: resp},
		})
		return nil
	}, func() {})
	nodeMgr := nodes.NewManager(reg, q, events.Nop{}, 2*time.Second)
	nodeMgr.RegisterNode("n1")
	nodesSvc := nodes.NewService(st, nodeMgr, settingsSvc, nil, cfg, events.Nop{}, nil)
	serversAccess := servers.NewAccessService(st, rolesSvc)
	serversSvc := servers.NewService(st, nodeMgr, settingsSvc, nil, nil, events.NopPublisher{})
	lifecycleSvc := servers.NewLifecycleService(q, nodeMgr, nil, events.NopPublisher{})
	proxyMode := servers.NewProxyModeService(q, nodeMgr, events.NopPublisher{})
	topoSvc := topology.NewService(q, nodeMgr, proxyMode)
	tplSvc := templates.NewService(q, nodeMgr, t.TempDir())
	grpSvc := groups.NewService(q, nodeMgr, serversSvc, serversAccess, settingsSvc, tplSvc, topoSvc, nil, events.NopPublisher{}, nil)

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
	})

	jwtTok, err := auth.SignAccessToken(secret, auth.Claims{
		UserID: "u-admin", Username: "admin", Role: "admin", RoleID: adminRoleID,
	}, time.Hour)
	require.NoError(t, err)

	return h, adminKey, readOnlyKey, inactiveKey, jwtTok
}

func postMCP(t *testing.T, h http.Handler, hdr http.Header, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	switch v := body.(type) {
	case string:
		buf.WriteString(v)
	default:
		require.NoError(t, json.NewEncoder(&buf).Encode(v))
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", &buf)
	req.Header.Set("Content-Type", "application/json")
	for k, vals := range hdr {
		for _, val := range vals {
			req.Header.Add(k, val)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMCPHTTPValidationAuthAndCookieRejection(t *testing.T) {
	h, adminKey, _, inactiveKey, jwtTok := newTestMCPHandler(t, false)

	// GET returns 405 Method Not Allowed.
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, recGet.Code)
	assert.Equal(t, http.MethodPost, recGet.Header().Get("Allow"))

	// Cookie-only request MUST be rejected with 401 (CSRF protection!).
	cookieHdr := http.Header{"Cookie": []string{"aelion_access_token=" + jwtTok}}
	recCookie := postMCP(t, h, cookieHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	assert.Equal(t, http.StatusUnauthorized, recCookie.Code)

	// Invalid API key & inactive user rejected with 401.
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, http.Header{"X-Api-Key": []string{"aelion_wrong"}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, http.Header{"X-Api-Key": []string{inactiveKey}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, http.Header{"Authorization": []string{"Bearer invalid"}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)

	// Unsupported Content-Type -> 415.
	reqBadCT := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{}`))
	reqBadCT.Header.Set("Content-Type", "text/plain")
	reqBadCT.Header.Set("X-API-Key", adminKey)
	recBadCT := httptest.NewRecorder()
	h.ServeHTTP(recBadCT, reqBadCT)
	assert.Equal(t, http.StatusUnsupportedMediaType, recBadCT.Code)

	// Oversized (>2 MiB) body -> 413.
	huge := strings.Repeat("a", int(MaxRequestBodyBytes)+16)
	recHuge := postMCP(t, h, http.Header{"X-Api-Key": []string{adminKey}}, huge)
	assert.Equal(t, http.StatusRequestEntityTooLarge, recHuge.Code)

	// Invalid JSON -> -32700, invalid jsonrpc -> -32600, unknown method -> -32601.
	recParse := postMCP(t, h, http.Header{"X-Api-Key": []string{adminKey}}, "{not-json")
	assert.Contains(t, recParse.Body.String(), "-32700")
	recInv := postMCP(t, h, http.Header{"X-Api-Key": []string{adminKey}}, map[string]any{"jsonrpc": "1.0", "id": 1, "method": "ping"})
	assert.Contains(t, recInv.Body.String(), "-32600")
	recUnk := postMCP(t, h, http.Header{"Authorization": []string{"Bearer " + jwtTok}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "nope"})
	assert.Contains(t, recUnk.Body.String(), "-32601")

	// notifications/initialized -> 202 Accepted.
	recNotif := postMCP(t, h, http.Header{"X-Api-Key": []string{adminKey}}, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	assert.Equal(t, http.StatusAccepted, recNotif.Code)
}

func TestMCPProtocolReadOnlyToolsResourcesPromptsAndSecurity(t *testing.T) {
	h, adminKey, readOnlyKey, _, _ := newTestMCPHandler(t, false)
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}
	roHdr := http.Header{"X-Api-Key": []string{readOnlyKey}}

	// initialize supports 2025-03-26 and 2024-11-05.
	for _, ver := range []string{ProtocolVersionLatest, ProtocolVersionCompat} {
		rec := postMCP(t, h, admHdr, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "initialize",
			"params": map[string]any{"protocolVersion": ver},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), ver)
	}

	// ping.
	recPing := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "ping"})
	assert.Equal(t, http.StatusOK, recPing.Code)

	// tools/list returns exactly 26 read-only tools and ZERO mutating/delete tools when AllowMutations=false.
	recTools := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/list"})
	var toolsResp struct {
		Result struct {
			Tools []toolDefinition `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recTools.Body.Bytes(), &toolsResp))
	assert.Len(t, toolsResp.Result.Tools, 26)
	for _, td := range toolsResp.Result.Tools {
		assert.NotContains(t, td.Name, "delete")
		assert.NotContains(t, td.Name, "wipe")
		assert.NotContains(t, td.Name, "revoke")
		assert.NotEqual(t, "server_power", td.Name)
	}

	// Calling a mutating tool when AllowMutations=false returns -32601 Method Not Found.
	recMut := postMCP(t, h, admHdr, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{"name": "server_power", "arguments": map[string]any{"serverId": "srv-1", "action": "start"}},
	})
	assert.Contains(t, recMut.Body.String(), "-32601")

	// Exercise all read-only tools.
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

	assert.False(t, callTool(admHdr, "list_nodes", map[string]any{"limit": 10, "offset": 0}).IsError)
	assert.False(t, callTool(admHdr, "get_node", map[string]any{"nodeId": "n1"}).IsError)
	assert.False(t, callTool(admHdr, "list_servers", map[string]any{"nodeId": "n1"}).IsError)
	assert.False(t, callTool(admHdr, "get_server", map[string]any{"serverId": "srv-1"}).IsError)
	assert.False(t, callTool(admHdr, "get_server_logs", map[string]any{"serverId": "srv-1", "limit": 50}).IsError)
	assert.False(t, callTool(admHdr, "list_groups", nil).IsError)
	assert.False(t, callTool(admHdr, "get_group", map[string]any{"groupId": "grp-1"}).IsError)
	assert.False(t, callTool(admHdr, "list_templates", nil).IsError)
	assert.False(t, callTool(admHdr, "get_template", map[string]any{"templateId": "tpl-1"}).IsError)
	assert.False(t, callTool(admHdr, "list_server_files", map[string]any{"serverId": "srv-1", "path": ""}).IsError)
	assert.False(t, callTool(admHdr, "read_server_file", map[string]any{"serverId": "srv-1", "path": "server.properties"}).IsError)
	assert.False(t, callTool(admHdr, "list_plugins", nil).IsError)
	assert.False(t, callTool(admHdr, "list_aero_proxies", nil).IsError)
	assert.False(t, callTool(admHdr, "list_server_backups", map[string]any{"serverId": "srv-1"}).IsError)
	assert.False(t, callTool(admHdr, "list_audit_logs", map[string]any{"limit": 10}).IsError)
	assert.False(t, callTool(admHdr, "list_jobs", map[string]any{"limit": 10}).IsError)
	// health_check without Health wired returns clean error (never panics).
	assert.True(t, callTool(admHdr, "health_check", nil).IsError)

	// .aelion-* file block in read_server_file!
	for _, blocked := range []string{".aelion-token", "plugins/.aelion-aero.json", ".AELION-secret", "../etc/passwd"} {
		res := callTool(admHdr, "read_server_file", map[string]any{"serverId": "srv-1", "path": blocked})
		assert.True(t, res.IsError, "expected blocked path %q", blocked)
	}

	// Scoped read-only key CANNOT read audit logs or templates!
	assert.True(t, callTool(roHdr, "list_audit_logs", nil).IsError)
	assert.True(t, callTool(roHdr, "list_templates", nil).IsError)
	assert.False(t, callTool(roHdr, "list_servers", nil).IsError)

	// resources/list returns 6 aelion://* resources & resources/read works.
	recResList := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 20, "method": "resources/list"})
	assert.Contains(t, recResList.Body.String(), "aelion://servers")
	assert.Contains(t, recResList.Body.String(), "aelion://plugins")

	for _, uri := range []string{"aelion://nodes", "aelion://servers", "aelion://groups", "aelion://templates", "aelion://plugins"} {
		rec := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 21, "method": "resources/read", "params": map[string]any{"uri": uri}})
		assert.Contains(t, rec.Body.String(), uri)
		assert.NotContains(t, rec.Body.String(), `"error"`)
	}
	recBadURI := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 22, "method": "resources/read", "params": map[string]any{"uri": "aelion://unknown"}})
	assert.Contains(t, recBadURI.Body.String(), "-32602")

	// prompts/list returns 4 prompts & prompts/get works.
	recPList := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 30, "method": "prompts/list"})
	assert.Contains(t, recPList.Body.String(), "diagnose-server")
	assert.Contains(t, recPList.Body.String(), "backup-readiness")

	for _, tc := range []struct {
		name string
		args map[string]string
	}{
		{"diagnose-server", map[string]string{"serverId": "srv-1"}},
		{"fleet-overview", nil},
		{"audit-review", map[string]string{"action": "command"}},
		{"backup-readiness", map[string]string{"serverId": "srv-1"}},
	} {
		rec := postMCP(t, h, admHdr, map[string]any{
			"jsonrpc": "2.0", "id": 31, "method": "prompts/get",
			"params": map[string]any{"name": tc.name, "arguments": tc.args},
		})
		assert.NotContains(t, rec.Body.String(), `"error"`, tc.name)
	}
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{
		"jsonrpc": "2.0", "id": 32, "method": "prompts/get",
		"params": map[string]any{"name": "diagnose-server"},
	}).Body.String(), "-32602")
}

func TestMCPMutatingToolsAndSecretRedaction(t *testing.T) {
	h, adminKey, readOnlyKey, _, _ := newTestMCPHandler(t, true)
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}
	roHdr := http.Header{"X-Api-Key": []string{readOnlyKey}}

	// tools/list now exposes 37 tools (26 read-only + 11 opt-in mutating).
	recTools := postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"})
	var toolsResp struct {
		Result struct {
			Tools []toolDefinition `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(recTools.Body.Bytes(), &toolsResp))
	assert.Len(t, toolsResp.Result.Tools, 37)

	callTool := func(hdr http.Header, name string, args map[string]any) toolCallResult {
		rec := postMCP(t, h, hdr, map[string]any{
			"jsonrpc": "2.0", "id": 2, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Result toolCallResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.Result
	}

	// Read-only key DENIED on all 4 mutating tools!
	assert.True(t, callTool(roHdr, "server_power", map[string]any{"serverId": "srv-1", "action": "start"}).IsError)
	assert.True(t, callTool(roHdr, "server_command", map[string]any{"serverId": "srv-1", "command": "list"}).IsError)
	assert.True(t, callTool(roHdr, "group_scale", map[string]any{"groupId": "grp-1", "minServers": 2}).IsError)
	assert.True(t, callTool(roHdr, "create_server_backup", map[string]any{"serverId": "srv-1"}).IsError)

	// Admin key succeeds on server_command, group_scale, create_server_backup, and validates server_power.
	assert.False(t, callTool(admHdr, "server_command", map[string]any{"serverId": "srv-1", "command": "list"}).IsError)
	assert.False(t, callTool(admHdr, "group_scale", map[string]any{"groupId": "grp-1", "minServers": 1, "maxServers": 5}).IsError)
	assert.False(t, callTool(admHdr, "create_server_backup", map[string]any{"serverId": "srv-1", "compress": true}).IsError)
	assert.True(t, callTool(admHdr, "server_power", map[string]any{"serverId": "srv-1", "action": "explode"}).IsError)
	resPower := callTool(admHdr, "server_power", map[string]any{"serverId": "srv-1", "action": "start"})
	assert.False(t, resPower.IsError, "%+v", resPower.Content)

	// Secret redaction & log-injection sanitization.
	redacted := redactSecrets("failed with Bearer abcdefgh12345678 and aelion_secret999999 and https://user:pass@host/db")
	assert.NotContains(t, redacted, "abcdefgh12345678")
	assert.NotContains(t, redacted, "secret999999")
	assert.NotContains(t, redacted, "user:pass")
	assert.Equal(t, "cleanline", sanitizeLogValue("clean\r\nline"))
}

func TestMCPEdgeCasesJWTRolesAndValidationBranches(t *testing.T) {
	h, adminKey, _, _, _ := newTestMCPHandler(t, true)
	const secret = "mcp-test-jwt-secret-32-chars-min!"
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}

	// Viewer JWT (non-admin): allowed servers.read, denied nodes.read, scoped jobs.
	viewerTok, err := auth.SignAccessToken(secret, auth.Claims{
		UserID: "u-viewer", Username: "viewer", Role: "viewer", RoleID: "r-viewer",
	}, time.Hour)
	require.NoError(t, err)
	viewerHdr := http.Header{"Authorization": []string{"Bearer " + viewerTok}}

	callTool := func(hdr http.Header, name string, args map[string]any) toolCallResult {
		rec := postMCP(t, h, hdr, map[string]any{
			"jsonrpc": "2.0", "id": 99, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Result toolCallResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.Result
	}

	assert.False(t, callTool(viewerHdr, "list_servers", map[string]any{"groupId": "grp-1", "status": "STOPPED", "limit": 1, "offset": 0}).IsError)
	assert.True(t, callTool(viewerHdr, "list_nodes", nil).IsError)
	assert.True(t, callTool(viewerHdr, "list_jobs", map[string]any{"status": "completed", "type": "server.start"}).IsError)

	// Expired JWT, blank bearer, and revoked JWT rejected with 401.
	expiredTok, err := auth.SignAccessToken(secret, auth.Claims{
		UserID: "u-viewer", Username: "viewer", Role: "viewer",
	}, -time.Minute)
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, http.Header{"Authorization": []string{"Bearer " + expiredTok}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, http.Header{"Authorization": []string{"Bearer   "}}, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)

	auth.RevokeUserAuth(context.Background(), nil, "u-viewer")
	t.Cleanup(func() { auth.ResetUserAuthVersionForTest("u-viewer") })
	assert.Equal(t, http.StatusUnauthorized, postMCP(t, h, viewerHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).Code)

	// Missing required arguments and invalid inputs return clean tool errors.
	assert.True(t, callTool(admHdr, "get_node", nil).IsError)
	assert.True(t, callTool(admHdr, "get_server", nil).IsError)
	assert.True(t, callTool(admHdr, "get_group", nil).IsError)
	assert.True(t, callTool(admHdr, "get_template", nil).IsError)
	assert.True(t, callTool(admHdr, "read_server_file", map[string]any{"serverId": "srv-1"}).IsError)
	assert.True(t, callTool(admHdr, "server_command", map[string]any{"serverId": "srv-1", "command": "   "}).IsError)
	assert.True(t, callTool(admHdr, "group_scale", nil).IsError)
	assert.True(t, callTool(admHdr, "group_scale", map[string]any{"groupId": "grp-1"}).IsError)
	resScale := callTool(admHdr, "group_scale", map[string]any{"groupId": "grp-1", "minInstances": 1, "maxInstances": 3, "enabled": true})
	assert.False(t, resScale.IsError, "%+v", resScale.Content)
	assert.False(t, callTool(admHdr, "list_audit_logs", map[string]any{"action": "login"}).IsError)
	assert.False(t, callTool(admHdr, "list_jobs", map[string]any{"status": "completed", "type": "server.start"}).IsError)

	// Protocol error branches for tools/call, resources/read, prompts/get.
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{}}).Body.String(), "-32602")
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": map[string]any{}}).Body.String(), "-32602")
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "resources/read", "params": map[string]any{"uri": "aelion://health"}}).Body.String(), "-32603")
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": map[string]any{}}).Body.String(), "-32602")
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": map[string]any{"name": "unknown"}}).Body.String(), "-32602")
	assert.Contains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": map[string]any{"name": "backup-readiness"}}).Body.String(), "-32602")
	assert.NotContains(t, postMCP(t, h, admHdr, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "prompts/get", "params": map[string]any{"name": "audit-review"}}).Body.String(), `"error"`)

	// Helper clamping & edge cases.
	assert.Equal(t, 1, argInt(map[string]any{"x": -5}, "x", 10, 1, 50))
	assert.Equal(t, 50, argInt(map[string]any{"x": 999}, "x", 10, 1, 50))
	assert.Equal(t, 10, argInt(map[string]any{"x": "bad"}, "x", 10, 1, 50))
	assert.Equal(t, ProtocolVersionLatest, negotiateProtocolVersion("2099-01-01"))
	emptySlice, meta := sliceRange([]string{"a"}, map[string]any{"offset": 99, "limit": 5})
	assert.Empty(t, emptySlice)
	assert.Equal(t, false, meta["hasMore"])

	// hasPermission edge cases: nil principal, empty required, JWT admin, JWT wildcard role, JWT by slug.
	ok, err := h.hasPermission(context.Background(), nil, "servers.read")
	assert.NoError(t, err)
	assert.False(t, ok)
	ok, err = h.hasPermission(context.Background(), &auth.Principal{UserID: "u-admin", Role: "admin", Method: auth.MethodJWT})
	assert.NoError(t, err)
	assert.True(t, ok)
	ok, err = h.hasPermission(context.Background(), &auth.Principal{UserID: "u-admin", Role: "admin", Method: auth.MethodJWT}, "nodes.read")
	assert.NoError(t, err)
	assert.True(t, ok)
	ok, err = h.hasPermission(context.Background(), &auth.Principal{UserID: "u-viewer", Role: "viewer", Method: auth.MethodJWT}, "servers.read")
	assert.NoError(t, err)
	assert.True(t, ok)

	// Nil-service guards never panic and return clean error tool results.
	bare := NewHandler(Deps{JWTSecret: secret, AllowMutations: true})
	admPrincipal := &auth.Principal{UserID: "u-admin", Username: "admin", Role: "admin", Permissions: []string{"*"}, Method: auth.MethodAPIKey}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"list_nodes", nil},
		{"get_node", map[string]any{"nodeId": "n1"}},
		{"list_servers", nil},
		{"get_server", map[string]any{"serverId": "s1"}},
		{"list_groups", nil},
		{"get_group", map[string]any{"groupId": "g1"}},
		{"list_templates", nil},
		{"get_template", map[string]any{"templateId": "t1"}},
		{"list_audit_logs", nil},
		{"list_jobs", nil},
		{"group_scale", map[string]any{"groupId": "g1", "minInstances": 1}},
	} {
		entry := bare.byID[tc.name]
		res := entry.run(context.Background(), admPrincipal, tc.args)
		assert.True(t, res.IsError, "expected unavailable error for %s", tc.name)
	}
	assert.False(t, bare.byID["list_plugins"].run(context.Background(), admPrincipal, nil).IsError)
	assert.True(t, jsonTextResult(make(chan int)).IsError)

	// Server-ACL tools with nil downstream services return clean unavailable errors.
	srvOnly := NewHandler(Deps{
		JWTSecret:      secret,
		AllowMutations: true,
		Queries:        h.deps.Queries,
		ServersAccess:  h.deps.ServersAccess,
	})
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"get_server_logs", map[string]any{"serverId": "srv-1"}},
		{"list_server_files", map[string]any{"serverId": "srv-1"}},
		{"read_server_file", map[string]any{"serverId": "srv-1", "path": "server.properties"}},
		{"server_power", map[string]any{"serverId": "srv-1", "action": "start"}},
		{"server_command", map[string]any{"serverId": "srv-1", "command": "list"}},
		{"create_server_backup", map[string]any{"serverId": "srv-1"}},
		{"get_server", map[string]any{"serverId": "missing-srv"}},
	} {
		res := srvOnly.byID[tc.name].run(context.Background(), admPrincipal, tc.args)
		assert.True(t, res.IsError, "expected error for %s", tc.name)
	}
}
