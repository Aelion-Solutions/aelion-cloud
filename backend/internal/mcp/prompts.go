package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
)

var staticPrompts = []promptDefinition{
	{
		Name:        "diagnose-server",
		Description: "Inspect a Minecraft/proxy server's status, console logs, and node health to identify issues",
		Arguments: []promptArgument{
			{Name: "serverId", Description: "Target server ID", Required: true},
		},
	},
	{
		Name:        "fleet-overview",
		Description: "Summarize panel health, connected nodes, active servers, and scaling groups",
	},
	{
		Name:        "audit-review",
		Description: "Review recent panel audit logs for operational or security anomalies",
		Arguments: []promptArgument{
			{Name: "action", Description: "Optional action filter (e.g. access_violation, command)", Required: false},
		},
	},
	{
		Name:        "backup-readiness",
		Description: "Verify a server's backup history and runtime state before maintenance or upgrades",
		Arguments: []promptArgument{
			{Name: "serverId", Description: "Target server ID", Required: true},
		},
	},
}

func (h *Handler) handlePromptsList(req rpcRequest) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]any{"prompts": staticPrompts},
	}
}

func (h *Handler) handlePromptsGet(req rpcRequest) rpcResponse {
	var params struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidParams, Message: "prompts/get requires a prompt name"},
		}
	}
	name := strings.TrimSpace(params.Name)
	var description, promptText string

	switch name {
	case "diagnose-server":
		serverID := strings.TrimSpace(params.Arguments["serverId"])
		if serverID == "" {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: rpcErrInvalidParams, Message: "serverId argument is required"}}
		}
		description = "Diagnose server " + sanitizeLogValue(serverID)
		promptText = fmt.Sprintf("Inspect server %q by calling get_server, get_server_logs, and get_node for its host node. Summarize status, errors, and concrete next steps.", sanitizeLogValue(serverID))
	case "fleet-overview":
		description = "Fleet health and inventory summary"
		promptText = "Call health_check, list_nodes, list_servers, and list_groups. Summarize overall fleet health, offline nodes, and any servers in error or stopped states."
	case "audit-review":
		action := strings.TrimSpace(params.Arguments["action"])
		description = "Security and operations audit log review"
		if action != "" {
			promptText = fmt.Sprintf("Call list_audit_logs with action=%q and summarize notable events, actors, and anomalies.", sanitizeLogValue(action))
		} else {
			promptText = "Call list_audit_logs and summarize recent administrative actions, failed access attempts, and anomalies."
		}
	case "backup-readiness":
		serverID := strings.TrimSpace(params.Arguments["serverId"])
		if serverID == "" {
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: rpcErrInvalidParams, Message: "serverId argument is required"}}
		}
		description = "Backup readiness check for " + sanitizeLogValue(serverID)
		promptText = fmt.Sprintf("Call get_server and list_server_backups for server %q. Report latest backup age, size, and whether a fresh backup is recommended before maintenance.", sanitizeLogValue(serverID))
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidParams, Message: "Unknown prompt: " + sanitizeLogValue(name)},
		}
	}

	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"description": description,
			"messages": []promptMessage{{
				Role:    "user",
				Content: contentBlock{Type: "text", Text: promptText},
			}},
		},
	}
}
