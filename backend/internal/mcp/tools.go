package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

func (h *Handler) addTool(def toolDefinition, mutating bool, run func(context.Context, *auth.Principal, map[string]any) toolCallResult) {
	entry := toolEntry{def: def, mutating: mutating, run: run}
	h.tools = append(h.tools, entry)
	h.byID[def.Name] = entry
}

func schemaObj(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	out := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

func (h *Handler) registerTools() {
	h.registerReadOnlyTools()
	if h.deps.AllowMutations {
		h.registerMutatingTools()
	}
}

func (h *Handler) registerReadOnlyTools() {
	h.addTool(toolDefinition{
		Name:        "health_check",
		Description: "Return panel health summary, connected nodes, and database/Redis status",
		InputSchema: schemaObj(nil),
	}, false, h.toolHealthCheck)

	h.addTool(toolDefinition{
		Name:        "list_nodes",
		Description: "List registered daemon nodes with optional pagination",
		InputSchema: schemaObj(map[string]any{
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset": map[string]any{"type": "integer", "minimum": 0},
		}),
	}, false, h.toolListNodes)

	h.addTool(toolDefinition{
		Name:        "get_node",
		Description: "Get details for a single daemon node by ID",
		InputSchema: schemaObj(map[string]any{"nodeId": map[string]any{"type": "string"}}, "nodeId"),
	}, false, h.toolGetNode)

	h.addTool(toolDefinition{
		Name:        "list_servers",
		Description: "List Minecraft/proxy servers accessible to the caller",
		InputSchema: schemaObj(map[string]any{
			"groupId": map[string]any{"type": "string"},
			"nodeId":  map[string]any{"type": "string"},
			"status":  map[string]any{"type": "string"},
			"limit":   map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset":  map[string]any{"type": "integer", "minimum": 0},
		}),
	}, false, h.toolListServers)

	h.addTool(toolDefinition{
		Name:        "get_server",
		Description: "Get details for a single server by ID",
		InputSchema: schemaObj(map[string]any{"serverId": map[string]any{"type": "string"}}, "serverId"),
	}, false, h.toolGetServer)

	h.addTool(toolDefinition{
		Name:        "get_server_logs",
		Description: "Read recent persisted console output lines for a server",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
		}, "serverId"),
	}, false, h.toolGetServerLogs)

	h.addTool(toolDefinition{
		Name:        "list_groups",
		Description: "List server groups accessible to the caller",
		InputSchema: schemaObj(map[string]any{
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset": map[string]any{"type": "integer", "minimum": 0},
		}),
	}, false, h.toolListGroups)

	h.addTool(toolDefinition{
		Name:        "get_group",
		Description: "Get details for a single server group by ID",
		InputSchema: schemaObj(map[string]any{"groupId": map[string]any{"type": "string"}}, "groupId"),
	}, false, h.toolGetGroup)

	h.addTool(toolDefinition{
		Name:        "list_templates",
		Description: "List server templates",
		InputSchema: schemaObj(map[string]any{
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset": map[string]any{"type": "integer", "minimum": 0},
		}),
	}, false, h.toolListTemplates)

	h.addTool(toolDefinition{
		Name:        "get_template",
		Description: "Get details for a single template by ID",
		InputSchema: schemaObj(map[string]any{"templateId": map[string]any{"type": "string"}}, "templateId"),
	}, false, h.toolGetTemplate)

	h.addTool(toolDefinition{
		Name:        "list_server_files",
		Description: "List files and directories inside a server directory",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"path":     map[string]any{"type": "string"},
		}, "serverId"),
	}, false, h.toolListServerFiles)

	h.addTool(toolDefinition{
		Name:        "read_server_file",
		Description: "Read text content of a server file (blocks .aelion-* secret files)",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"path":     map[string]any{"type": "string"},
		}, "serverId", "path"),
	}, false, h.toolReadServerFile)

	h.addTool(toolDefinition{
		Name:        "list_plugins",
		Description: "List built-in plugin packages and redacted custom plugin sources",
		InputSchema: schemaObj(nil),
	}, false, h.toolListPlugins)

	h.addTool(toolDefinition{
		Name:        "list_aero_proxies",
		Description: "List Aero-enabled proxy servers accessible to the caller",
		InputSchema: schemaObj(nil),
	}, false, h.toolListAeroProxies)

	h.addTool(toolDefinition{
		Name:        "list_server_backups",
		Description: "List recorded backups/snapshots for a server",
		InputSchema: schemaObj(map[string]any{"serverId": map[string]any{"type": "string"}}, "serverId"),
	}, false, h.toolListServerBackups)

	h.addTool(toolDefinition{
		Name:        "list_audit_logs",
		Description: "Query panel audit logs",
		InputSchema: schemaObj(map[string]any{
			"limit":    map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset":   map[string]any{"type": "integer", "minimum": 0},
			"action":   map[string]any{"type": "string"},
			"resource": map[string]any{"type": "string"},
			"userId":   map[string]any{"type": "string"},
		}),
	}, false, h.toolListAuditLogs)

	h.addTool(toolDefinition{
		Name:        "list_jobs",
		Description: "List panel background jobs",
		InputSchema: schemaObj(map[string]any{
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset": map[string]any{"type": "integer", "minimum": 0},
			"status": map[string]any{"type": "string"},
			"type":   map[string]any{"type": "string"},
		}),
	}, false, h.toolListJobs)

	h.addTool(toolDefinition{
		Name:        "get_node_inventory",
		Description: "Get heartbeat-backed running server inventory and allocated resources for a node",
		InputSchema: schemaObj(map[string]any{"nodeId": map[string]any{"type": "string"}}, "nodeId"),
	}, false, h.toolGetNodeInventory)

	h.addTool(toolDefinition{
		Name:        "list_aero_players",
		Description: "List live online players aggregated across accessible connected Aero proxies and servers",
		InputSchema: schemaObj(map[string]any{
			"search":   map[string]any{"type": "string"},
			"serverId": map[string]any{"type": "string"},
			"groupId":  map[string]any{"type": "string"},
		}),
	}, false, h.toolListAeroPlayers)

	h.addTool(toolDefinition{
		Name:        "list_template_files",
		Description: "List stored files and sizes inside a server template",
		InputSchema: schemaObj(map[string]any{"templateId": map[string]any{"type": "string"}}, "templateId"),
	}, false, h.toolListTemplateFiles)

	h.addTool(toolDefinition{
		Name:        "read_template_file",
		Description: "Read editable text content of a template file (blocks .aelion-* secret files)",
		InputSchema: schemaObj(map[string]any{
			"templateId": map[string]any{"type": "string"},
			"path":       map[string]any{"type": "string"},
		}, "templateId", "path"),
	}, false, h.toolReadTemplateFile)

	h.addTool(toolDefinition{
		Name:        "get_server_metrics",
		Description: "Get historical CPU, memory, player count, and TPS/MSPT metrics for a server",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"range":    map[string]any{"type": "string", "enum": []string{"1h", "24h", "7d", "30d"}},
		}, "serverId"),
	}, false, h.toolGetServerMetrics)

	h.addTool(toolDefinition{
		Name:        "get_fleet_metrics",
		Description: "Get aggregated fleet-wide historical player, CPU, memory, and TPS/MSPT metrics",
		InputSchema: schemaObj(map[string]any{
			"range": map[string]any{"type": "string", "enum": []string{"1h", "24h", "7d", "30d"}},
		}),
	}, false, h.toolGetFleetMetrics)

	h.addTool(toolDefinition{
		Name:        "get_update_status",
		Description: "Check panel and connected daemon fleet update status for a release channel",
		InputSchema: schemaObj(map[string]any{
			"channel": map[string]any{"type": "string", "enum": []string{"stable", "rc", "nightly"}},
		}),
	}, false, h.toolGetUpdateStatus)

	h.addTool(toolDefinition{
		Name:        "list_alerts",
		Description: "List configured alert notification channels (redacted) and recent delivery history",
		InputSchema: schemaObj(map[string]any{
			"limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
		}),
	}, false, h.toolListAlerts)

	h.addTool(toolDefinition{
		Name:        "list_schedules",
		Description: "List configured scheduled tasks and cron automation runs",
		InputSchema: schemaObj(map[string]any{
			"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 500},
			"offset": map[string]any{"type": "integer", "minimum": 0},
		}),
	}, false, h.toolListSchedules)
}

