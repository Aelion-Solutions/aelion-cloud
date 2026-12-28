package rpc

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/aero"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/config"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/paths"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/server"
	"github.com/Aelion-Solutions/aelion-cloud/daemon/internal/servermetadata"
	services "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
)

func handleEnsureAeroConfig(ev *services.ControlEvent_EnsureAeroConfig, respond respondFn) {
	req := ev.EnsureAeroConfig
	serverID := strings.TrimSpace(req.GetServerId())
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return
	}
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	token := strings.TrimSpace(req.GetToken())
	if token == "" {
		respond(false, "token is required", nil)
		return
	}

	meta := servermetadata.Load(serverID, 0)
	if !aero.SoftwareSupportsAero(meta.Software) {
		respond(false, "software does not support Aero", nil)
		return
	}

	bind := strings.TrimSpace(req.GetControlBind())
	if bind == "" {
		bind = "127.0.0.1"
	}
	port := int(req.GetControlPort())
	if port <= 0 {
		port = 25580
	}

	cfg := aero.Config{
		PanelURL:         strings.TrimSpace(req.GetPanelUrl()),
		ServerID:         serverID,
		Token:            token,
		PanelInsecureSsl: req.GetPanelInsecureSsl(),
		Control: aero.Control{
			Enabled: req.GetControlEnabled(),
			Bind:    bind,
			Port:    port,
			Token:   strings.TrimSpace(req.GetControlToken()),
		},
	}
	if rawRG := strings.TrimSpace(req.GetReadinessGateJson()); rawRG != "" {
		var rg aero.ReadinessGate
		if err := json.Unmarshal([]byte(rawRG), &rg); err != nil {
			respond(false, "invalid readiness_gate_json: "+err.Error(), nil)
			return
		}
		cfg.ReadinessGate = &rg
	}

	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	written, err := aero.EnsureConfig(serverPath, meta.Software, cfg, strings.TrimSpace(req.GetContentHash()))
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{
		"written":     written,
		"contentHash": aero.HashConfig(cfg),
	})
}

func loadAeroSidecar(rawServerID string, respond respondFn) (aero.Config, bool) {
	serverID := strings.TrimSpace(rawServerID)
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return aero.Config{}, false
	}
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return aero.Config{}, false
	}
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	cfg, err := aero.ReadSidecar(serverPath)
	if err != nil {
		respond(false, "aero sidecar missing: "+err.Error(), nil)
		return aero.Config{}, false
	}
	return cfg, true
}

func loadAeroPlayerTarget(rawServerID, rawPlayerUUID string, respond respondFn) (aero.Config, string, bool) {
	serverID := strings.TrimSpace(rawServerID)
	playerUUID := strings.TrimSpace(rawPlayerUUID)
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return aero.Config{}, "", false
	}
	if playerUUID == "" {
		respond(false, "player_uuid is required", nil)
		return aero.Config{}, "", false
	}
	cfg, ok := loadAeroSidecar(serverID, respond)
	if !ok {
		return aero.Config{}, "", false
	}
	return cfg, playerUUID, true
}

func handleAeroKickPlayer(ev *services.ControlEvent_AeroKickPlayer, respond respondFn) {
	req := ev.AeroKickPlayer
	cfg, playerUUID, ok := loadAeroPlayerTarget(req.GetServerId(), req.GetPlayerUuid(), respond)
	if !ok {
		return
	}
	if err := aero.NotifyKickPlayer(cfg, playerUUID, req.GetMessage()); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{"ok": true})
}

func handleAeroTransferPlayer(ev *services.ControlEvent_AeroTransferPlayer, respond respondFn) {
	req := ev.AeroTransferPlayer
	cfg, playerUUID, ok := loadAeroPlayerTarget(req.GetServerId(), req.GetPlayerUuid(), respond)
	if !ok {
		return
	}
	if err := aero.NotifyTransferPlayer(
		cfg,
		playerUUID,
		req.GetProxyServerName(),
		req.GetTargetServerId(),
		req.GetTargetServerName(),
		req.GetTargetGroupId(),
		req.GetTargetGroupName(),
	); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{"ok": true})
}

