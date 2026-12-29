package groups

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/aero"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	defaultRolloutMaxSurge        = 1
	defaultRolloutDrainStrategy   = "transfer"
	defaultRolloutDrainTimeoutSec = 300
	rolloutEvacuateInterval       = 15 * time.Second
	surgeReadinessTimeoutGrace    = 30 * time.Second
)

func (s *Service) getServerReadiness(ctx context.Context, serverID string) (aero.ReadinessSnapshot, bool) {
	if s == nil || serverID == "" {
		return aero.ReadinessSnapshot{}, false
	}
	if s.readinessLookup != nil {
		return s.readinessLookup(ctx, serverID)
	}
	if s.aero == nil {
		return aero.ReadinessSnapshot{}, false
	}
	return s.aero.GetServerReadiness(ctx, serverID)
}

func effectiveRolloutDrainStrategy(rollout GroupTemplateRolloutActive) string {
	switch strings.ToLower(strings.TrimSpace(rollout.DrainStrategy)) {
	case "passive":
		return "passive"
	default:
		return defaultRolloutDrainStrategy
	}
}

func effectiveRolloutDrainTimeout(rollout GroupTemplateRolloutActive) time.Duration {
	if rollout.DrainTimeoutSeconds > 0 {
		return time.Duration(rollout.DrainTimeoutSeconds) * time.Second
	}
	return defaultRolloutDrainTimeoutSec * time.Second
}

func effectiveRolloutMaxSurge(rollout GroupTemplateRolloutActive) int {
	if rollout.MaxSurge > 0 {
		return rollout.MaxSurge
	}
	return defaultRolloutMaxSurge
}

func (s *Service) updateActiveRolloutState(ctx context.Context, groupID string, rollout GroupTemplateRolloutActive) error {
	var updateErr error
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if err != nil {
			updateErr = err
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if deploy.Rollout == nil || deploy.Rollout.Mode != rollout.Mode {
			return
		}
		cp := rollout
		deploy.Rollout = &cp
		updateErr = s.q.UpdateServerGroupTemplateDeploy(ctx, db.UpdateServerGroupTemplateDeployParams{
			ID: groupID, TemplateDeploy: marshalTemplateDeploy(deploy),
		})
	})
	return updateErr
}

func (s *Service) notifyServerDraining(ctx context.Context, serverID, serverName, groupID string, ownerID *string) {
	if s.aero == nil {
		return
	}
	gid := groupID
	s.aero.PushFleetNotify(ctx, servers.FleetNotifyEvent{
		ID:      serverID,
		Name:    serverName,
		Status:  "draining",
		GroupID: &gid,
		OwnerID: ownerID,
	})
}

func (s *Service) evacuateRolloutServerPlayers(ctx context.Context, serverID, groupID, groupType, ownerID string) int {
	if s.aero == nil {
		return 0
	}
	players, svcErr := s.aero.ListAeroPlayers(ctx, serverID)
	if svcErr != nil || len(players) == 0 {
		return 0
	}
	var fallbackLobbyGroupID string
	if !IsLobbyGroupType(groupType) && ownerID != "" {
		if lobby, err := s.aero.FindJoinableLobbyGroupForOwner(ctx, ownerID, groupID); err == nil && lobby != nil {
			fallbackLobbyGroupID = lobby.GroupID
		}
	}
	transferred := 0
	for _, p := range players {
		if _, err := s.aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
			ServerID: serverID, UUID: p.UUID, GroupID: groupID,
		}); err == nil {
			transferred++
			continue
		}
		if fallbackLobbyGroupID != "" {
			if _, err := s.aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
				ServerID: serverID, UUID: p.UUID, GroupID: fallbackLobbyGroupID,
			}); err == nil {
				transferred++
			}
		}
	}
	return transferred
}

func partitionRolloutServers(autoscale []db.ListGroupServersForScalerRow, target GroupTemplateRolloutTarget) (stale, fresh []db.ListGroupServersForScalerRow) {
	for _, srv := range autoscale {
		rec := GroupServerRolloutRecord{
			ID:               srv.ID,
			TemplateID:       srv.TemplateID,
			TemplateRevision: srv.TemplateRevision,
			Status:           srv.Status,
			CurrentPlayers:   srv.CurrentPlayers,
			ManagementType:   srv.ManagementType,
		}
		if IsServerStale(rec, target) {
			stale = append(stale, srv)
		} else {
			fresh = append(fresh, srv)
		}
	}
	return stale, fresh
}

