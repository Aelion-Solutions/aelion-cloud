package rpc

import (
	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
)

func handleReplaceServerJar(ev *services.ControlEvent_ReplaceServerJar, respond respondFn) {
	req := ev.ReplaceServerJar
	if req.GetServerId() == "" {
		respond(false, "server_id is required", nil)
		return
	}

	result := provision.Default.ReplaceServerJar(provision.SetupRequest{
		ServerID:     req.GetServerId(),
		Software:     req.GetSoftware(),
		Version:      req.GetVersion(),
		CustomJarURL: req.GetCustomJarUrl(),
	})
	if !result.Success {
		respond(false, result.Error, nil)
		return
	}
	respond(true, "", map[string]any{
		"serverId": req.GetServerId(),
		"version":  req.GetVersion(),
	})
}