func (h *Handler) requirePerm(ctx context.Context, p *auth.Principal, perms ...string) (bool, toolCallResult) {
	ok, err := h.hasPermission(ctx, p, perms...)
	if err != nil {
		return false, errorToolResult("authorization check failed")
	}
	if !ok {
		return false, errorToolResult("permission denied: requires " + strings.Join(perms, ", "))
	}
	return true, toolCallResult{}
}

func argString(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func argInt(args map[string]any, key string, fallback, minVal, maxVal int) int {
	raw, ok := args[key]
	if !ok || raw == nil {
		return fallback
	}
	var n int
	switch v := raw.(type) {
	case float64:
		n = int(v)
	case int:
		n = v
	default:
		return fallback
	}
	if n < minVal {
		return minVal
	}
	if maxVal > 0 && n > maxVal {
		return maxVal
	}
	return n
}

func argIntStrict(args map[string]any, key string, minVal, maxVal int) (int, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	var n int
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, fmt.Errorf("%s must be a whole integer", key)
		}
		if v < float64(minVal) || (maxVal > 0 && v > float64(maxVal)) {
			return 0, fmt.Errorf("%s must be between %d and %d", key, minVal, maxVal)
		}
		n = int(v)
	case int:
		if v < minVal || (maxVal > 0 && v > maxVal) {
			return 0, fmt.Errorf("%s must be between %d and %d", key, minVal, maxVal)
		}
		n = v
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return n, nil
}

