package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func (h *Handler) registerMutatingTools() {
	h.addTool(toolDefinition{
		Name:        "server_power",
		Description: "Perform a power action (start, stop, restart, kill) on a server",
		InputSchema: schemaObj(map[string]any{
			"serverId":       map[string]any{"type": "string"},
			"action":         map[string]any{"type": "string", "enum": []string{"start", "stop", "restart", "kill"}},
			"idempotencyKey": map[string]any{"type": "string"},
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

	h.addTool(toolDefinition{
		Name:        "trigger_template_rollout",
		Description: "Trigger a gradual or full template rollout on a server group",
		InputSchema: schemaObj(map[string]any{
			"groupId":             map[string]any{"type": "string"},
			"mode":                map[string]any{"type": "string", "enum": []string{"gradual", "full"}},
			"maxSurge":            map[string]any{"type": "integer", "minimum": 1},
			"drainStrategy":       map[string]any{"type": "string", "enum": []string{"passive", "transfer"}},
			"drainTimeoutSeconds": map[string]any{"type": "integer", "minimum": 5},
			"drainPlayers":        map[string]any{"type": "boolean"},
		}, "groupId"),
	}, true, h.toolTriggerTemplateRollout)

	h.addTool(toolDefinition{
		Name:        "drain_node",
		Description: "Cordon a daemon node and evacuate ephemeral group servers onto healthy nodes",
		InputSchema: schemaObj(map[string]any{
			"nodeId":              map[string]any{"type": "string"},
			"reason":              map[string]any{"type": "string"},
			"stopStandalone":      map[string]any{"type": "boolean"},
			"graceTimeoutSeconds": map[string]any{"type": "integer", "minimum": 1},
		}, "nodeId"),
	}, true, h.toolDrainNode)

	h.addTool(toolDefinition{
		Name:        "undrain_node",
		Description: "Remove maintenance drain/cordon state from a daemon node",
		InputSchema: schemaObj(map[string]any{
			"nodeId": map[string]any{"type": "string"},
		}, "nodeId"),
	}, true, h.toolUndrainNode)

	h.addTool(toolDefinition{
		Name:        "drain_group_capacity",
		Description: "Start a capacity drain on a server group",
		InputSchema: schemaObj(map[string]any{
			"groupId":     map[string]any{"type": "string"},
			"kickMessage": map[string]any{"type": "string"},
		}, "groupId"),
	}, true, h.toolDrainGroupCapacity)

	h.addTool(toolDefinition{
		Name:        "transfer_aero_player",
		Description: "Transfer an online player to another server or group via Aero",
		InputSchema: schemaObj(map[string]any{
			"uuid":           map[string]any{"type": "string"},
			"serverId":       map[string]any{"type": "string"},
			"targetServerId": map[string]any{"type": "string"},
			"targetGroupId":  map[string]any{"type": "string"},
		}, "uuid"),
	}, true, h.toolTransferAeroPlayer)

	h.addTool(toolDefinition{
		Name:        "prefetch_plugin",
		Description: "Prefetch a built-in plugin package (packageId) or custom plugin source (sourceId) into cache",
		InputSchema: schemaObj(map[string]any{
			"packageId": map[string]any{"type": "string"},
			"sourceId":  map[string]any{"type": "string"},
		}),
	}, true, h.toolPrefetchPlugin)

	h.addTool(toolDefinition{
		Name:        "restore_server_backup",
		Description: "Destructively restore a server from a backup snapshot (requires explicit confirm: true)",
		InputSchema: schemaObj(map[string]any{
			"serverId":       map[string]any{"type": "string"},
			"snapshotId":     map[string]any{"type": "string"},
			"confirm":        map[string]any{"type": "boolean"},
			"createSnapshot": map[string]any{"type": "boolean"},
			"autoStart":      map[string]any{"type": "boolean"},
		}, "serverId", "snapshotId", "confirm"),
	}, true, h.toolRestoreServerBackup)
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
	idemKey := strings.TrimSpace(argString(args, "idempotencyKey"))
	idemScope := servers.BuildScope(p.UserID, "MCP", "server_power:"+srv.ID+":"+actionName, idemKey)
	if idemScope != "" && h.deps.Idempotency != nil {
		if replay := h.deps.Idempotency.GetReplay(ctx, idemScope); replay != nil && len(replay.Body) > 0 {
			var decoded any
			if json.Unmarshal(replay.Body, &decoded) == nil {
				return jsonTextResult(decoded)
			}
		}
	}
	liveStatus := servers.ComputeLiveStatus(srv, h.deps.Nodes.Manager())
	if svcErr := servers.ValidateAction(action, liveStatus); svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	if !h.allowServerPowerAction(ctx, srv.ID) {
		return errorToolResult("action throttled: wait before issuing another power action on this server")
	}
	msg, _, svcErr := h.deps.Lifecycle.PerformAction(ctx, srv, action)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	payload := map[string]any{"serverId": srv.ID, "action": actionName, "message": msg}
	if idemScope != "" && h.deps.Idempotency != nil {
		if raw, err := json.Marshal(payload); err == nil {
			h.deps.Idempotency.SetReplay(ctx, idemScope, servers.IdempotencyReplay{
				Kind: servers.ReplaySuccess,
				Body: raw,
			})
		}
	}
	return jsonTextResult(payload)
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
	if len(cmd) > 4096 || strings.ContainsAny(cmd, "\r\n") {
		return errorToolResult("invalid console command")
	}
	if h.deps.ConsoleCmdLimiter != nil && !h.deps.ConsoleCmdLimiter.Allow(ctx, p.UserID, srv.ID) {
		return errorToolResult("console command rate limit exceeded")
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	res := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.ConsoleCommandFromPayload(srv.ID, cmd, p.UserID), 0, false)
	if res == nil {
		return errorToolResult("node not connected")
	}
	if !res.Success {
		return errorToolResult(res.Error)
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
	var (
		minPtr     *int
		maxPtr     *int
		enabledPtr *bool
	)
	if _, ok := args["minInstances"]; ok {
		v, err := argIntStrict(args, "minInstances", 0, 1000)
		if err != nil {
			return errorToolResult(err.Error())
		}
		minPtr = &v
	} else if _, ok := args["minServers"]; ok {
		v, err := argIntStrict(args, "minServers", 0, 1000)
		if err != nil {
			return errorToolResult(err.Error())
		}
		minPtr = &v
	}
	if _, ok := args["maxInstances"]; ok {
		v, err := argIntStrict(args, "maxInstances", 1, 1000)
		if err != nil {
			return errorToolResult(err.Error())
		}
		maxPtr = &v
	} else if _, ok := args["maxServers"]; ok {
		v, err := argIntStrict(args, "maxServers", 1, 1000)
		if err != nil {
			return errorToolResult(err.Error())
		}
		maxPtr = &v
	}
	if rawEnabled, exists := args["enabled"]; exists {
		v, ok := rawEnabled.(bool)
		if !ok {
			return errorToolResult("enabled must be a boolean")
		}
		enabledPtr = &v
	}
	if minPtr == nil && maxPtr == nil && enabledPtr == nil {
		return errorToolResult("provide at least one of minInstances, maxInstances, or enabled")
	}
	updated, svcErr := h.deps.Groups.UpdateScalingBounds(ctx, groupID, minPtr, maxPtr, enabledPtr)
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

func (h *Handler) toolTriggerTemplateRollout(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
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
	mode := strings.ToLower(argString(args, "mode"))
	if mode == "" {
		mode = "gradual"
	}
	if mode != "gradual" && mode != "full" {
		return errorToolResult("mode must be gradual or full")
	}
	drainStrategy := strings.ToLower(argString(args, "drainStrategy"))
	if drainStrategy != "" && drainStrategy != "passive" && drainStrategy != "transfer" {
		return errorToolResult("drainStrategy must be passive or transfer")
	}
	opts := groups.RolloutOptions{
		DrainStrategy: drainStrategy,
	}
	if _, exists := args["maxSurge"]; exists {
		v, err := argIntStrict(args, "maxSurge", 0, 100)
		if err != nil {
			return errorToolResult(err.Error())
		}
		opts.MaxSurge = v
	}
	if _, exists := args["drainTimeoutSeconds"]; exists {
		v, err := argIntStrict(args, "drainTimeoutSeconds", 0, 3600)
		if err != nil {
			return errorToolResult(err.Error())
		}
		opts.DrainTimeoutSeconds = v
	}
	if v, exists := args["drainPlayers"].(bool); exists {
		opts.DrainPlayers = &v
	}
	if mode == "full" {
		res, svcErr := h.deps.Groups.StartFullRolloutWithOptions(ctx, groupID, p.UserID, opts)
		if svcErr != nil {
			return errorToolResult(svcErr.Message)
		}
		return jsonTextResult(res)
	}
	res, svcErr := h.deps.Groups.StartGradualRolloutWithOptions(ctx, groupID, opts)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(res)
}

func (h *Handler) toolDrainNode(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "nodes.update"); !ok {
		return res
	}
	nodeID := argString(args, "nodeId")
	if nodeID == "" {
		return errorToolResult("nodeId is required")
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	reason := sanitizeLogValue(argString(args, "reason"))
	stopStandalone, _ := args["stopStandalone"].(bool)
	graceSec := 0
	if _, exists := args["graceTimeoutSeconds"]; exists {
		v, err := argIntStrict(args, "graceTimeoutSeconds", 0, 3600)
		if err != nil {
			return errorToolResult(err.Error())
		}
		graceSec = v
	}
	if h.deps.NodeDrainEvacuator != nil {
		status, svcErr := h.deps.Nodes.Drain(ctx, nodeID, nodes.DrainOptions{
			Reason:              reason,
			StopStandalone:      stopStandalone,
			GraceTimeoutSeconds: graceSec,
		}, h.deps.NodeDrainEvacuator)
		if svcErr != nil {
			return errorToolResult(svcErr.Message)
		}
		return jsonTextResult(status)
	}
	res, svcErr := h.deps.Nodes.StartDrain(ctx, nodeID, reason)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(res)
}

func (h *Handler) toolUndrainNode(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "nodes.update"); !ok {
		return res
	}
	nodeID := argString(args, "nodeId")
	if nodeID == "" {
		return errorToolResult("nodeId is required")
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}
	res, svcErr := h.deps.Nodes.StopDrain(ctx, nodeID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(res)
}

func (h *Handler) toolDrainGroupCapacity(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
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
	var kickMsg *string
	if raw := sanitizeLogValue(argString(args, "kickMessage")); raw != "" {
		kickMsg = &raw
	}
	data, svcErr := h.deps.Groups.StartCapacityDrain(ctx, groupID, kickMsg)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(groups.DataToRestGroup(data))
}

func (h *Handler) toolTransferAeroPlayer(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "servers.execute"); !ok {
		return res
	}
	playerUUID := argString(args, "uuid")
	if playerUUID == "" {
		return errorToolResult("uuid is required")
	}
	targetServerID := argString(args, "targetServerId")
	targetGroupID := argString(args, "targetGroupId")
	if targetServerID == "" && targetGroupID == "" {
		return errorToolResult("targetServerId or targetGroupId is required")
	}
	if h.deps.Aero == nil {
		return errorToolResult("aero service unavailable")
	}

	sourceServerID := argString(args, "serverId")
	if sourceServerID == "" {
		targets, errRes, ok := h.accessibleLiveAeroTargets(ctx, p, db.ServerAccessLevelOPERATOR)
		if !ok {
			return errRes
		}
		found := h.deps.Aero.LocateLivePlayer(ctx, targets, playerUUID)
		if found == nil {
			return errorToolResult("player not found online on any accessible server")
		}
		sourceServerID = found.PreferredControlServerID()
		playerUUID = found.UUID
	}

	srv, errRes, ok := h.loadServerWithACL(ctx, p, sourceServerID, "servers.execute", db.ServerAccessLevelOPERATOR)
	if !ok {
		return errRes
	}
	if h.deps.ServersAccess == nil {
		return errorToolResult("server access service unavailable")
	}
	if targetServerID != "" {
		allowed, err := h.deps.ServersAccess.CanAccessServer(ctx, p.UserID, targetServerID, servers.AccessOperator)
		if err != nil || !allowed {
			return errorToolResult("permission denied for destination server")
		}
	}
	if targetGroupID != "" {
		allowed, err := h.deps.ServersAccess.CanAccessGroup(ctx, p.UserID, targetGroupID, servers.AccessOperator)
		if err != nil || !allowed {
			return errorToolResult("permission denied for destination group")
		}
	}
	res, svcErr := h.deps.Aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
		ServerID:       srv.ID,
		UUID:           playerUUID,
		ServerIDTarget: targetServerID,
		GroupID:        targetGroupID,
	})
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	targetLabel := res.ProxyServerName
	if targetLabel == "" {
		if targetServerID != "" {
			targetLabel = targetServerID
		} else {
			targetLabel = targetGroupID
		}
	}
	return jsonTextResult(map[string]any{
		"transferred":    true,
		"uuid":           playerUUID,
		"sourceServerId": srv.ID,
		"target":         targetLabel,
	})
}

func (h *Handler) toolPrefetchPlugin(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	if ok, res := h.requirePerm(ctx, p, "settings.update"); !ok {
		return res
	}
	packageID := argString(args, "packageId")
	sourceID := argString(args, "sourceId")
	if packageID == "" && sourceID == "" {
		return errorToolResult("packageId or sourceId is required")
	}
	if packageID != "" {
		if plugins.GetPackage(packageID) == nil {
			return errorToolResult("unknown or unavailable plugin package")
		}
		if h.deps.Jobs != nil {
			resType := "plugin"
			resID := packageID
			var createdBy *string
			if p != nil && p.UserID != "" {
				uid := p.UserID
				createdBy = &uid
			}
			row, err := jobs.Enqueue(ctx, h.deps.Jobs, db.JobTypePLUGINPREFETCH, jobs.PluginPrefetchArgs{
				PackageID: packageID,
			}, jobs.DispatchOptions{
				ResourceType: &resType,
				ResourceID:   &resID,
				CreatedBy:    createdBy,
			})
			if err != nil {
				return errorToolResult("failed to queue plugin prefetch job")
			}
			return jsonTextResult(map[string]any{"packageId": packageID, "jobId": row.ID})
		}
		if h.deps.Plugins == nil {
			return errorToolResult("plugins service unavailable")
		}
		rows, svcErr := h.deps.Plugins.PrefetchPackage(ctx, packageID, nil)
		if svcErr != nil {
			return errorToolResult(svcErr.Message)
		}
		return jsonTextResult(map[string]any{"packageId": packageID, "results": rows})
	}
	if h.deps.Plugins == nil {
		return errorToolResult("plugins service unavailable")
	}
	rows, svcErr := h.deps.Plugins.PrefetchCustomSource(ctx, sourceID)
	if svcErr != nil {
		return errorToolResult(svcErr.Message)
	}
	return jsonTextResult(map[string]any{"sourceId": sourceID, "results": rows})
}

func (h *Handler) toolRestoreServerBackup(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult {
	confirmed, _ := args["confirm"].(bool)
	if !confirmed {
		return errorToolResult("restore_server_backup is destructive and requires explicit confirm: true")
	}
	snapshotID := argString(args, "snapshotId")
	if snapshotID == "" {
		return errorToolResult("snapshotId is required")
	}
	srv, errRes, ok := h.loadServerWithACL(ctx, p, argString(args, "serverId"), "servers.execute", db.ServerAccessLevelOPERATOR)
	if !ok {
		return errRes
	}
	if h.deps.Nodes == nil {
		return errorToolResult("nodes service unavailable")
	}

	createSnapshot := true
	if v, exists := args["createSnapshot"].(bool); exists {
		createSnapshot = v
	}
	autoStart := true
	if v, exists := args["autoStart"].(bool); exists {
		autoStart = v
	}

	wasRunning := srv.Status == db.ServerStatusRUNNING || srv.Status == db.ServerStatusSTARTING || srv.Status == db.ServerStatusRESTARTING
	_ = h.deps.Queries.SetSnapshotPending(ctx, db.SetSnapshotPendingParams{ServerID: srv.ID, SnapshotID: snapshotID})

	if wasRunning {
		stopRes := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.StopServer(srv.ID), 90*time.Second, false)
		if stopRes == nil || !stopRes.Success {
			errMsg := "failed to stop server before restore"
			if stopRes != nil && stopRes.Error != "" {
				errMsg = stopRes.Error
			}
			_ = h.deps.Queries.SetSnapshotFailed(ctx, db.SetSnapshotFailedParams{ServerID: srv.ID, SnapshotID: snapshotID, LastError: &errMsg})
			return errorToolResult(errMsg)
		}
		_ = h.deps.Queries.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: db.ServerStatusSTOPPING})
	}

	if createSnapshot {
		tTrue, tFalse := true, false
		snapRes := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
			ServerId:      srv.ID,
			IncludeWorlds: &tTrue,
			IncludeLogs:   &tFalse,
			IncludeCache:  &tFalse,
			Compressed:    &tTrue,
		}), 120*time.Second, false)
		if snapRes == nil || !snapRes.Success {
			errMsg := "pre-restore safety snapshot failed; aborting restore"
			if snapRes != nil && snapRes.Error != "" {
				errMsg = "pre-restore safety snapshot failed: " + snapRes.Error
			}
			_ = h.deps.Queries.SetSnapshotFailedIfNotDeleted(ctx, db.SetSnapshotFailedIfNotDeletedParams{
				ServerID: srv.ID, SnapshotID: snapshotID, LastError: &errMsg,
			})
			return errorToolResult(errMsg)
		}
	}

	restoreRes := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.RestoreSnapshot(&types.RestoreSnapshotRequest{
		ServerId:   srv.ID,
		SnapshotId: snapshotID,
	}), 5*time.Minute, false)
	if restoreRes == nil {
		errMsg := "node unavailable for backup restore"
		_ = h.deps.Queries.SetSnapshotFailedIfNotDeleted(ctx, db.SetSnapshotFailedIfNotDeletedParams{
			ServerID: srv.ID, SnapshotID: snapshotID, LastError: &errMsg,
		})
		return errorToolResult(errMsg)
	}
	if !restoreRes.Success {
		errMsg := restoreRes.Error
		if errMsg == "" {
			errMsg = "failed to restore snapshot"
		}
		_ = h.deps.Queries.SetSnapshotFailedIfNotDeleted(ctx, db.SetSnapshotFailedIfNotDeletedParams{ServerID: srv.ID, SnapshotID: snapshotID, LastError: &errMsg})
		return errorToolResult(errMsg)
	}

	restarted := false
	if wasRunning && autoStart {
		if h.deps.Plugins != nil {
			if err := h.deps.Plugins.SyncBeforeStart(ctx, srv.ID); err != nil {
				applog.With("mcp").Warn("Module sync before start failed", "serverId", srv.ID, "error", err)
			}
		}
		startRes := h.deps.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID,
			controls.StartServerFromConfig(servers.BuildStartConfig(srv)), 90*time.Second, false)
		if startRes != nil && startRes.Success {
			_ = h.deps.Queries.UpdateServerStatusStarting(ctx, srv.ID)
			restarted = true
		}
	}

	now := time.Now()
	meta, _ := json.Marshal(map[string]any{
		"source":     "mcp:restore",
		"wasRunning": wasRunning,
		"autoStart":  autoStart,
		"restarted":  restarted,
	})
	_ = h.deps.Queries.SetSnapshotRestored(ctx, db.SetSnapshotRestoredParams{
		ServerID:   srv.ID,
		SnapshotID: snapshotID,
		RestoredAt: &now,
		Metadata:   meta,
	})
	return jsonTextResult(map[string]any{
		"serverId":   srv.ID,
		"snapshotId": snapshotID,
		"restored":   true,
		"restarted":  restarted,
	})
}
