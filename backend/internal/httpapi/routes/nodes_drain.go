package routes

import (
	"context"
	"errors"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	aerosvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	nodessvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	serverssvc "github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type routeNodeDrainEvacuator struct {
	d *Deps
}

// NodeDrainEvacuator returns the cross-domain evacuator used by node drain flows.
func (d *Deps) NodeDrainEvacuator() nodessvc.DrainEvacuator {
	return routeNodeDrainEvacuator{d: d}
}

func (d *Deps) nodeDrainEvacuator() nodessvc.DrainEvacuator {
	return d.NodeDrainEvacuator()
}

func (e routeNodeDrainEvacuator) NotifyNodeServersDraining(ctx context.Context, _ string, srvs []db.Server) {
	if e.d.Aero == nil {
		return
	}
	for _, srv := range srvs {
		e.d.Aero.PushFleetNotify(ctx, serverssvc.FleetNotifyEvent{
			ID:      srv.ID,
			Name:    srv.Name,
			Status:  "draining",
			GroupID: srv.GroupID,
			OwnerID: srv.OwnerID,
		})
	}
}

func (e routeNodeDrainEvacuator) SurgeReplacementForGroupServer(ctx context.Context, srv db.Server) (string, error) {
	if e.d.Groups == nil || srv.GroupID == nil || *srv.GroupID == "" {
		return "", nil
	}
	return e.d.Groups.CreateDrainReplacement(ctx, *srv.GroupID)
}

func (e routeNodeDrainEvacuator) EvacuatePlayers(ctx context.Context, srv db.Server) int {
	if e.d.Aero == nil {
		return 0
	}
	players, svcErr := e.d.Aero.ListAeroPlayers(ctx, srv.ID)
	if svcErr != nil || len(players) == 0 {
		return 0
	}
	targetGroupID := ""
	if srv.GroupID != nil && *srv.GroupID != "" {
		targetGroupID = *srv.GroupID
	}
	fallbackLobbyID := ""
	if srv.OwnerID != nil && *srv.OwnerID != "" {
		if lobby, err := e.d.Aero.FindJoinableLobbyGroupForOwner(ctx, *srv.OwnerID, targetGroupID); err == nil && lobby != nil {
			fallbackLobbyID = lobby.GroupID
		}
	}
	for _, p := range players {
		if targetGroupID != "" {
			if _, err := e.d.Aero.TransferAeroPlayer(ctx, aerosvc.AeroTransferPlayerInput{
				ServerID: srv.ID, UUID: p.UUID, GroupID: targetGroupID, LeaveServer: true,
			}); err == nil {
				continue
			}
		}
		if fallbackLobbyID != "" {
			_, _ = e.d.Aero.TransferAeroPlayer(ctx, aerosvc.AeroTransferPlayerInput{
				ServerID: srv.ID, UUID: p.UUID, GroupID: fallbackLobbyID, LeaveServer: true,
			})
		}
	}
	return len(players)
}

func (e routeNodeDrainEvacuator) DeleteEvacuatedGroupServer(ctx context.Context, srv db.Server) error {
	if e.d.Servers == nil {
		return nil
	}
	if svcErr := e.d.Servers.Delete(ctx, srv.ID, true); svcErr != nil {
		return errors.New(svcErr.Message)
	}
	return nil
}

func (e routeNodeDrainEvacuator) StopStandaloneServer(ctx context.Context, srv db.Server) error {
	if e.d.Lifecycle != nil {
		if _, _, svcErr := e.d.Lifecycle.PerformAction(ctx, srv, serverssvc.ActionStop); svcErr != nil {
			return errors.New(svcErr.Message)
		}
		return nil
	}
	if e.d.Nodes == nil {
		return nil
	}
	res := e.d.Nodes.Manager().RequestNodeControl(ctx, srv.NodeID, controls.StopServer(srv.ID), 15*time.Second, true)
	if res == nil {
		return errors.New("node unavailable to stop standalone server")
	}
	if !res.Success {
		return errors.New(res.Error)
	}
	return nil
}