func sliceRange[T any](items []T, args map[string]any) ([]T, map[string]any) {
	total := len(items)
	if items == nil {
		items = make([]T, 0)
	}
	limit := argInt(args, "limit", 50, 1, 500)
	offset := argInt(args, "offset", 0, 0, 0)
	start := offset
	if start > total {
		start = total
	}
	end := start + limit
	if end > total {
		end = total
	}
	return items[start:end], map[string]any{"total": total, "limit": limit, "offset": offset, "hasMore": end < total}
}

// isBlockedAelionFilePath blocks reading internal Aelion credential/token files
// and common secret files (forwarding.secret, .env*, private key/keystore files).
func isBlockedAelionFilePath(relPath string) bool {
	cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"))
	segs := strings.Split(cleaned, "/")
	for _, seg := range segs {
		lower := strings.ToLower(strings.TrimSpace(seg))
		if strings.HasPrefix(lower, ".aelion-") {
			return true
		}
	}
	last := strings.ToLower(strings.TrimSpace(segs[len(segs)-1]))
	if last == "aero.ae" || last == "forwarding.secret" || last == ".env" || strings.HasPrefix(last, ".env.") {
		return true
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx", ".jks"} {
		if strings.HasSuffix(last, ext) {
			return true
		}
	}
	return false
}

func (h *Handler) toolHealthCheck(ctx context.Context, p *auth.Principal, _ map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "logs.read"); !ok {
		return res
	}
	if h.deps.Health == nil {
		return errorToolResult("health service unavailable")
	}
	return jsonTextResult(h.deps.Health.Detailed(ctx))
}

func (h *Handler) toolListNodes(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "nodes.read"); !ok {
		return res
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	list, svcErr := h.deps.Nodes.FindAll(ctx)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	page, pagination := sliceRange(list, args)
	return jsonTextResult(map[string]any{"nodes": page, "pagination": pagination})
}

