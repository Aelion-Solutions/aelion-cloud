package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/audit"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/auth"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/jobs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/project"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/eventbus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/console"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/files"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/health"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/logs"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/metrics"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/roles"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/schedules"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/templates"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
)

// Deps supplies the backend services invoked by MCP tools and resources.
type Deps struct {
	JWTSecret      string
	StrictAuth     bool
	AllowMutations bool
	AllowedOrigins []string

	Queries            *db.Queries
	Redis              *redis.Client
	Roles              *roles.Service
	Audit              *audit.Logger
	Health             *health.Checker
	Nodes              *nodes.Service
	Servers            *servers.Service
	ServersAccess      *servers.AccessService
	Lifecycle          *servers.LifecycleService
	ActionThrottle     *servers.ActionThrottler
	Idempotency        *servers.IdempotencyCache
	Console            *console.Service
	ConsoleCmdLimiter  *servers.ConsoleCommandLimiter
	Bus                *eventbus.Bus
	Groups             *groups.Service
	Templates          *templates.Service
	Files              *files.Service
	Plugins            *plugins.Service
	Logs               *logs.Service
	Jobs               *jobs.Dispatcher
	Aero               *aero.Service
	Metrics            *metrics.Service
	Notifications      *notifications.Service
	Schedules          *schedules.Service
	UpdateChecker      *updater.StatusChecker
	NodeDrainEvacuator nodes.DrainEvacuator
}

type toolEntry struct {
	def      toolDefinition
	mutating bool
	run      func(ctx context.Context, p *auth.Principal, args map[string]any) toolCallResult
}

// Handler serves MCP Streamable HTTP JSON-RPC 2.0 over POST /mcp.
type Handler struct {
	deps  Deps
	tools []toolEntry
	byID  map[string]toolEntry

	powerThrottleMu sync.Mutex
	powerLastAction map[string]time.Time
	nowFn           func() time.Time
}

// NewHandler constructs the /mcp Streamable HTTP handler.
func NewHandler(deps Deps) *Handler {
	if deps.ActionThrottle == nil && deps.Redis != nil {
		deps.ActionThrottle = servers.NewActionThrottler(deps.Redis)
	}
	if deps.Idempotency == nil && deps.Redis != nil {
		deps.Idempotency = servers.NewIdempotencyCache(deps.Redis)
	}
	h := &Handler{
		deps:            deps,
		byID:            make(map[string]toolEntry),
		powerLastAction: make(map[string]time.Time),
	}
	h.registerTools()
	return h
}

func (h *Handler) now() time.Time {
	if h.nowFn != nil {
		return h.nowFn()
	}
	return time.Now()
}

func (h *Handler) allowServerPowerAction(ctx context.Context, serverID string) bool {
	if h.deps.ActionThrottle != nil && h.deps.Redis != nil {
		return h.deps.ActionThrottle.Allow(ctx, serverID)
	}
	h.powerThrottleMu.Lock()
	defer h.powerThrottleMu.Unlock()
	if h.powerLastAction == nil {
		h.powerLastAction = make(map[string]time.Time)
	}
	now := h.now()
	if prev, ok := h.powerLastAction[serverID]; ok && now.Sub(prev) < servers.ActionThrottleWindow {
		return false
	}
	if len(h.powerLastAction) > 256 {
		for id, ts := range h.powerLastAction {
			if now.Sub(ts) >= servers.ActionThrottleWindow {
				delete(h.powerLastAction, id)
			}
		}
	}
	h.powerLastAction[serverID] = now
	return true
}

