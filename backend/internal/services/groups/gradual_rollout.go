package groups

import (
	"context"
	"errors"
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
	// rolloutPlayerSwitchWait limits how long a full rollout waits for moved players to
	// leave a server.
	rolloutPlayerSwitchWait = 5 * time.Second
	// rolloutStopGrace is the time a server gets to stop once emptying it took too long.
	rolloutStopGrace = time.Minute
	// surgeStartTimeout limits how long a replacement may take from its creation to
	// a finished start.
	surgeStartTimeout = stuckStartingWithProcessThreshold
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

// isSameRollout reports whether active is still the rollout that a worker started
// with, and not a cancelled or newer one.
func isSameRollout(active, started *GroupTemplateRolloutActive) bool {
	return active != nil && started != nil && active.Mode == started.Mode && active.StartedAt == started.StartedAt
}

// isRolloutStillActive re-reads the group, so a cancel takes effect between steps.
func (s *Service) isRolloutStillActive(ctx context.Context, groupID string, rollout *GroupTemplateRolloutActive) bool {
	row, err := s.q.GetServerGroupByID(ctx, groupID)
	return err == nil && isSameRollout(ParseTemplateDeploy(row.TemplateDeploy).Rollout, rollout)
}

var errNoNodeForRefill = errors.New("no node has room")

var errRolloutNotActive = errors.New("the rollout is no longer active")

func (s *Service) updateActiveRolloutState(ctx context.Context, groupID string, rollout GroupTemplateRolloutActive) error {
	var updateErr error
	s.withGroupScalingLock(groupID, func() {
		row, err := s.q.GetServerGroupByID(ctx, groupID)
		if err != nil {
			updateErr = err
			return
		}
		deploy := ParseTemplateDeploy(row.TemplateDeploy)
		if !isSameRollout(deploy.Rollout, &rollout) {
			updateErr = errRolloutNotActive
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
	s.notifyServerStatus(ctx, serverID, serverName, groupID, "draining", ownerID)
}

func (s *Service) notifyServerStatus(ctx context.Context, serverID, serverName, groupID, status string, ownerID *string) {
	if s.aero == nil {
		return
	}
	gid := groupID
	s.aero.PushFleetNotify(ctx, servers.FleetNotifyEvent{
		ID:      serverID,
		Name:    serverName,
		Status:  status,
		GroupID: &gid,
		OwnerID: ownerID,
	})
}

// evacuateRolloutServerPlayers moves the players off a server that a rollout replaces
// and returns how many could be moved and how many could not. A gradual rollout has
// servers on the new version in the group already. A full rollout replaces the other
// members too, so it sets lobbyFirst and uses them only when no lobby is available.
func (s *Service) evacuateRolloutServerPlayers(ctx context.Context, serverID, groupID, groupType, ownerID string, lobbyFirst bool) (transferred, left int) {
	if s.aero == nil {
		return 0, 0
	}
	players, svcErr := s.aero.ListAeroPlayers(ctx, serverID)
	if svcErr != nil || len(players) == 0 {
		return 0, 0
	}
	targets := []string{groupID}
	if !IsLobbyGroupType(groupType) && ownerID != "" {
		if lobby, err := s.aero.FindJoinableLobbyGroupForOwner(ctx, ownerID, groupID); err == nil && lobby != nil {
			if lobbyFirst {
				targets = []string{lobby.GroupID, groupID}
			} else {
				targets = append(targets, lobby.GroupID)
			}
		}
	}
	for _, p := range players {
		for _, target := range targets {
			if _, err := s.aero.TransferAeroPlayer(ctx, aero.AeroTransferPlayerInput{
				ServerID: serverID, UUID: p.UUID, GroupID: target, LeaveServer: true,
			}); err == nil {
				transferred++
				break
			}
		}
	}
	return transferred, len(players) - transferred
}

// waitForPlayersToLeave gives moved players a moment to switch servers before their
// old one stops. Up to stay players are expected to remain on it.
func (s *Service) waitForPlayersToLeave(ctx context.Context, serverID string, stay int) {
	deadline := time.Now().Add(rolloutPlayerSwitchWait)
	for {
		players, svcErr := s.aero.ListAeroPlayers(ctx, serverID)
		if svcErr != nil || len(players) <= stay || !time.Now().Before(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
	}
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
	if !a.svc.isRolloutStillActive(ctx, group.ID, &rollout) {
		return
	}
	if len(stale) == 0 {
		a.completeGradualRollout(ctx, group, scaling, rollout, target)
		return
	}

	if rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures {
		// The rollout was halted and a person reset the group, so it gets new attempts.
		rollout.ConsecutiveSurgeFailures = 0
		rollout.CrashedReplacements = 0
	}
	if a.replaceCrashedReplacements(ctx, group, scaling, &rollout, stale, fresh) {
		return
	}

	if rollout.DrainingServerID != "" {
		if draining := findScalerServerByID(stale, rollout.DrainingServerID); draining != nil {
			a.advanceGradualRolloutDrain(ctx, group, scaling, rollout, *draining, fresh, runtimeMap)
			return
		}
		rollout.DrainingServerID = ""
		rollout.DrainingStartedAt = ""
		_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	}

	if rollout.SurgeServerID != "" {
		a.checkGradualRolloutSurge(ctx, group, scaling, rollout, stale, fresh, runtimeMap)
		return
	}

	a.surgeGradualRolloutReplacement(ctx, group, scaling, rollout, len(stale))
}

// isCrashedReplacement reports whether a server on the new version crashed after it had
// taken over for an old one.
func isCrashedReplacement(srv db.ListGroupServersForScalerRow, rollout GroupTemplateRolloutActive) bool {
	if srv.ID == rollout.SurgeServerID || srv.CurrentPlayers > 0 ||
		(srv.Status != db.ServerStatusCRASHED && srv.Status != db.ServerStatusERROR) {
		return false
	}
	return !isStaleInRollout(srv, rollout)
}

func isStaleInRollout(srv db.ListGroupServersForScalerRow, rollout GroupTemplateRolloutActive) bool {
	return IsServerStale(GroupServerRolloutRecord{TemplateID: srv.TemplateID, TemplateRevision: srv.TemplateRevision},
		GroupTemplateRolloutTarget{TemplateID: rollout.TargetTemplateID, Revision: rollout.TargetRevision})
}

func hasRestartingMember(fresh []db.ListGroupServersForScalerRow, exceptID string) bool {
	for _, srv := range fresh {
		if srv.ID != exceptID && (srv.Status == db.ServerStatusRESTARTING || srv.Status == db.ServerStatusSTARTING) {
			return true
		}
	}
	return false
}

// replaceCrashedReplacements removes new servers that crashed after they had started
// and counts them as failures, so that a version that dies after some minutes does not
// take over the whole group. It reports whether the rollout has to wait for the next pass.
func (a *AutoScaler) replaceCrashedReplacements(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout *GroupTemplateRolloutActive,
	stale, fresh []db.ListGroupServersForScalerRow,
) bool {
	crashed, lastName := 0, ""
	for _, srv := range fresh {
		if !isCrashedReplacement(srv, *rollout) {
			continue
		}
		if err := a.svc.servers.Delete(ctx, srv.ID, true); err != nil {
			a.svc.log.Warn("Failed to remove a crashed replacement server",
				"source", "groups", "groupId", group.ID, "serverId", srv.ID, "error", err)
			continue
		}
		crashed++
		lastName = srv.Name
	}
	if crashed == 0 {
		return false
	}
	// Several at once usually have one cause, such as a node without memory.
	rollout.CrashedReplacements++
	rollout.ConsecutiveSurgeFailures++
	rollout.MissingServers += crashed
	if draining := findScalerServerByID(stale, rollout.DrainingServerID); draining != nil && draining.Status == db.ServerStatusRUNNING {
		// The old server stays, so it makes up for one of the crashed servers.
		rollout.DrainingServerID = ""
		rollout.DrainingStartedAt = ""
		rollout.MissingServers--
		a.svc.notifyServerStatus(ctx, draining.ID, draining.Name, group.ID, "running", group.OwnerID)
	}
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, *rollout)
	if rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures {
		a.haltGradualRollout(ctx, group, scaling, *rollout, len(stale), "crashed after starting")
		return true
	}
	a.recordCapacityError(ctx, group.ID, scaling,
		fmt.Sprintf("Gradual rollout: %s crashed on the new version after starting (%d/%d failures)",
			lastName, rollout.ConsecutiveSurgeFailures, maxConsecutiveCreateFailures), len(fresh)-crashed, len(stale)+len(fresh)-crashed)
	return true
}

func (a *AutoScaler) completeGradualRollout(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	target GroupTemplateRolloutTarget,
) {
	completed, err := a.svc.completeActiveRollout(ctx, group.ID, &rollout, target)
	if err != nil {
		a.svc.log.Warn("Failed to complete gradual template rollout",
			"source", "groups", "groupId", group.ID, "error", err)
		return
	}
	if !completed {
		return
	}
	if group.Status == db.GroupStatusSCALING || group.Status == db.GroupStatusERROR {
		a.setStatus(ctx, group.ID, resolveStatusForScaling(scaling.Enabled))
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

func surgeStartWaitKey(serverID string) string { return "start:" + serverID }

func (a *AutoScaler) clearSurgeReadinessWait(serverID string) {
	a.mu.Lock()
	delete(a.surgeReadinessWaitSince, serverID)
	delete(a.surgeReadinessWaitSince, surgeStartWaitKey(serverID))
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
		if delErr := a.svc.servers.Delete(ctx, surgeSrv.ID, true); delErr != nil && delErr.Code != "NOT_FOUND" {
			a.svc.log.Warn("Could not remove a failed rollout server, retrying",
				"source", "groups", "groupId", group.ID, "serverId", surgeSrv.ID, "error", delErr.Message)
			return
		}
	}
	a.clearSurgeReadinessWait(surgeSrv.ID)
	rollout.SurgeServerID = ""
	rollout.ConsecutiveSurgeFailures++
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)

	if rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures {
		a.haltGradualRollout(ctx, group, scaling, rollout, totalCount, failureDetail)
		return
	}
	a.recordCapacityError(ctx, group.ID, scaling,
		fmt.Sprintf("Gradual rollout replacement server %s %s (%d/%d consecutive failures)",
			surgeSrv.Name, failureDetail, rollout.ConsecutiveSurgeFailures, maxConsecutiveCreateFailures),
		freshCount, totalCount)
}

// haltGradualRollout stops a rollout whose new version does not start. The servers
// on the old version keep running until a person fixes or cancels the rollout.
func (a *AutoScaler) haltGradualRollout(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	serverCount int,
	failureDetail string,
) {
	a.tripHealCircuit(ctx, group.ID, scaling, serverCount, fmt.Sprintf(
		"Rollout stopped: the new version failed %d times (last one %s). The servers on the old version keep running. Cancel the rollout, fix the template and start again",
		rollout.ConsecutiveSurgeFailures, failureDetail))
}

func (a *AutoScaler) checkGradualRolloutSurge(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	stale, fresh []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	total := len(stale) + len(fresh)
	surgeSrv := findScalerServerByID(fresh, rollout.SurgeServerID)
	if surgeSrv == nil {
		a.failGradualRolloutSurge(ctx, group, scaling, rollout,
			db.ListGroupServersForScalerRow{ID: rollout.SurgeServerID, Name: rollout.SurgeServerID}, len(fresh), total, "disappeared")
		return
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
		a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), total, detail)
		return
	}

	// RESTARTING means that it crashed during the start and the node tries again.
	switch surgeSrv.Status {
	case db.ServerStatusCRASHED, db.ServerStatusERROR, db.ServerStatusRESTARTING:
		a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), total,
			"crashed while starting")
		return
	}

	startedWait := a.recordSurgeReadinessWait(surgeStartWaitKey(surgeSrv.ID), a.now())
	live := livestatus.ComputeWithRuntime(surgeSrv.ID, surgeSrv.NodeID, string(surgeSrv.Status), runtimeMap.RuntimeFor(surgeSrv.NodeID))
	// The live status calls a server running as soon as its process exists. Only the
	// stored status says that the start has finished.
	if surgeSrv.Status == db.ServerStatusRUNNING && live == types.ServerStatus_SERVER_STATUS_RUNNING {
		waitingForReadiness := (gateEnabled && (!hasReadiness || readiness.State != servers.ReadinessStateReady)) ||
			(!gateEnabled && hasReadiness && readiness.State == servers.ReadinessStatePending)
		if waitingForReadiness {
			timeout := time.Duration(gateCfg.EffectiveTimeoutSeconds())*time.Second + surgeReadinessTimeoutGrace
			if elapsed := a.recordSurgeReadinessWait(surgeSrv.ID, a.now()); elapsed >= timeout {
				a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), total,
					fmt.Sprintf("timed out waiting for readiness gate after %s", elapsed.Round(time.Second)))
			}
			return
		}

		a.clearSurgeReadinessWait(surgeSrv.ID)
		a.mu.Lock()
		delete(a.consecutiveCreateFailures, group.ID)
		a.mu.Unlock()
		if rollout.MissingServers > 0 {
			// It stands in for a new server that crashed, so no old server goes for it.
			rollout.MissingServers--
			rollout.SurgeServerID = ""
			_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
			return
		}
		if hasRestartingMember(fresh, surgeSrv.ID) {
			// Another new server has just crashed. Wait whether it comes back.
			return
		}
		a.startDrainingStaleRolloutServer(ctx, group, scaling, rollout, stale[0], fresh, runtimeMap)
		return
	}
	if startedWait >= surgeStartTimeout {
		a.failGradualRolloutSurge(ctx, group, scaling, rollout, *surgeSrv, len(fresh), total,
			fmt.Sprintf("did not finish starting within %s", surgeStartTimeout))
	}
}