func (h *Handler) toolGetNode(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "nodes.read"); !ok {
		return res
	}
	nodeID := argString(args, "nodeId")
	if nodeID == "" {
		return errorToolResult("nodeId is required")
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	node, svcErr := h.deps.Nodes.FindByID(ctx, nodeID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(node)
}

func (h *Handler) listAccessibleServers(ctx context.Context, p *auth.Principal, filter servers.ListFilter) ([]servers.Response, toolCallResult, bool) {
	if ok, res := h.requirePerm(ctx, p, "servers.read"); !ok {
		return nil, res, false
	}
	if h.deps.Servers == nil || h.deps.ServersAccess == nil {
		return nil, errorToolResult("servers service unavailable"), false
	}
	all, ids, err := h.deps.ServersAccess.AccessibleServerIDs(ctx, p.UserID, servers.AccessViewer)
	if err != nil {
		return nil, errorToolResult("failed to resolve server access"), false
	}
	if !all && len(ids) == 0 {
		return []servers.Response{}, toolCallResult{}, true
	}
	rows, err := h.deps.Servers.List(ctx, filter, ids, all)
	if err != nil {
		return nil, errorToolResult("failed to list servers"), false
	}
	var runtimeMap livestatus.RuntimeMap
	if h.deps.Nodes != nil {
		runtimeMap = servers.BuildRuntimeMap(h.deps.Nodes.Manager())
	}
	out := make([]servers.Response, 0, len(rows))
	for _, row := range rows {
		out = append(out, servers.ToResponse(row, nil, servers.RuntimeFor(runtimeMap, row.NodeID)))
	}
	return out, toolCallResult{}, true
}

func (h *Handler) toolListServers(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	filter := servers.ListFilter{}
	if v := argString(args, "groupId"); v != "" {
		filter.GroupID = &v
	}
	if v := argString(args, "nodeId"); v != "" {
		filter.NodeID = &v
	}
	if v := argString(args, "status"); v != "" {
		filter.Status = &v
	}
	list, errRes, ok := h.listAccessibleServers(ctx, p, filter)
	if !ok {
		return errRes
	}
	page, pagination := sliceRange(list, args)
	return jsonTextResult(map[string]any{"servers": page, "pagination": pagination})
}

func (h *Handler) loadServerWithACL(ctx context.Context, p *auth.Principal, serverID string, perm string, level db.ServerAccessLevel) (db.Server, toolCallResult, bool) {
	if ok, res := h.requirePerm(ctx, p, perm); !ok {
		return db.Server{}, res, false
	}
	if serverID == "" {
		return db.Server{}, errorToolResult("serverId is required"), false
	}
	if h.deps.Queries == nil || h.deps.ServersAccess == nil {
		return db.Server{}, errorToolResult("servers service unavailable"), false
	}
	srv, err := h.deps.Queries.GetServerByID(ctx, serverID)
	if err != nil {
		return db.Server{}, errorToolResult("server not found"), false
	}
	accessLevel := servers.AccessViewer
	if level == db.ServerAccessLevelOPERATOR {
		accessLevel = servers.AccessOperator
	}
	allowed, err := h.deps.ServersAccess.CanAccessServer(ctx, p.UserID, serverID, accessLevel)
	if err != nil || !allowed {
		return db.Server{}, errorToolResult("permission denied for server"), false
	}
	return srv, toolCallResult{}, true
}

func (h *Handler) toolGetServer(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	var runtimeMap livestatus.RuntimeMap
	if h.deps.Nodes != nil {
		runtimeMap = servers.BuildRuntimeMap(h.deps.Nodes.Manager())
	}
	return jsonTextResult(servers.ToResponse(srv, nil, servers.RuntimeFor(runtimeMap, srv.NodeID)))
}

func (h *Handler) toolGetServerLogs(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	if h.deps.Console == nil {
		return errorToolResult("console service unavailable")
	}
	limit := argInt(args, "limit", 100, 1, 500)
	res, err := h.deps.Console.GetLatestMessages(ctx, srv.ID, int32(limit))
	if err != nil {
		return errorToolResult("failed to fetch server console logs")
	}
	return jsonTextResult(res)
}

func (h *Handler) toolListGroups(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "server_groups.read"); !ok {
		return res
	}
	if h.deps.Groups == nil {
		return errorToolResult("groups service unavailable")
	}
	list, svcErr := h.deps.Groups.FindAll(ctx, p.UserID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	page, pagination := sliceRange(list, args)
	return jsonTextResult(map[string]any{"groups": page, "pagination": pagination})
}

func (h *Handler) toolGetGroup(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "server_groups.read"); !ok {
		return res
	}
	groupID := argString(args, "groupId")
	if groupID == "" {
		return errorToolResult("groupId is required")
	}
	if h.deps.Groups == nil {
		return errorToolResult("groups service unavailable")
	}
	data, svcErr := h.deps.Groups.FindByID(ctx, groupID, p.UserID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(data)
}

func (h *Handler) toolListTemplates(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "templates.read"); !ok {
		return res
	}
	if h.deps.Templates == nil {
		return errorToolResult("templates service unavailable")
	}
	list, svcErr := h.deps.Templates.FindAll(ctx)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	page, pagination := sliceRange(list, args)
	return jsonTextResult(map[string]any{"templates": page, "pagination": pagination})
}

