package app

import (
	"context"
	"errors"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/groups"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/plugins"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
)

type pluginInstallerAdapter struct {
	svc *plugins.Service
}

func (a pluginInstallerAdapter) InstallAllOnDaemon(ctx context.Context, serverID string) error {
	if err := a.svc.InstallAllOnDaemon(ctx, serverID); err != nil {
		return errors.New(err.Message)
	}
	return nil
}

type offlinePurgerAdapter struct {
	svc  *groups.Service
	life *groups.NodeLifecycle
}

func (a offlinePurgerAdapter) PurgeOfflineEphemeral(ctx context.Context, connected []string) error {
	_, err := a.svc.PurgeEphemeralGroupServersOnOfflineNodes(ctx, connected, a.life)
	return err
}

type gracefulDrainBridgeAdapter struct {
	aero *aero.Service
}

func (a gracefulDrainBridgeAdapter) PushFleetNotify(ctx context.Context, event servers.FleetNotifyEvent) {
	if a.aero != nil {
		a.aero.PushFleetNotify(ctx, event)
	}
}

func (a gracefulDrainBridgeAdapter) ListPlayers(ctx context.Context, serverID string) ([]servers.GracefulDrainPlayer, error) {
	if a.aero == nil {
		return nil, nil
	}
	players, svcErr := a.aero.ListAeroPlayers(ctx, serverID)
	if svcErr != nil {
		return nil, errors.New(svcErr.Message)
	}
	out := make([]servers.GracefulDrainPlayer, 0, len(players))
	for _, p := range players {
		out = append(out, servers.GracefulDrainPlayer{UUID: p.UUID, Name: p.Name})
	}
	return out, nil
}

func (a gracefulDrainBridgeAdapter) TransferPlayer(ctx context.Context, serverID, playerUUID, targetGroupID string) error {
	if a.aero == nil {
		return nil
	}
	if _, svcErr := a.aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
		ServerID:    serverID,
		UUID:        playerUUID,
		GroupID:     targetGroupID,
		LeaveServer: true,
	}); svcErr != nil {
		return errors.New(svcErr.Message)
	}
	return nil
}

func (a gracefulDrainBridgeAdapter) FindFallbackLobbyGroup(ctx context.Context, ownerID, excludeGroupID string) (string, error) {
	if a.aero == nil {
		return "", nil
	}
	lobby, err := a.aero.FindJoinableLobbyGroupForOwner(ctx, ownerID, excludeGroupID)
	if err != nil || lobby == nil {
		return "", err
	}
	return lobby.GroupID, nil
}

func (a gracefulDrainBridgeAdapter) BroadcastCountdown(ctx context.Context, serverID, broadcastType, message, subtitle string) error {
	if a.aero == nil {
		return errors.New("aero service unavailable")
	}
	fadeIn := int32(250)
	stay := int32(2500)
	fadeOut := int32(500)
	return a.aero.BroadcastViaAeroOnly(ctx, serverID, aero.BroadcastInput{
		Type:      broadcastType,
		Message:   message,
		Subtitle:  subtitle,
		FadeInMs:  &fadeIn,
		StayMs:    &stay,
		FadeOutMs: &fadeOut,
	})
}
