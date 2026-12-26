package routes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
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

func (e routeNodeDrainEvacuator) SurgeReplacementForGroupServer(ctx context.Context, srv db.Server) error {
	if e.d.Groups == nil || e.d.Nodes == nil || srv.GroupID == nil || *srv.GroupID == "" {
		return nil
	}
	row, err := e.d.q().GetServerGroupScalerRow(ctx, *srv.GroupID)
	if err != nil {
		return err
	}
	provision, err := e.d.Groups.ResolveGroupServerProvision(ctx, row.TemplateID, string(row.Type), row.ServerConfig)
	if err != nil {
		return err
	}
	var nodeSel *nodessvc.NodeSelectorOptions
	if len(row.NodeSelector) > 0 {
		var parsed nodessvc.NodeSelectorOptions
		if json.Unmarshal(row.NodeSelector, &parsed) == nil {
			nodeSel = &parsed
		}
	}
	targetNodeID, err := e.d.Nodes.Manager().SelectNode(ctx, int(provision.Memory), nodeSel, provision.Cores)
	if err != nil || targetNodeID == "" {
		if err != nil {
			return err
		}
		return errors.New("no eligible healthy node available for replacement surge")
	}
	name := fmt.Sprintf("%s-%s-drain", row.Name, strconv.FormatInt(time.Now().UnixMilli(), 36))
	if _, svcErr := e.d.Groups.CreateGroupManagedServer(ctx, db.ListServerGroupsForScalerRow(row), name, targetNodeID); svcErr != nil {
		return errors.New(svcErr.Message)
	}
	return nil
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
	transferred := 0
	for _, p := range players {
		if targetGroupID != "" {
			if _, err := e.d.Aero.TransferAeroPlayer(ctx, aerosvc.AeroTransferPlayerInput{
				ServerID: srv.ID, UUID: p.UUID, GroupID: targetGroupID,
			}); err == nil {
				transferred++
				continue
			}
		}
		if fallbackLobbyID != "" {
			if _, err := e.d.Aero.TransferAeroPlayer(ctx, aerosvc.AeroTransferPlayerInput{
				ServerID: srv.ID, UUID: p.UUID, GroupID: fallbackLobbyID,
			}); err == nil {
				transferred++
			}
		}
	}
	return transferred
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
