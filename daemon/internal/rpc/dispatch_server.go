package rpc

//UNTESTED: All handlers in this file are thin delegations to global singletons
// (server.Default, provision.Default). Testable after extracting subsystem interfaces.

import (
	"os"
	"path/filepath"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/provision"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

func stripAeroProcessEnv(environment map[string]string) map[string]string {
	_, remaining := aero.ExtractFromEnv(environment)
	return remaining
}

func handleConsoleCommand(ev *services.ControlEvent_ConsoleCommand, respond respondFn) {
	server.Default.SendCommand(ev.ConsoleCommand.GetServerId(), ev.ConsoleCommand.GetCommand())
	respond(true, "", nil)
}

func handleStartServer(ev *services.ControlEvent_StartServer, respond respondFn) {
	cfg := ev.StartServer
	if err := paths.ValidateResourceID(cfg.GetId()); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	unsuppressServerTelemetry(cfg.GetId())
	info := server.Info{
		ID: cfg.GetId(), Name: cfg.GetName(), Port: int(cfg.GetPort()), Memory: int(cfg.GetMemory()),
		JavaPath: cfg.GetJavaPath(), JvmArgs: cfg.GetJvmArgs(), ServerArgs: cfg.GetServerArgs(),
		Environment: stripAeroProcessEnv(cfg.GetEnvironment()), RestartOnCrash: cfg.GetRestartOnCrash(), MaxRestarts: int(cfg.GetMaxRestarts()),
	}
	respond(true, "", map[string]bool{"accepted": true})
	server.Default.EnqueueStart(info)
}

func handleStopServer(ev *services.ControlEvent_StopServer, respond respondFn) {
	sid := ev.StopServer.GetServerId()
	if err := paths.ValidateResourceID(sid); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	respond(true, "", map[string]bool{"accepted": true})
	go func() {
		ok, err := server.Default.StopServer(sid, true)
		if err != nil {
			log.Error("async stop failed", "serverId", sid, "error", err)
			return
		}
		if !ok {
			if _, statErr := os.Stat(filepath.Join(config.C.Paths.Servers, sid)); statErr != nil {
				log.Warn("async stop: server not found on daemon", "serverId", sid)
			}
		}
	}()
}

func handleRestartServer(ev *services.ControlEvent_RestartServer, respond respondFn) {
	sid := ev.RestartServer.GetServerId()
	if err := paths.ValidateResourceID(sid); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	respond(true, "", map[string]bool{"accepted": true})
	go func() {
		ok, err := server.Default.RestartServer(sid)
		if err != nil {
			log.Error("async restart failed", "serverId", sid, "error", err)
			return
		}
		if !ok {
			log.Warn("async restart: server is not running on daemon", "serverId", sid)
		}
	}()
}

func handleKillServer(ev *services.ControlEvent_KillServer, respond respondFn) {
	sid := ev.KillServer.GetServerId()
	if err := paths.ValidateResourceID(sid); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	respond(true, "", map[string]bool{"accepted": true})
	go func() {
		if !server.Default.KillServer(sid) {
			log.Warn("async kill: server is not running on daemon", "serverId", sid)
		}
	}()
}

func handleDeleteServer(ev *services.ControlEvent_DeleteServer, respond respondFn) {
	serverID := ev.DeleteServer.GetServerId()
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	ok, err := server.Default.DeleteServer(serverID, false)
	switch {
	case err != nil:
		respond(false, err.Error(), nil)
	case !ok:
		clearServerTelemetry(serverID)
		respond(false, "server not found on daemon", nil)
	default:
		clearServerTelemetry(serverID)
		respond(true, "", nil)
	}
}

func handleProvisionServer(ev *services.ControlEvent_ProvisionServer, push func(*services.DaemonEvent), respond respondFn) {
	req := ev.ProvisionServer
	if err := paths.ValidateResourceID(req.GetServerId()); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	unsuppressServerTelemetry(req.GetServerId())
	respond(true, "", map[string]bool{"accepted": true})
	go func() {
		result := provision.Default.SetupServer(provision.SetupRequest{
			ServerID: req.GetServerId(), Name: req.GetName(), Software: req.GetSoftware(),
			Version: req.GetVersion(), Memory: int(req.GetMemory()), Port: int(req.GetPort()),
			MaxPlayers: int(req.GetMaxPlayers()), TemplateID: req.GetTemplateId(),
			CustomJarURL: req.GetCustomJarUrl(),
			Environment:  req.GetEnvironment(), ManagementType: req.GetManagementType(),
			ProxyMode:        req.GetProxyMode(),
			ForwardingSecret: req.GetForwardingSecret(),
			LegacyBungee:     req.GetLegacyBungee(),
			JvmArgs:          req.GetJvmArgs(),
			GroupName:        req.GetGroupName(),
		})
		if !result.Success {
			log.Error("async provisioning failed", "serverId", req.GetServerId(), "error", result.Error)
			if push != nil {
				reason := result.Error
				if reason == "" {
					reason = "provisioning failed"
				}
				push(&services.DaemonEvent{
					Event: &services.DaemonEvent_ServerStatusChanged{
						ServerStatusChanged: &cloudv2.ServerStatusEvent{
							ServerId: req.GetServerId(),
							Status:   cloudv2.ServerStatus_SERVER_STATUS_ERROR,
							Reason:   &reason,
						},
					},
				})
			}
			return
		}
		// Do NOT auto-start here: the Panel handles post-provision Aero runtime
		// config, plugin JAR installation, and proxy forwarding in
		// handleProvisionComplete before issuing an explicit StartServer control
		// so the JVM never boots while plugins/configs are mid-write.
	}()
}

func handleCleanupOrphans(ev *services.ControlEvent_CleanupOrphans, respond respondFn) {
	result, err := server.Default.CleanupOrphanServers(ev.CleanupOrphans.GetActiveServerIds(), ev.CleanupOrphans.GetDryRun())
	if err != nil {
		respond(false, err.Error(), nil)
	} else {
		failed := make([]map[string]string, 0, len(result.Failed))
		for _, f := range result.Failed {
			failed = append(failed, map[string]string{"serverId": f.ServerID, "error": f.Error})
		}
		respond(true, "", map[string]any{
			"foundServerIds":   result.Found,
			"removedServerIds": result.Removed,
			"failed":           failed,
		})
	}
}
