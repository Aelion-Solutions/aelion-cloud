// Package mcp implements an opt-in Model Context Protocol (MCP) Streamable HTTP
// endpoint mounted at /mcp only when MCP_ENABLED=true.
package mcp

import (
	"encoding/json"
	"regexp"
	"strings"
)

const (
	// MaxRequestBodyBytes bounds incoming JSON-RPC payloads to 2 MiB.
	MaxRequestBodyBytes int64 = 2 << 20

	// maxToolResponseBytes caps serialized JSON text returned by MCP tools to 256 KiB.
	maxToolResponseBytes = 256 * 1024

	ProtocolVersionLatest = "2025-03-26"
	ProtocolVersionCompat = "2024-11-05"

	rpcErrParse          = -32700
	rpcErrInvalidRequest = -32600
	rpcErrMethodNotFound = -32601
	rpcErrInvalidParams  = -32602
	rpcErrInternal       = -32603
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolCallResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type resourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description"`
	MimeType    string `json:"mimeType"`
}

type resourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type promptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
}

type promptDefinition struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Arguments   []promptArgument `json:"arguments,omitempty"`
}

type promptMessage struct {
	Role    string       `json:"role"`
	Content contentBlock `json:"content"`
}

var (
	secretBearerRE   = regexp.MustCompile(`(?i)\b(bearer|token)\s+[A-Za-z0-9._\-+/=]{8,}`)
	secretAPIKeyRE   = regexp.MustCompile(`aelion_[A-Za-z0-9]{8,}`)
	secretURLCredsRE = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)([^/\s@:]+):([^/\s@]+)@`)
)

// sanitizeLogValue strips CR/LF control characters before logging or auditing
// to prevent log injection.
func sanitizeLogValue(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", "")
}

// redactSecrets removes accidental bearer tokens, API keys, or URL credentials
// from error strings returned to MCP clients.
func redactSecrets(msg string) string {
	out := secretBearerRE.ReplaceAllString(msg, "$1 [redacted]")
	out = secretAPIKeyRE.ReplaceAllString(out, "aelion_[redacted]")
	out = secretURLCredsRE.ReplaceAllString(out, "$1[redacted]@")
	return out
}

func negotiateProtocolVersion(requested string) string {
	switch strings.TrimSpace(requested) {
	case ProtocolVersionCompat:
		return ProtocolVersionCompat
	case ProtocolVersionLatest, "":
		return ProtocolVersionLatest
	default:
		return ProtocolVersionLatest
	}
}

func jsonTextResult(v any) toolCallResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return errorToolResult("failed to encode tool response")
	}
	if len(b) > maxToolResponseBytes {
		previewLen := maxToolResponseBytes - 1024
		if previewLen < 0 {
			previewLen = 0
		}
		truncated, _ := json.MarshalIndent(map[string]any{
			"truncated":     true,
			"maxBytes":      maxToolResponseBytes,
			"originalBytes": len(b),
			"preview":       string(b[:previewLen]),
		}, "", "  ")
		b = truncated
	}
	return toolCallResult{
		Content: []contentBlock{{Type: "text", Text: string(b)}},
	}
}

func errorToolResult(msg string) toolCallResult {
	return toolCallResult{
		Content: []contentBlock{{Type: "text", Text: redactSecrets(msg)}},
		IsError: true,
	}
}
