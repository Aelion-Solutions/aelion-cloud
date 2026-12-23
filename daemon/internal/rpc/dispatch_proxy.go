package rpc

import (
	"path/filepath"

	services "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/services"
	cloudv2 "github.com/Aelion-Solutions/aelion-cloud/daemon/gen/go/aelion/cloud/v2/types"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/profile"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
)

func convertProxyBackendEntries(backends []*cloudv2.ProxyBackend) []profile.BackendEntry {
	entries := make([]profile.BackendEntry, 0, len(backends))
	for _, b := range backends {
		if b == nil {
			entries = append(entries, profile.BackendEntry{})
			continue
		}
		entries = append(entries, profile.BackendEntry{
			Name:               b.GetName(),
			Address:            b.GetAddress(),
			Role:               b.GetRole(),
			GroupID:            b.GetGroupId(),
			PlayerDistribution: b.GetPlayerDistribution(),
			MaxPlayers:         b.GetMaxPlayers(),
			CurrentPlayers:     b.GetCurrentPlayers(),
			Joinable:           b.GetJoinable(),
			HasJoinable:        b.Joinable != nil,
		})
	}
	return entries
}

func ensureProxyServerReady(
	prof *profile.Profile,
	meta servermetadata.Record,
	serverPath string,
) error {
	if meta.Port > 0 {
		if err := prof.EnsureProxyListenPort(serverPath, meta.Port); err != nil {
			return err
		}
	}
	if meta.Software == cloudv2.ServerSoftware_SERVER_SOFTWARE_VELOCITY {
		if _, err := profile.EnsureVelocityModernForwarding(serverPath); err != nil {
			return err
		}
	}
	if meta.Software == cloudv2.ServerSoftware_SERVER_SOFTWARE_BUNGEECORD {
		if err := profile.EnsureBungeeProxySettings(serverPath, meta.Port, meta.MaxPlayers); err != nil {
			return err
		}
	}
	return nil
}

func proxyProcessActive(serverID string) bool {
	status, ok := server.Default.GetServerStatus(serverID)
	if !ok {
		return false
	}
	switch status {
	case cloudv2.ServerStatus_SERVER_STATUS_RUNNING,
		cloudv2.ServerStatus_SERVER_STATUS_STARTING,
		cloudv2.ServerStatus_SERVER_STATUS_RESTARTING:
		return true
	default:
		return false
	}
}

// tryAeroHotApply notifies the local Aero control API with the live backend registry.
// On-disk proxy server maps stay empty; Aero is the source of truth while the process runs.
// Returns true when the live apply succeeded.
func tryAeroHotApply(serverPath string, entries []profile.BackendEntry) bool {
	cfg, err := aero.ReadSidecar(serverPath)
	if err != nil {
		log.Debug("aero sidecar missing; skip hot-apply", "error", err)
		return false
	}
	if !cfg.Control.Enabled || cfg.Control.Token == "" {
		return false
	}
	payload := aero.EntriesToPayload(entries)
	if err := aero.NotifyBackends(cfg, payload); err != nil {
		log.Info("aero hot-apply backends failed", "error", err)
		return false
	}
	log.Info("aero hot-apply backends succeeded", "count", len(payload))
	return true
}

func handleUpdateProxyBackends(ev *services.ControlEvent_UpdateProxyBackends, respond respondFn) {
	req := ev.UpdateProxyBackends
	serverID := req.GetServerId()
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return
	}

	meta := servermetadata.Load(serverID, 0)
	prof := profile.ForSoftware(meta.Software)
	if prof.Kind != profile.KindProxy {
		respond(false, "server is not proxy software", nil)
		return
	}

	entries := convertProxyBackendEntries(req.GetBackends())
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	if err := ensureProxyServerReady(prof, meta, serverPath); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	// Clears on-disk servers maps (Aero owns live registry). Velocity also runs
	// surgical property hygiene; missing/unparseable velocity.toml is an error.
	if err := prof.ApplyBackendRegistry(serverPath, entries); err != nil {
		respond(false, err.Error(), nil)
		return
	}

	payload := map[string]any{
		"count": len(entries),
	}
	// When the proxy process is active, the live registry must be updated through
	// Aero. A failed hot-apply leaves the proxy with stale/empty backends, so the
	// control response must fail to trigger a retry/resync from the panel.
	if proxyProcessActive(serverID) {
		aeroApplied := tryAeroHotApply(serverPath, entries)
		payload["aeroApplied"] = aeroApplied
		if !aeroApplied {
			respond(false, "failed to apply backends to running proxy", payload)
			return
		}
	}

	respond(true, "", payload)
}
