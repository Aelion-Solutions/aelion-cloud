package rpc

import (
	"path/filepath"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func handleEnsureVelocityForwarding(ev *services.ControlEvent_EnsureVelocityForwarding, respond respondFn) {
	req := ev.EnsureVelocityForwarding
	serverID := req.GetServerId()
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return
	}
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	meta := servermetadata.Load(serverID, 0)
	if meta.Software != cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		respond(false, "server is not Velocity", nil)
		return
	}
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	unlock := acquireProxyConfigLock(serverID)
	secret, err := profile.EnsureVelocityModernForwarding(serverPath)
	unlock()
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{"secret": secret})
}

func handleConfigureBackendProxyMode(ev *services.ControlEvent_ConfigureBackendProxyMode, respond respondFn) {
	req := ev.ConfigureBackendProxyMode
	serverID := req.GetServerId()
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return
	}
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	secret := strings.TrimSpace(req.GetForwardingSecret())
	if req.GetEnabled() {
		if secret != "" {
			if err := profile.ApplyPaperVelocitySupport(
				serverPath,
				secret,
				true,
				req.GetVelocityOnlineMode(),
			); err != nil {
				respond(false, err.Error(), nil)
				return
			}
		} else {
			// Legacy BungeeCord forwarding (no Velocity secret).
			if err := profile.ApplySpigotBungeeCord(serverPath, true); err != nil {
				respond(false, err.Error(), nil)
				return
			}
		}
	} else {
		if err := profile.ApplyPaperVelocitySupport(serverPath, secret, false, false); err != nil {
			respond(false, err.Error(), nil)
			return
		}
		if err := profile.ApplySpigotBungeeCord(serverPath, false); err != nil {
			respond(false, err.Error(), nil)
			return
		}
	}
	respond(true, "", map[string]any{
		"serverId": serverID,
		"enabled":  req.GetEnabled(),
	})
}