func (a *AutoScaler) surgeGradualRolloutReplacement(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleCount int,
) {
	a.mu.Lock()
	failures := a.consecutiveCreateFailures[group.ID]
	a.mu.Unlock()
	if failures >= maxConsecutiveCreateFailures {
		a.tripHealCircuit(ctx, group.ID, scaling, staleCount,
			fmt.Sprintf("Rollout stopped: creating a server on the new version failed %d times", failures))
		return
	}

	target := GroupTemplateRolloutTarget{TemplateID: rollout.TargetTemplateID, Revision: rollout.TargetRevision}
	provision, err := a.svc.resolveProvisionForTarget(ctx, group, &target)
	if err != nil {
		a.recordCapacityError(ctx, group.ID, scaling, "Gradual rollout provision resolution failed: "+err.Error(), 0, staleCount)
		return
	}
	nodeID, err := a.svc.nodes.SelectNode(ctx, int(provision.Memory), a.svc.nodeSelectorForTemplate(ctx, group.NodeSelector, rollout.TargetTemplateID), provision.Cores)
	if err != nil || nodeID == "" {
		msg := "Gradual rollout waiting: no node has room for the replacement server"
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

	a.setStatus(ctx, group.ID, db.GroupStatusSCALING)
	name := fmt.Sprintf("%s-%s-rollout", group.Name, strconv.FormatInt(a.now().UnixMilli(), 36))
	created, createErr := a.svc.createGroupServerAtRevision(ctx, group, &target, name, nodeID)
	if createErr != nil {
		a.recordCreateFailure(ctx, group.ID, scaling, 0, staleCount, createErr)
		return
	}

	rollout.SurgeServerID = created.ID
	if err := a.svc.updateActiveRolloutState(ctx, group.ID, rollout); err != nil {
		// Cancelled while the server was being created, so nobody else knows about it.
		a.svc.discardServer(ctx, created.ID)
		return
	}
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:      a.now().UTC().Format(time.RFC3339),
		Action:  "scale_up",
		Message: fmt.Sprintf("Gradual rollout: starting replacement %s (revision %d)", created.Name, rollout.TargetRevision),
	})
}