func (h *Handler) toolGetTemplate(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "templates.read"); !ok {
		return res
	}
	templateID := argString(args, "templateId")
	if templateID == "" {
		return errorToolResult("templateId is required")
	}
	if h.deps.Templates == nil {
		return errorToolResult("templates service unavailable")
	}
	data, svcErr := h.deps.Templates.FindByID(ctx, templateID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(data)
}

func (h *Handler) toolListServerFiles(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	if h.deps.Files == nil {
		return errorToolResult("files service unavailable")
	}
	relPath := argString(args, "path")
	raw, svcErr := h.deps.Files.List(ctx, srv, relPath)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return jsonTextResult(map[string]any{"entries": []any{}})
	}
	if entries, ok := decoded.([]any); ok {
		page, pagination := sliceRange(entries, args)
		return jsonTextResult(map[string]any{"entries": page, "pagination": pagination})
	}
	return jsonTextResult(decoded)
}

func (h *Handler) toolReadServerFile(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	relPath := argString(args, "path")
	if relPath == "" {
		return errorToolResult("path is required")
	}
	if files.PathUnsafe(relPath) || isBlockedAelionFilePath(relPath) {
		return errorToolResult("reading this file path is not allowed")
	}
	if h.deps.Files == nil {
		return errorToolResult("files service unavailable")
	}
	raw, svcErr := h.deps.Files.Read(ctx, srv, relPath)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	var decoded any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return jsonTextResult(map[string]any{"content": string(raw)})
	}
	return jsonTextResult(decoded)
}

func (h *Handler) toolListPlugins(ctx context.Context, p *auth.Principal, _ map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "settings.read"); !ok {
		return res
	}
	pkgs := plugins.ListPackages()
	var custom []plugins.CustomSourceView
	if h.deps.Plugins != nil {
		custom = h.deps.Plugins.ListCustomSourceViews(ctx)
	}
	if custom == nil {
		custom = []plugins.CustomSourceView{}
	}
	return jsonTextResult(map[string]any{
		"packages":      pkgs,
		"customSources": custom,
	})
}

func (h *Handler) toolListAeroProxies(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	list, errRes, ok := h.listAccessibleServers(ctx, p, servers.ListFilter{})
	if !ok {
		return errRes
	}
	proxies := make([]servers.Response, 0)
	for _, srv := range list {
		sw := strings.ToUpper(srv.Software)
		if sw == "VELOCITY" || sw == "BUNGEECORD" || sw == "WATERFALL" || strings.EqualFold(srv.Type, "PROXY") {
			proxies = append(proxies, srv)
		}
	}
	page, pagination := sliceRange(proxies, args)
	return jsonTextResult(map[string]any{"proxies": page, "pagination": pagination})
}

func (h *Handler) toolListServerBackups(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	rows, err := h.deps.Queries.ListServerSnapshots(ctx, srv.ID)
	if err != nil {
		return errorToolResult("failed to list server backups")
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, servers.MapSnapshotToResponse(row))
	}
	page, pagination := sliceRange(out, args)
	return jsonTextResult(map[string]any{"backups": page, "pagination": pagination})
}

