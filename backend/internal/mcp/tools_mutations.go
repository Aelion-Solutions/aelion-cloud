package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	types "github.com/Aelion-Solutions/aelion-cloud/backend/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

func (h *Handler) registerMutatingTools() {
	h.addTool(toolDefinition{
		Name:        "server_power",
		Description: "Perform a power action (start, stop, restart, kill) on a server",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"action":   map[string]any{"type": "string", "enum": []string{"start", "stop", "restart", "kill"}},
		}, "serverId", "action"),
	}, true, h.toolServerPower)

	h.addTool(toolDefinition{
		Name:        "server_command",
		Description: "Send a console command to a running server",
		InputSchema: schemaObj(map[string]any{
			"serverId": map[string]any{"type": "string"},
			"command":  map[string]any{"type": "string"},
		}, "serverId", "command"),
	}, true, h.toolServerCommand)

	h.addTool(toolDefinition{
		Name:        "group_scale",
		Description: "Update scaling bounds (minInstances / maxInstances / enabled) on a server group",
		InputSchema: schemaObj(map[string]any{
			"groupId":      map[string]any{"type": "string"},
			"minInstances": map[string]any{"type": "integer", "minimum": 0},
			"maxInstances": map[string]any{"type": "integer", "minimum": 1},
			"minServers":   map[string]any{"type": "integer", "minimum": 0},
			"maxServers":   map[string]any{"type": "integer", "minimum": 1},
			"enabled":      map[string]any{"type": "boolean"},
		}, "groupId"),
	}, true, h.toolGroupScale)

	h.addTool(toolDefinition{
		Name:        "create_server_backup",
		Description: "Trigger an on-demand backup snapshot for a server",
		InputSchema: schemaObj(map[string]any{
			"serverId":      map[string]any{"type": "string"},
			"includeWorlds": map[string]any{"type": "boolean"},
			"includeLogs":   map[string]any{"type": "boolean"},
			"includeCache":  map[string]any{"type": "boolean"},
			"compress":      map[string]any{"type": "boolean"},
		}, "serverId"),
	}, true, h.toolCreateServerBackup)
}

var mcpPowerActions = map[string]servers.LifecycleAction{
	"start":   servers.ActionStart,
	"stop":    servers.ActionStop,
	"restart": servers.ActionRestart,
	"kill":    servers.ActionKill,
}

func (h *Handler) toolServerPower(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.execute", db.ServerAccessLevelOPERATOR)
	if !ok {
		return errRes
	}
	actionName := strings.ToLower(argString(args, "action"))
	action, valid := mcpPowerActions[actionName]
	if !valid {
		return errorToolResult("action must be one of: start, stop, restart, kill")
	}
	if h.deps.Lifecycle == nil || h.deps.Nodes == nil {
		return errorToolResult("server lifecycle service unavailable")
	}
	liveStatus := servers.ComputeLiveStatus(srv, h.deps.Nodes.Manager())
	if svcErr := servers.ValidateAction(action, liveStatus); svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	msg, _, svcErr := h.deps.Lifecycle.PerformAction(ctx, srv, action)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(map[string]any{"serverId": srv.ID, "action": actionName, "message": msg})
}

func (h *Handler) toolServerCommand(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.execute", db.ServerAccessLevelOPERATOR)
	if !ok {
		return errRes
	}
	cmd := strings.TrimSpace(argString(args, "command"))
	if cmd == "" {
		return errorToolResult("command cannot be empty")
	}
	if h.deps.ConsoleCmdLimiter != nil && !h.deps.ConsoleCmdLimiter.Allow(ctx, p.UserID, srv.ID) {
		return errorToolResult("console command rate limit exceeded")
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	if h.deps.Console != nil {
		_ = h.deps.Console.AddMessage(ctx, srv.ID, types.ConsoleLineType_CONSOLE_LINE_COMMAND, "> "+cmd)
	}
	if h.deps.Bus != nil {
		h.deps.Bus.PublishConsole(srv.ID, &types.ConsoleEvent{
			Event: &types.ConsoleEvent_Line{Line: &types.ConsoleLine{
				ServerId:  srv.ID,
				Timestamp: timestamppb.New(time.Now()),
				Type:      types.ConsoleLineType_CONSOLE_LINE_COMMAND,
				Content:   "> " + cmd,
			}},
		})
	}
	res := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.ConsoleCommandFromPayload(srv.ID, cmd, p.UserID), 0, false)
	if res == nil {
		return errorToolResult("node not connected")
	}
	if !res.Success {
		return errorToolResult(res.Error)
	}
	return jsonTextResult(map[string]any{"serverId": srv.ID, "command": cmd, "success": true})
}

func (h *Handler) toolGroupScale(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "server_groups.update"); !ok {
		return res
	}
	groupID := argString(args, "groupId")
	if groupID == "" {
		return errorToolResult("groupId is required")
	}
	if h.deps.Groups == nil || h.deps.ServersAccess == nil {
		return errorToolResult("groups service unavailable")
	}
	allowed, err := h.deps.ServersAccess.CanAccessGroup(ctx, p.UserID, groupID, servers.AccessOperator)
	if err != nil || !allowed {
		return errorToolResult("permission denied for group")
	}
	current, svcErr := h.deps.Groups.FindByID(ctx, groupID, p.UserID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	scaling := current.Scaling
	changed := false
	if _, ok := args["minInstances"]; ok {
		scaling.MinInstances = argInt(args, "minInstances", scaling.MinInstances, 0, 1000)
		changed = true
	} else if _, ok := args["minServers"]; ok {
		scaling.MinInstances = argInt(args, "minServers", scaling.MinInstances, 0, 1000)
		changed = true
	}
	if _, ok := args["maxInstances"]; ok {
		scaling.MaxInstances = argInt(args, "maxInstances", scaling.MaxInstances, 1, 1000)
		changed = true
	} else if _, ok := args["maxServers"]; ok {
		scaling.MaxInstances = argInt(args, "maxServers", scaling.MaxInstances, 1, 1000)
		changed = true
	}
	if v, ok := args["enabled"].(bool); ok {
		scaling.Enabled = v
		changed = true
	}
	if !changed {
		return errorToolResult("provide at least one of minInstances, maxInstances, or enabled")
	}
	updated, svcErr := h.deps.Groups.Update(ctx, groupID, groups.UpdateInput{Scaling: &scaling})
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(updated)
}

func (h *Handler) toolCreateServerBackup(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.execute", db.ServerAccessLevelOPERATOR)
	if !ok {
		return errRes
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	boolPtr := func(key string) *bool {
		if v, exists := args[key].(bool); exists {
			return &v
		}
		return nil
	}
	res := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
		ServerId:      srv.ID,
		IncludeWorlds: boolPtr("includeWorlds"),
		IncludeLogs:   boolPtr("includeLogs"),
		IncludeCache:  boolPtr("includeCache"),
		Compressed:    boolPtr("compress"),
	}), 0, false)
	if res == nil {
		return errorToolResult("node unavailable for backup")
	}
	if !res.Success {
		return errorToolResult(res.Error)
	}
	var decoded any
	if len(res.Data) > 0 && json.Unmarshal(res.Data, &decoded) == nil {
		return jsonTextResult(decoded)
	}
	return jsonTextResult(map[string]any{"serverId": srv.ID, "created": true})
}
