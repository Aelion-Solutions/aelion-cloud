package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
)

var staticResources = []resourceDefinition{
	{URI: "aelion://health", Name: "Panel Health", Description: "Live panel health, uptime, and connectivity summary", MimeType: "application/json"},
	{URI: "aelion://nodes", Name: "Nodes", Description: "Registered daemon nodes and connection status", MimeType: "application/json"},
	{URI: "aelion://servers", Name: "Servers", Description: "ACL-scoped fleet server inventory", MimeType: "application/json"},
	{URI: "aelion://groups", Name: "Server Groups", Description: "ACL-scoped auto-scaling server groups", MimeType: "application/json"},
	{URI: "aelion://templates", Name: "Templates", Description: "Server templates catalog", MimeType: "application/json"},
	{URI: "aelion://plugins", Name: "Plugins", Description: "Built-in plugin packages and redacted custom plugin sources", MimeType: "application/json"},
	{URI: "aelion://audit/recent", Name: "Recent Audit Logs", Description: "Recent panel security and operations audit log entries", MimeType: "application/json"},
}

func (h *Handler) handleResourcesList(req rpcRequest) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]any{"resources": staticResources},
	}
}

func (h *Handler) handleResourcesRead(ctx context.Context, p *auth.Principal, req rpcRequest) rpcResponse {
	var params struct {
		URI string `json:"uri"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.URI) == "" {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidParams, Message: "resources/read requires a valid uri"},
		}
	}
	uri := strings.TrimSpace(params.URI)
	var toolRes toolCallResult
	switch uri {
	case "aelion://health":
		toolRes = h.toolHealthCheck(ctx, p, map[string]any{})
	case "aelion://nodes":
		toolRes = h.toolListNodes(ctx, p, map[string]any{})
	case "aelion://servers":
		toolRes = h.toolListServers(ctx, p, map[string]any{})
	case "aelion://groups":
		toolRes = h.toolListGroups(ctx, p, map[string]any{})
	case "aelion://templates":
		toolRes = h.toolListTemplates(ctx, p, map[string]any{})
	case "aelion://plugins":
		toolRes = h.toolListPlugins(ctx, p, map[string]any{})
	case "aelion://audit/recent":
		toolRes = h.toolListAuditLogs(ctx, p, map[string]any{"limit": 50})
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidParams, Message: "Unknown resource URI: " + sanitizeLogValue(uri)},
		}
	}
	if toolRes.IsError {
		msg := "Failed to read resource"
		if len(toolRes.Content) > 0 {
			msg = toolRes.Content[0].Text
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInternal, Message: redactSecrets(msg)},
		}
	}
	text := "{}"
	if len(toolRes.Content) > 0 {
		text = toolRes.Content[0].Text
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"contents": []resourceContent{{
				URI:      uri,
				MimeType: "application/json",
				Text:     text,
			}},
		},
	}
}