func (h *Handler) toolListAuditLogs(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "logs.audit"); !ok {
		return res
	}
	if h.deps.Logs == nil {
		return errorToolResult("logs service unavailable")
	}
	var actions []string
	if act := argString(args, "action"); act != "" {
		actions = []string{act}
	}
	res, err := h.deps.Logs.GetAuditLogs(ctx, logs.AuditFilters{
		UserID:   argString(args, "userId"),
		Resource: argString(args, "resource"),
		Actions:  actions,
		Limit:    argInt(args, "limit", 50, 1, 500),
		Offset:   argInt(args, "offset", 0, 0, 0),
	})
	if err != nil {
		return errorToolResult("failed to query audit logs")
	}
	return jsonTextResult(res)
}

func (h *Handler) toolListJobs(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "jobs.read"); !ok {
		return res
	}
	if h.deps.Jobs == nil {
		return errorToolResult("jobs service unavailable")
	}
	filter := jobs.JobFilter{
		Limit:  argInt(args, "limit", 50, 1, 500),
		Offset: argInt(args, "offset", 0, 0, 0),
	}
	if st := argString(args, "status"); st != "" {
		filter.Status = []string{st}
	}
	if tp := argString(args, "type"); tp != "" {
		filter.Type = []string{tp}
	}
	canReadAll, _ := h.hasPermission(ctx, p, "jobs.read.all")
	if !canReadAll {
		filter.CreatedBy = p.UserID
	}
	rows, err := h.deps.Jobs.List(ctx, filter)
	if err != nil {
		return errorToolResult("failed to list jobs")
	}
	return jsonTextResult(map[string]any{"jobs": rows})
}

func (h *Handler) toolGetNodeInventory(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "nodes.read"); !ok {
		return res
	}
	nodeID := argString(args, "nodeId")
	if nodeID == "" {
		return errorToolResult("nodeId is required")
	}
	if h.deps.Queries == nil || h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	node, err := h.deps.Queries.GetNodeByID(ctx, nodeID)
	if err != nil {
		return errorToolResult("node not found")
	}
	hb := h.deps.Nodes.Manager().LastHeartbeat(nodeID)
	if hb == nil {
		return jsonTextResult(map[string]any{
			"nodeId":         nodeID,
			"nodeName":       node.Name,
			"runningServers": []any{},
			"timestamp":      nil,
			"message":        "No heartbeat data available (node may be offline)",
		})
	}
	serverIDs := hb.RunningServers
	if h.deps.ServersAccess != nil && len(serverIDs) > 0 {
		allAccessible, allowedIDs, aclErr := h.deps.ServersAccess.AccessibleServerIDs(ctx, p.UserID, servers.AccessViewer)
		if aclErr != nil {
			return errorToolResult("failed to resolve server access")
		}
		if !allAccessible {
			allowedSet := make(map[string]struct{}, len(allowedIDs))
			for _, id := range allowedIDs {
				allowedSet[id] = struct{}{}
			}
			filtered := make([]string, 0, len(serverIDs))
			for _, sid := range serverIDs {
				if _, ok := allowedSet[sid]; ok {
					filtered = append(filtered, sid)
				}
			}
			serverIDs = filtered
		}
	}
	inventory := make([]map[string]any, 0, len(serverIDs))
	if len(serverIDs) > 0 {
		srvRows, listErr := h.deps.Queries.ListServersBasicByIDs(ctx, serverIDs)
		if listErr != nil {
			return errorToolResult("failed to fetch node inventory")
		}
		byID := make(map[string]db.ListServersBasicByIDsRow, len(srvRows))
		for _, srv := range srvRows {
			byID[srv.ID] = srv
		}
		for _, sid := range serverIDs {
			entry := map[string]any{"serverId": sid, "serverName": "unknown", "port": nil}
			if srv, ok := byID[sid]; ok {
				if srv.Name != "" {
					entry["serverName"] = srv.Name
				}
				if srv.Port != 0 {
					entry["port"] = srv.Port
				}
			}
			inventory = append(inventory, entry)
		}
	}
	return jsonTextResult(map[string]any{
		"nodeId":         nodeID,
		"nodeName":       node.Name,
		"runningServers": inventory,
		"timestamp":      common.ISO(hb.Timestamp),
		"allocated": map[string]any{
			"memory": hb.Allocated.Memory,
			"cpu":    hb.Allocated.Cpu,
			"disk":   hb.Allocated.Disk,
		},
		"total": map[string]any{
			"memory": hb.Total.Memory,
			"cpu":    hb.Total.Cpu,
			"disk":   hb.Total.Disk,
		},
	})
}