func (a *AutoScaler) startDrainingStaleRolloutServer(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleSrv db.ListGroupServersForScalerRow,
	fresh []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	rollout.SurgeServerID = ""
	rollout.DrainingServerID = staleSrv.ID
	rollout.DrainingStartedAt = a.now().UTC().Format(time.RFC3339)
	if err := a.svc.updateActiveRolloutState(ctx, group.ID, rollout); err != nil {
		return
	}
	a.svc.notifyServerDraining(ctx, staleSrv.ID, staleSrv.Name, group.ID, group.OwnerID)
	a.advanceGradualRolloutDrain(ctx, group, scaling, rollout, staleSrv, fresh, runtimeMap)
}

func (a *AutoScaler) advanceGradualRolloutDrain(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	rollout GroupTemplateRolloutActive,
	staleSrv db.ListGroupServersForScalerRow,
	fresh []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
) {
	timeout := effectiveRolloutDrainTimeout(rollout)
	timedOut := false
	drainStartedAt, err := time.Parse(time.RFC3339, rollout.DrainingStartedAt)
	if err == nil {
		timedOut = a.now().Sub(drainStartedAt) >= timeout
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
				transferred, _ := a.svc.evacuateRolloutServerPlayers(ctx, staleSrv.ID, group.ID, string(group.Type), ownerID, false)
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

	stopTimedOut := timedOut && a.now().Sub(drainStartedAt) >= timeout+rolloutStopGrace
	if hasStartedMember([]db.ListGroupServersForScalerRow{staleSrv}, runtimeMap) && !hasStartedMember(fresh, runtimeMap) {
		// The replacement died while this server was emptied, so keep this one.
		for i := range fresh {
			if fresh[i].CurrentPlayers == 0 && (fresh[i].Status == db.ServerStatusCRASHED || fresh[i].Status == db.ServerStatusERROR) {
				_ = a.svc.servers.Delete(ctx, fresh[i].ID, true)
			}
		}
		rollout.DrainingServerID = ""
		rollout.DrainingStartedAt = ""
		rollout.ConsecutiveSurgeFailures++
		_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
		a.svc.notifyServerStatus(ctx, staleSrv.ID, staleSrv.Name, group.ID, "running", group.OwnerID)
		if rollout.ConsecutiveSurgeFailures >= maxConsecutiveCreateFailures {
			a.haltGradualRollout(ctx, group, scaling, rollout, 1, "stopped again")
			return
		}
		a.recordCapacityError(ctx, group.ID, scaling,
			fmt.Sprintf("Gradual rollout: %s stays, because no server on the new version is running", staleSrv.Name), 0, 1)
		return
	}

	// Empty, or out of time to empty: stop it properly first, then delete it.
	if !stopTimedOut && staleSrv.NodeID != "" && !livestatus.IsServerLiveStopped(staleSrv.ID, staleSrv.NodeID, string(staleSrv.Status), runtimeMap) {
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
	// A finished replacement proves that the new version starts, but not that it keeps running.
	rollout.ConsecutiveSurgeFailures = rollout.CrashedReplacements
	_ = a.svc.updateActiveRolloutState(ctx, group.ID, rollout)
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:      a.now().UTC().Format(time.RFC3339),
		Action:  "scale_down",
		Message: fmt.Sprintf("Gradual rollout: replaced old server %s", staleSrv.Name),
	})
}