func findScalerServerByID(rows []db.ListGroupServersForScalerRow, id string) *db.ListGroupServersForScalerRow {
	if id == "" {
		return nil
	}
	for i := range rows {
		if rows[i].ID == id {
			cp := rows[i]
			return &cp
		}
	}
	return nil
}

// handleGradualRollout executes the Surge -> Drain -> Replace state machine
// for an active gradual template rollout until all stale GROUP servers are replaced.
func (a *AutoScaler) handleGradualRollout(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	autoscale []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	target := GroupTemplateRolloutTarget{
		TemplateID: rollout.TargetTemplateID,
		Revision:   rollout.TargetRevision,
	}
	stale, fresh := partitionRolloutServers(autoscale, target)
	if len(stale) == 0 {
		a.completeGradualRollout(ctx, group, scaling, target)
		return
	}

	if rollout.DrainingServerID != "" {
		if draining := findScalerServerByID(stale, rollout.DrainingServerID); draining != nil {
			a.advanceGradualRolloutDrain(ctx, group, scaling, rollout, *draining, runtimeMap)
			return
		}
		rollout.DrainingServerID = ""
		rollout.DrainingStartedAt = ""
		_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	}

	if rollout.SurgeServerID != "" {
		if handled := a.checkGradualRolloutSurge(ctx, group, scaling, rollout, stale, fresh, runtimeMap); handled {
			return
		}
		rollout.SurgeServerID = ""
		_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	}

	a.surgeGradualRolloutReplacement(ctx, group, scaling, rollout, len(stale))
}

func (a *AutoScaler) completeGradualRollout(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	target GroupTemplateRolloutTarget,
) {
	if err := a.svc.CompleteRollout(ctx, group.ID, target); err != nil {
		a.svc.log.Warn("Failed to complete gradual template rollout",
			"source", "groups", "groupId", group.ID, "error", err)
		return
	}
	if group.Status == db.GroupStatusSCALING || group.Status == db.GroupStatusERROR {
		_ = a.svc.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{
			ID:     group.ID,
			Status: resolveStatusForScaling(scaling.Enabled),
		})
	}
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:      a.now().UTC().Format(time.RFC3339),
		Action:  "hold",
		Message: fmt.Sprintf("Gradual template rollout complete (revision %d)", target.Revision),
	})
}

func (a *AutoScaler) recordSurgeReadinessWait(serverID string, now time.Time) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.surgeReadinessWaitSince == nil {
		a.surgeReadinessWaitSince = map[string]time.Time{}
	}
	if len(a.surgeReadinessWaitSince) > transitionalPruneThreshold {
		for id, since := range a.surgeReadinessWaitSince {
			if now.Sub(since) > transitionalStaleEntryAge {
				delete(a.surgeReadinessWaitSince, id)
			}
		}
	}
	since, ok := a.surgeReadinessWaitSince[serverID]
	if !ok {
		a.surgeReadinessWaitSince[serverID] = now
		return 0
	}
	return now.Sub(since)
}

func (a *AutoScaler) clearSurgeReadinessWait(serverID string) {
	a.mu.Lock()
	delete(a.surgeReadinessWaitSince, serverID)
	a.mu.Unlock()
}

func (a *AutoScaler) failGradualRolloutSurge(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	surgeSrv db.ListGroupServersForScalerRow,
	freshCount, totalCount int,
	failureDetail string,
) {
	if a.svc.servers != nil {
		// Keep the surge server on record until it is gone, or it counts as an
		// updated member.
		if delErr := a.svc.servers.Delete(ctx, surgeSrv.ID, true); delErr != nil {
			a.svc.log.Warn("Could not remove a failed rollout server, retrying",
				"source", "groups", "groupId", group.ID, "serverId", surgeSrv.ID, "error", delErr.Message)
			return
		}
	}
	a.clearSurgeReadinessWait(surgeSrv.ID)
	rollout.SurgeServerID = ""
	rollout.ConsecutiveSurgeFailures++
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)

	tripped, maxHeals, window := a.checkAndRecordHealAttempt(group.ID, scaling, a.now())
	if rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures || tripped {
		a.openHealCircuit(ctx, group.ID, scaling, maxHeals, window, freshCount)
		return
	}
	a.recordCapacityError(ctx, group.ID, scaling,
		fmt.Sprintf("Gradual rollout replacement server %s %s (%d/%d consecutive failures)",
			surgeSrv.Name, failureDetail, rollout.ConsecutiveSurgeFailures, maxConsecutiveCreateFailures),
		freshCount, totalCount)
}

