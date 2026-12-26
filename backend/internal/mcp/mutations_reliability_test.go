package mcp

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

func TestMCPPowerActionThrottleAndGroupScaleAtomicBounds(t *testing.T) {
	h, adminKey, _, _, _ := newTestMCPHandler(t, true)
	admHdr := http.Header{"X-Api-Key": []string{adminKey}}

	now := time.Date(2026, 12, 26, 7, 0, 0, 0, time.UTC)
	curTime := now
	h.nowFn = func() time.Time { return curTime }

	callTool := func(name string, args map[string]any) toolCallResult {
		rec := postMCP(t, h, admHdr, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		})
		require.Equal(t, http.StatusOK, rec.Code)
		var out struct {
			Result toolCallResult `json:"result"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
		return out.Result
	}

	// First server_power succeeds.
	res1 := callTool("server_power", map[string]any{"serverId": "srv-1", "action": "start"})
	assert.False(t, res1.IsError, "%+v", res1.Content)

	// Immediate second server_power on the same server within ActionThrottleWindow is throttled!
	res2 := callTool("server_power", map[string]any{"serverId": "srv-1", "action": "start"})
	assert.True(t, res2.IsError)
	assert.Contains(t, res2.Content[0].Text, "throttled")

	// After ActionThrottleWindow elapses, server_power is allowed again.
	curTime = now.Add(servers.ActionThrottleWindow + time.Second)
	res3 := callTool("server_power", map[string]any{"serverId": "srv-1", "action": "start"})
	assert.False(t, res3.IsError, "%+v", res3.Content)

	// group_scale uses atomic UpdateScalingBounds and updates requested bounds cleanly.
	resScale := callTool("group_scale", map[string]any{
		"groupId":      "grp-1",
		"minInstances": 2,
		"maxInstances": 6,
		"enabled":      true,
	})
	assert.False(t, resScale.IsError, "%+v", resScale.Content)
}
