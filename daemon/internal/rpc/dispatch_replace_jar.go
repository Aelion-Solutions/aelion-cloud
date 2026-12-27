package rpc

import (
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func handleReplaceServerJar(ev *services.ControlEvent_ReplaceServerJar, respond respondFn) {
	req := ev.ReplaceServerJar
	if req.GetServerId() == "" {
		respond(false, "server_id is required", nil)
		return
	}
	if err := paths.ValidateResourceID(req.GetServerId()); err != nil {
		respond(false, "invalid server_id", nil)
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