func (a *AutoScaler) checkGradualRolloutSurge(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	stale, fresh []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) bool {
	surgeSrv := findScalerServerByID(fresh, rollout.SurgeServerID)
	if surgeSrv == nil {
		return false
	}

	gateCfg := servers.ParseReadinessGateFromServerConfig(group.ServerConfig)
	gateEnabled := gateCfg != nil && gateCfg.Enabled
	readiness, hasReadiness := a.svc.getServerReadiness(ctx, surgeSrv.ID)

	// Hard-fail immediately if Aero reports FAILED readiness, protecting running
	// stale servers without waiting for the full boot timeout.
	if hasReadiness && readiness.State == servers.ReadinessStateFailed {
		detail := "failed readiness gate"
		if readiness.Reason != "" {
			detail = "failed readiness gate: " + readiness.Reason
		}
		a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), len(stale)+len(fresh), detail)
		return true
	}

	if surgeSrv.Status == db.ServerStatusCRASHED || surgeSrv.Status == db.ServerStatusERROR {
		a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), len(stale)+len(fresh),
			fmt.Sprintf("entered %s", surgeSrv.Status))
		return true
	}

	live := livestatus.ComputeWithRuntime(surgeSrv.ID, surgeSrv.NodeID, string(surgeSrv.Status), runtimeMap.RuntimeFor(surgeSrv.NodeID))
	if live == types.ServerStatus_SERVER_STATUS_RUNNING {
		waitingForReadiness := (gateEnabled && (!hasReadiness || readiness.State != servers.ReadinessStateReady)) ||
			(!gateEnabled && hasReadiness && readiness.State == servers.ReadinessStatePending)
		if waitingForReadiness {
			timeout := time.Duration(gateCfg.EffectiveTimeoutSeconds())*time.Second + surgeReadinessTimeoutGrace
			if elapsed := a.recordSurgeReadinessWait(surgeSrv.ID, a.now()); elapsed >= timeout {
				a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), len(stale)+len(fresh),
					fmt.Sprintf("timed out waiting for readiness gate after %s", elapsed.Round(time.Second)))
			}
			return true
		}

		a.clearSurgeReadinessWait(surgeSrv.ID)
		a.mu.Lock()
		delete(a.consecutiveCreateFailures, group.ID)
		a.mu.Unlock()
		rollout.ConsecutiveSurgeFailures = 0
		a.startDrainingStaleRolloutServer(ctx, group, scaling, rollout, stale[0], runtimeMap)
		return true
	}
	// Surge replacement is still PROVISIONING / STARTING; wait for it to reach RUNNING.
	return true
}

func (a *AutoScaler) surgeGradualRolloutReplacement(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleCount int,
) {
	_ = effectiveRolloutMaxSurge(rollout) // single replacement surged per step (maxSurge=1)
	a.mu.Lock()
	failures := a.consecutiveCreateFailures[group.ID]
	a.mu.Unlock()
	if failures >= maxConsecutiveCreateFailures || rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures {
		maxHeals, window := effectiveHealCircuitConfig(scaling)
		a.openHealCircuit(ctx, group.ID, scaling, maxHeals, window, 0)
		return
	}

	provision, err := a.svc.ResolveGroupServerProvision(ctx, rollout.TargetTemplateID, string(group.Type), group.ServerConfig)
	if err != nil {
		a.recordCapacityError(ctx, group.ID, scaling, "Gradual rollout provision resolution failed: "+err.Error(), 0, staleCount)
		return
	}
	nodeID, err := a.svc.nodes.SelectNode(ctx, int(provision.Memory), nodeSelectorFromBytes(group.NodeSelector), provision.Cores)
	if err != nil || nodeID == "" {
		msg := "Gradual rollout waiting: no eligible node for surge replacement"
		if err != nil {
			msg = "Gradual rollout node selection failed: " + err.Error()
		}
		a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
			At:      a.now().UTC().Format(time.RFC3339),
			Action:  "warning",
			Message: msg,
		})
		return
	}

	if group.Status != db.GroupStatusPAUSED {
		_ = a.svc.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: group.ID, Status: db.GroupStatusSCALING})
	}
	name := fmt.Sprintf("%s-%s-rollout", group.Name, strconv.FormatInt(a.now().UnixMilli(), 36))
	created, createErr := a.svc.CreateGroupManagedServer(ctx, group, name, nodeID)
	if createErr != nil {
		a.recordCreateFailure(ctx, group.ID, scaling, 0, staleCount, createErr)
		return
	}

	rollout.SurgeServerID = created.ID
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:      a.now().UTC().Format(time.RFC3339),
		Action:  "scale_up",
		Message: fmt.Sprintf("Gradual rollout: surging replacement %s (revision %d)", created.Name, rollout.TargetRevision),
	})
}