func (h *Handler) accessibleLiveAeroTargets(ctx context.Context, p *auth.Principal, level db.ServerAccessLevel) ([]aero.LivePlayerServer, toolCallResult, bool) {
	if h.deps.Servers == nil || h.deps.ServersAccess == nil {
		return nil, errorToolResult("servers service unavailable"), false
	}
	accessLevel := servers.AccessViewer
	if level == db.ServerAccessLevelOPERATOR {
		accessLevel = servers.AccessOperator
	}
	all, ids, err := h.deps.ServersAccess.AccessibleServerIDs(ctx, p.UserID, accessLevel)
	if err != nil {
		return nil, errorToolResult("failed to resolve server access"), false
	}
	if !all && len(ids) == 0 {
		return []aero.LivePlayerServer{}, toolCallResult{}, true
	}
	rows, err := h.deps.Servers.List(ctx, servers.ListFilter{}, ids, all)
	if err != nil {
		return nil, errorToolResult("failed to list servers"), false
	}
	groupNames := make(map[string]string)
	if h.deps.Queries != nil {
		if grps, gErr := h.deps.Queries.ListServerGroups(ctx, nil); gErr == nil {
			for _, g := range grps {
				groupNames[g.ID] = g.Name
			}
		}
	}
	var runtimeMap livestatus.RuntimeMap
	if h.deps.Nodes != nil {
		runtimeMap = servers.BuildRuntimeMap(h.deps.Nodes.Manager())
	}
	targets := make([]aero.LivePlayerServer, 0, len(rows))
	for _, row := range rows {
		if !aero.SoftwareSupportsAero(row.Software) {
			continue
		}
		mapped := servers.ToResponse(row, nil, servers.RuntimeFor(runtimeMap, row.NodeID))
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
		targets = append(targets, aero.LivePlayerServer{
			ID:        row.ID,
			Name:      row.Name,
			NodeID:    row.NodeID,
			Software:  row.Software,
			GroupID:   row.GroupID,
			GroupName: groupName,
		})
	}
	return targets, toolCallResult{}, true
}

func (h *Handler) toolListAeroPlayers(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "servers.read"); !ok {
		return res
	}
	if h.deps.Aero == nil {
		return errorToolResult("aero service unavailable")
	}
	targets, errRes, ok := h.accessibleLiveAeroTargets(ctx, p, db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	res := h.deps.Aero.ListLiveNetworkPlayers(ctx, targets, aero.LivePlayersFilter{
		Search:   argString(args, "search"),
		ServerID: argString(args, "serverId"),
		GroupID:  argString(args, "groupId"),
	})
	return jsonTextResult(res)
}

func (h *Handler) toolListTemplateFiles(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "templates.read"); !ok {
		return res
	}
	templateID := argString(args, "templateId")
	if templateID == "" {
		return errorToolResult("templateId is required")
	}
	if h.deps.Templates == nil {
		return errorToolResult("templates service unavailable")
	}
	data, svcErr := h.deps.Templates.GetFiles(ctx, templateID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	page, pagination := sliceRange(data.Files, args)
	return jsonTextResult(map[string]any{
		"files":      page,
		"totalSize":  data.TotalSize,
		"fileCount":  data.FileCount,
		"pagination": pagination,
	})
}

func (h *Handler) toolReadTemplateFile(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "templates.read"); !ok {
		return res
	}
	templateID := argString(args, "templateId")
	if templateID == "" {
		return errorToolResult("templateId is required")
	}
	relPath := argString(args, "path")
	if relPath == "" {
		return errorToolResult("path is required")
	}
	if files.PathUnsafe(relPath) || isBlockedAelionFilePath(relPath) {
		return errorToolResult("reading this file path is not allowed")
	}
	if h.deps.Templates == nil {
		return errorToolResult("templates service unavailable")
	}
	data, svcErr := h.deps.Templates.ReadFileContent(ctx, templateID, relPath)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(data)
}