// aeroServerTracked reports whether the daemon's process manager currently
// tracks the given server ID. Swappable in tests to simulate a running
// process without spinning up a real JVM.
var aeroServerTracked = func(serverID string) bool {
	if server.Default == nil {
		return false
	}
	_, tracked := server.Default.GetServerStatus(serverID)
	return tracked
}

func handleAeroListPlayers(ev *services.ControlEvent_AeroListPlayers, respond respondFn) {
	req := ev.AeroListPlayers
	serverID := strings.TrimSpace(req.GetServerId())
	if serverID == "" {
		respond(false, "server_id is required", nil)
		return
	}
	if err := paths.ValidateResourceID(serverID); err != nil {
		respond(false, "invalid server_id", nil)
		return
	}
	serverPath := filepath.Join(config.C.Paths.Servers, serverID)
	cfg, err := aero.ReadSidecar(serverPath)
	if err != nil {
		// No sidecar and process not tracked ⇒ no players (orphan / wiped dir).
		// Still fail closed when the process is tracked so we don't claim empty.
		if !aeroServerTracked(serverID) {
			respond(true, "", map[string]any{"players": []map[string]string{}})
			return
		}
		respond(false, "aero sidecar missing: "+err.Error(), nil)
		return
	}
	players, err := aero.NotifyListPlayers(cfg)
	if err != nil {
		respond(false, err.Error(), nil)
		return
	}
	out := make([]map[string]any, 0, len(players))
	for _, p := range players {
		row := map[string]any{
			"uuid": p.UUID,
			"name": p.Name,
		}
		if p.PingMs != nil {
			row["pingMs"] = *p.PingMs
		}
		if p.ProtocolVersion != nil {
			row["protocolVersion"] = *p.ProtocolVersion
		}
		if p.ConnectedAtEpochMs != nil {
			row["connectedAtEpochMs"] = *p.ConnectedAtEpochMs
		}
		out = append(out, row)
	}
	respond(true, "", map[string]any{"players": out})
}

func handleAeroFleetNotify(ev *services.ControlEvent_AeroFleetNotify, respond respondFn) {
	req := ev.AeroFleetNotify
	cfg, ok := loadAeroSidecar(req.GetServerId(), respond)
	if !ok {
		return
	}
	events := make([]aero.FleetNotifyEvent, 0, len(req.GetEvents()))
	for _, e := range req.GetEvents() {
		if e == nil {
			continue
		}
		events = append(events, aero.FleetNotifyEvent{
			ID:        strings.TrimSpace(e.GetId()),
			Name:      strings.TrimSpace(e.GetName()),
			Status:    strings.TrimSpace(e.GetStatus()),
			GroupID:   strings.TrimSpace(e.GetGroupId()),
			GroupName: strings.TrimSpace(e.GetGroupName()),
		})
	}
	if err := aero.NotifyFleetNotify(cfg, events); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{"ok": true})
}

func handleAeroBroadcast(ev *services.ControlEvent_AeroBroadcast, respond respondFn) {
	req := ev.AeroBroadcast
	cfg, ok := loadAeroSidecar(req.GetServerId(), respond)
	if !ok {
		return
	}
	msg := strings.TrimSpace(req.GetMessage())
	if msg == "" {
		respond(false, "message is required", nil)
		return
	}
	bType := strings.TrimSpace(req.GetType())
	if bType == "" {
		bType = "chat"
	}
	payload := aero.BroadcastPayload{
		Type:          bType,
		Message:       msg,
		Subtitle:      strings.TrimSpace(req.GetSubtitle()),
		TargetPlayers: req.GetTargetPlayers(),
	}
	if req.FadeInMs != nil {
		v := req.GetFadeInMs()
		payload.FadeInMs = &v
	}
	if req.StayMs != nil {
		v := req.GetStayMs()
		payload.StayMs = &v
	}
	if req.FadeOutMs != nil {
		v := req.GetFadeOutMs()
		payload.FadeOutMs = &v
	}
	if err := aero.NotifyBroadcast(cfg, payload); err != nil {
		respond(false, err.Error(), nil)
		return
	}
	respond(true, "", map[string]any{"ok": true})
}
