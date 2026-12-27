package rpc

import (
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

var scanServerPluginsFn = func(serverID string) ([]server.ScannedPlugin, error) {
	return server.Default.ScanServerPlugins(serverID)
}

func handleScanServerPlugins(ev *services.ControlEvent_ScanServerPlugins, respond respondFn) {
	serverID := ev.ScanServerPlugins.GetServerId()
	plugins, err := scanServerPluginsFn(serverID)
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	if plugins == nil {
		plugins = []server.ScannedPlugin{}
	}
	respond(true, "", map[string]any{
		"serverId": serverID,
		"plugins":  plugins,
	})
}