func (a *AutoScaler) startDrainingStaleRolloutServer(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleSrv db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	rollout.SurgeServerID = ""
	rollout.DrainingServerID = staleSrv.ID
	rollout.DrainingStartedAt = a.now().UTC().Format(time.RFC3339)
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	a.svc.notifyServerDraining(ctx, staleSrv.ID, staleSrv.Name, group.ID, group.OwnerID)
	a.advanceGradualRolloutDrain(ctx, group, scaling, rollout, staleSrv, runtimeMap)
}

func (a *AutoScaler) advanceGradualRolloutDrain(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleSrv db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	timeout := effectiveRolloutDrainTimeout(rollout)
	timedOut := false
	if startedAt, err := time.Parse(time.RFC3339, rollout.DrainingStartedAt); err == nil {
		timedOut = a.now().Sub(startedAt) >= timeout
	}

	if staleSrv.CurrentPlayers > 0 && !timedOut {
		if effectiveRolloutDrainStrategy(rollout) == "transfer" {
			a.mu.Lock()
			lastEvac := a.lastEvacuateAt[group.ID]
			a.mu.Unlock()
			if a.now().Sub(lastEvac) >= rolloutEvacuateInterval {
				ownerID := ""
				if group.OwnerID != nil {
					ownerID = *group.OwnerID
				}
				transferred := a.svc.evacuateRolloutServerPlayers(ctx, staleSrv.ID, group.ID, string(group.Type), ownerID)
				a.mu.Lock()
				a.lastEvacuateAt[group.ID] = a.now()
				a.mu.Unlock()
				if transferred > 0 {
					a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
						At:      a.now().UTC().Format(time.RFC3339),
						Action:  "hold",
						Message: fmt.Sprintf("Gradual rollout: transferred %d player(s) from %s", transferred, staleSrv.Name),
					})
				}
			}
		}
		return
	}

	// Empty or drain timeout expired: gracefully stop first if still live, then delete.
	if !timedOut && staleSrv.NodeID != "" && !livestatus.IsServerLiveStopped(staleSrv.ID, staleSrv.NodeID, string(staleSrv.Status), runtimeMap) {
		if staleSrv.Status == db.ServerStatusSTOPPING {
			return
		}
		_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: staleSrv.ID, Status: db.ServerStatusSTOPPING})
		res := a.svc.nodes.RequestNodeControl(ctx, staleSrv.NodeID, controls.StopServer(staleSrv.ID), 15*time.Second, true)
		if res == nil || !res.Success {
			a.svc.log.Warn("Gradual rollout stop RPC failed, reverting server status",
				"source", "groups", "groupId", group.ID, "serverId", staleSrv.ID, "previousStatus", staleSrv.Status)
			_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: staleSrv.ID, Status: staleSrv.Status})
		}
		return
	}

	if err := a.svc.servers.Delete(ctx, staleSrv.ID, true); err != nil {
		a.svc.log.Warn("Gradual rollout failed to delete drained server",
			"source", "groups", "groupId", group.ID, "serverId", staleSrv.ID, "error", err)
		return
	}

	rollout.DrainingServerID = ""
	rollout.DrainingStartedAt = ""
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:      a.now().UTC().Format(time.RFC3339),
		Action:  "scale_down",
		Message: fmt.Sprintf("Gradual rollout: replaced stale server %s", staleSrv.Name),
	})
}