func (h *Handler) toolGetServerMetrics(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.read", db.ServerAccessLevelVIEWER)
	if !ok {
		return errRes
	}
	if h.deps.Metrics == nil {
		return errorToolResult("metrics service unavailable")
	}
	data, svcErr := h.deps.Metrics.GetServerMetrics(ctx, srv.ID, argString(args, "range"))
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(data)
}

func (h *Handler) toolGetFleetMetrics(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "system.metrics.read"); !ok {
		return res
	}
	if h.deps.Metrics == nil {
		return errorToolResult("metrics service unavailable")
	}
	data, svcErr := h.deps.Metrics.GetFleetMetrics(ctx, argString(args, "range"))
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(data)
}

func (h *Handler) toolGetUpdateStatus(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "settings.read"); !ok {
		return res
	}
	checker := h.deps.UpdateChecker
	if checker == nil {
		checker = updater.NewStatusChecker(updater.StatusCheckerConfig{
			CurrentVersion: project.ResolvedVersion(),
		})
	}
	ch := checker.DefaultChannel()
	if raw := argString(args, "channel"); raw != "" {
		parsed, err := updater.ParseChannel(raw)
		if err != nil {
			return errorToolResult("channel must be stable, rc, or nightly")
		}
		ch = parsed
	}
	status := checker.Check(ctx, ch)
	status.Nodes = []updater.NodeUpdateStatus{}
	if h.deps.Nodes != nil {
		if nodeStatuses, err := h.deps.Nodes.FleetUpdateStatuses(ctx, status.LatestVersion); err == nil {
			status.Nodes = nodeStatuses
		}
	}
	return jsonTextResult(status)
}

func (h *Handler) toolListAlerts(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "settings.read"); !ok {
		return res
	}
	if h.deps.Notifications == nil {
		return errorToolResult("notifications service unavailable")
	}
	channels, err := h.deps.Notifications.ListChannels(ctx)
	if err != nil {
		return errorToolResult("failed to list alert channels")
	}
	limit := argInt(args, "limit", 50, 1, 500)
	deliveries, err := h.deps.Notifications.ListDeliveries(ctx, int32(limit))
	if err != nil {
		return errorToolResult("failed to list alert deliveries")
	}
	return jsonTextResult(map[string]any{
		"channels":   channels,
		"deliveries": deliveries,
	})
}

func (h *Handler) toolListSchedules(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "settings.read"); !ok {
		return res
	}
	if h.deps.Schedules == nil {
		return errorToolResult("schedules service unavailable")
	}
	rows, err := h.deps.Schedules.List(ctx)
	if err != nil {
		return errorToolResult("failed to list schedules")
	}
	hasAllAccess, _ := h.hasPermission(ctx, p, "servers.access.all")
	filtered := rows
	if !hasAllAccess {
		filtered = make([]schedules.TaskResponse, 0, len(rows))
		for _, row := range rows {
			if h.deps.ServersAccess == nil {
				continue
			}
			tid := ""
			if row.TargetID != nil {
				tid = strings.TrimSpace(*row.TargetID)
			}
			switch schedules.TargetType(strings.ToLower(strings.TrimSpace(row.TargetType))) {
			case schedules.TargetServer:
				if tid != "" {
					if ok, aErr := h.deps.ServersAccess.CanAccessServer(ctx, p.UserID, tid, servers.AccessViewer); aErr == nil && ok {
						filtered = append(filtered, row)
					}
				}
			case schedules.TargetGroup:
				if tid != "" {
					if ok, aErr := h.deps.ServersAccess.CanAccessGroup(ctx, p.UserID, tid, servers.AccessViewer); aErr == nil && ok {
						filtered = append(filtered, row)
					}
				}
			}
		}
	}
	page, pagination := sliceRange(filtered, args)
	return jsonTextResult(map[string]any{
		"schedules":  page,
		"pagination": pagination,
	})
}