func (h *Handler) isAllowedOrigin(r *http.Request, rawOrigin string) bool {
	origin := strings.TrimSpace(rawOrigin)
	if origin == "" {
		return true
	}
	if strings.EqualFold(origin, "null") {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	normOrigin := strings.ToLower(parsed.Scheme + "://" + parsed.Host)
	for _, allowed := range h.deps.AllowedOrigins {
		trimmed := strings.TrimSpace(allowed)
		if trimmed == "" || trimmed == "*" {
			continue
		}
		if aURL, aErr := url.Parse(trimmed); aErr == nil && aURL.Host != "" {
			if strings.EqualFold(aURL.Scheme+"://"+aURL.Host, normOrigin) {
				return true
			}
		}
	}
	if reqHost := strings.TrimSpace(r.Host); reqHost != "" && strings.EqualFold(parsed.Host, reqHost) {
		return true
	}
	return false
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeHTTPJSONError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "MCP endpoint accepts POST JSON-RPC requests only")
		return
	}

	if origin := r.Header.Get("Origin"); origin != "" && !h.isAllowedOrigin(r, origin) {
		writeHTTPJSONError(w, http.StatusForbidden, "FORBIDDEN_ORIGIN", "Cross-origin MCP request rejected")
		return
	}

	principal, status, errMsg := h.authenticateRequest(r)
	if status != http.StatusOK {
		errCode := "UNAUTHORIZED"
		switch {
		case status == http.StatusServiceUnavailable:
			errCode = "SERVICE_UNAVAILABLE"
		case status >= http.StatusInternalServerError:
			errCode = "INTERNAL_ERROR"
		}
		writeHTTPJSONError(w, status, errCode, errMsg)
		return
	}

	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		writeHTTPJSONError(w, http.StatusUnsupportedMediaType, "UNSUPPORTED_MEDIA_TYPE", "Content-Type must be application/json")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeHTTPJSONError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "MCP request body exceeds 2 MiB limit")
			return
		}
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: rpcErrParse, Message: "Failed to read request body"}})
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: rpcErrParse, Message: "Invalid JSON payload"}})
		return
	}
	if req.JSONRPC != "2.0" || strings.TrimSpace(req.Method) == "" {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: rpcErrInvalidRequest, Message: "Invalid JSON-RPC 2.0 request"}})
		return
	}

	// MCP notifications (e.g. notifications/initialized) carry no response body.
	if req.Method == "notifications/initialized" || (len(req.ID) == 0 && strings.HasPrefix(req.Method, "notifications/")) {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := h.dispatch(r, principal, req)
	writeRPC(w, resp)
}

func (h *Handler) dispatch(r *http.Request, p *auth.Principal, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return h.handleInitialize(req)
	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}
	case "tools/list":
		return h.handleToolsList(req)
	case "tools/call":
		return h.handleToolsCall(r, p, req)
	case "resources/list":
		return h.handleResourcesList(req)
	case "resources/read":
		return h.handleResourcesRead(r.Context(), p, req)
	case "prompts/list":
		return h.handlePromptsList(req)
	case "prompts/get":
		return h.handlePromptsGet(req)
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrMethodNotFound, Message: "Method not found: " + sanitizeLogValue(req.Method)},
		}
	}
}

func (h *Handler) handleInitialize(req rpcRequest) rpcResponse {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(req.Params) > 0 {
		_ = json.Unmarshal(req.Params, &params)
	}
	version := negotiateProtocolVersion(params.ProtocolVersion)
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result: map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":     map[string]any{},
				"resources": map[string]any{},
				"prompts":   map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "aelion-cloud",
				"version": project.ResolvedVersion(),
			},
		},
	}
}

func (h *Handler) handleToolsList(req rpcRequest) rpcResponse {
	defs := make([]toolDefinition, 0, len(h.tools))
	for _, entry := range h.tools {
		defs = append(defs, entry.def)
	}
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  map[string]any{"tools": defs},
	}
}

func (h *Handler) handleToolsCall(r *http.Request, p *auth.Principal, req rpcRequest) rpcResponse {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrInvalidParams, Message: "tools/call requires a valid tool name"},
		}
	}
	toolName := strings.TrimSpace(params.Name)
	entry, ok := h.byID[toolName]
	if !ok || (entry.mutating && !h.deps.AllowMutations) {
		h.auditToolCall(r, p, toolName, false, "unknown_or_disabled_tool")
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: rpcErrMethodNotFound, Message: "Tool not found or disabled: " + sanitizeLogValue(toolName)},
		}
	}

	args := params.Arguments
	if args == nil {
		args = map[string]any{}
	}
	res := entry.run(r.Context(), p, args)
	outcome := "ok"
	if res.IsError {
		outcome = "error"
	}
	h.auditToolCall(r, p, toolName, !res.IsError, outcome)
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      req.ID,
		Result:  res,
	}
}

func (h *Handler) auditToolCall(r *http.Request, p *auth.Principal, toolName string, success bool, outcome string) {
	if h.deps.Audit == nil || p == nil {
		return
	}
	safeTool := sanitizeLogValue(toolName)
	safeOutcome := sanitizeLogValue(outcome)
	h.deps.Audit.FromRequest(r, p.UserID, sanitizeLogValue(p.Username), "mcp.tool_call", "mcp", safeTool, map[string]any{
		"tool":       safeTool,
		"authMethod": string(p.Method),
		"success":    success,
		"outcome":    safeOutcome,
	})
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func writeHTTPJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"success": false,
		"error": map[string]string{
			"code":    code,
			"message": redactSecrets(message),
		},
	})
}
