// capacity_drain_evacuate.go ports capacity-drain-evacuate.ts.
package groups

import (
	"context"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
)

// DrainEvacuateResult ports DrainEvacuateResult.
type DrainEvacuateResult struct {
	Kind   string
	Count  int
	Mode   string
	Reason string
}

// IsLobbyGroupType ports isLobbyGroupType.
func IsLobbyGroupType(groupType string) bool {
	return groupType == "LOBBY" || groupType == "lobby"
}

// EvacuateOccupiedDrainServer ports evacuateOccupiedDrainServer.
func (s *Service) EvacuateOccupiedDrainServer(ctx context.Context, input struct {
	ServerID, GroupID, GroupType, OwnerID string
	CapacityDrain                         CapacityDrainState
	IsDrainStillActive                    func(context.Context) bool
}) DrainEvacuateResult {
	if _, svcErr := s.aero.InjectAeroConfigOnDaemon(ctx, input.ServerID); svcErr != nil {
		return DrainEvacuateResult{Kind: "passive", Reason: svcErr.Message}
	}
	if input.IsDrainStillActive != nil && !input.IsDrainStillActive(ctx) {
		return DrainEvacuateResult{Kind: "cancelled"}
	}
	players, svcErr := s.aero.ListAeroPlayers(ctx, input.ServerID)
	if svcErr != nil {
		return DrainEvacuateResult{Kind: "passive", Reason: svcErr.Message}
	}
	if len(players) == 0 {
		return DrainEvacuateResult{Kind: "empty"}
	}
	if IsLobbyGroupType(input.GroupType) {
		msg := ResolveCapacityDrainKickMessage(&input.CapacityDrain)
		kicked := 0
		for _, p := range players {
			if input.IsDrainStillActive != nil && !input.IsDrainStillActive(ctx) {
				return DrainEvacuateResult{Kind: "cancelled", Count: kicked}
			}
			if err := s.aero.KickAeroPlayer(ctx, aero.AeroKickPlayerInput{ServerID: input.ServerID, UUID: p.UUID, Message: msg}); err == nil {
				kicked++
			}
		}
		if kicked == 0 {
			return DrainEvacuateResult{Kind: "passive", Reason: "all kicks failed"}
		}
		return DrainEvacuateResult{Kind: "evacuated", Count: kicked, Mode: "kick"}
	}
	if input.OwnerID == "" {
		return DrainEvacuateResult{Kind: "waiting_lobby"}
	}
	lobby, err := s.aero.FindJoinableLobbyGroupForOwner(ctx, input.OwnerID, input.GroupID)
	if err != nil || lobby == nil {
		return DrainEvacuateResult{Kind: "waiting_lobby"}
	}
	transferred := 0
	for _, p := range players {
		if input.IsDrainStillActive != nil && !input.IsDrainStillActive(ctx) {
			return DrainEvacuateResult{Kind: "cancelled", Count: transferred}
		}
		if _, err := s.aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
			ServerID: input.ServerID, UUID: p.UUID, GroupID: lobby.GroupID,
		}); err == nil {
			transferred++
		}
	}
	if transferred == 0 {
		return DrainEvacuateResult{Kind: "passive", Reason: "all transfers failed"}
	}
	return DrainEvacuateResult{Kind: "evacuated", Count: transferred, Mode: "transfer"}
}
