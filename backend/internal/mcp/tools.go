package mcp

import (
	"context"
	"encoding/json"
	"path"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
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

func sliceRange[T any](items []T, args map[string]any) ([]T, map[string]any) {
	total := len(items)
	if items == nil {
		items = make([]T, 0)
	}
	_, hasLimit := args["limit"]
	_, hasOffset := args["offset"]
	if !hasLimit && !hasOffset {
		return items, map[string]any{"total": total, "limit": total, "offset": 0, "hasMore": false}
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
// (any path segment starting with ".aelion-").
func isBlockedAelionFilePath(relPath string) bool {
	cleaned := path.Clean(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"))
	for _, seg := range strings.Split(cleaned, "/") {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(seg)), ".aelion-") {
			return true
		}
	}
	return false
}

func (h *Handler) toolHealthCheck(ctx context.Context, _ *auth.Principal, _ map[string]any) toolCallResult {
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

func (h *Handler) toolListAeroProxies(ctx context.Context, p *auth.Principal, _ map[string]any) toolCallResult {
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
	return jsonTextResult(map[string]any{"proxies": proxies})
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
	return jsonTextResult(map[string]any{"backups": out})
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
