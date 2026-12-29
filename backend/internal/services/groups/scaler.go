package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers/livestatus"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	defaultLoopInterval           = 30 * time.Second
	defaultEvaluationPeriodSec    = 60
	drainOnlyEvaluationPeriodSec  = 30
	terminalStatusTriggerDebounce = time.Second
	maxConsecutiveCreateFailures  = 3
	scalerTriggerTimeout          = 60 * time.Second
	discardServerTimeout          = 30 * time.Second
	scalerNodeConnectTimeout      = 2 * time.Minute
	stuckStoppingThreshold        = 2 * time.Minute
	stuckStartingThreshold        = 5 * time.Minute
	// A server whose process exists may just be slow, so it gets more time.
	stuckStartingWithProcessThreshold = 15 * time.Minute
	stuckProvisioningThreshold        = 5 * time.Minute
	stuckRestartingThreshold          = 5 * time.Minute
	transitionalPruneThreshold        = 256
	transitionalStaleEntryAge         = time.Hour
	defaultHealCircuitMaxHeals        = 3
	defaultHealCircuitWindowSec       = 600
	// takeoverGraceInterval keeps a flapping lease from renewing the reconnect
	// grace over and over, which would block replacements.
	takeoverGraceInterval = 5 * time.Minute
)

type transitionalState struct {
	status db.ServerStatus
	since  time.Time
}

type AutoScaler struct {
	svc    *Service
	leader *ha.Manager
	nowFn  func() time.Time

	mu                          sync.Mutex
	timer                       *time.Ticker
	stop                        chan struct{}
	runCtx                      context.Context
	cancel                      context.CancelFunc
	lastScaleActionAt           map[string]time.Time
	lastEvacuateAt              map[string]time.Time
	lastEvaluatedAt             map[string]time.Time
	groupsInProgress            map[string]struct{}
	evaluationInProgress        bool
	evaluationPending           bool
	nodeConnectPending          bool
	consecutiveCreateFailures   map[string]int
	pendingTerminalTriggers     map[string]*time.Timer
	pendingRetryAfterInProgress map[string]struct{}
	transitionalSince           map[string]transitionalState
	surgeReadinessWaitSince     map[string]time.Time
	healHistory                 map[string][]time.Time
	healCircuitOpen             map[string]bool
	holdsLease                  bool
	lastGraceAt                 time.Time
}

func (a *AutoScaler) SetLeader(leader *ha.Manager) {
	if a != nil {
		a.leader = leader
	}
}

// acquireLease takes or keeps the scaler lease. When this panel takes over, the
// previous leader's nodes may still have to reconnect here, so they get the same
// grace as after a panel start.
func (a *AutoScaler) acquireLease(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	leaseCtx, release, ok := a.leader.AcquireOrHoldContext(ctx, ha.LockAutoScaler, ha.TTLAutoScaler)
	a.mu.Lock()
	defer a.mu.Unlock()
	if now := a.now(); ok && !a.holdsLease && a.leader.Enabled() && now.Sub(a.lastGraceAt) >= takeoverGraceInterval {
		a.svc.nodes.StartReconnectGrace(now)
		a.lastGraceAt = now
	}
	a.holdsLease = ok
	return leaseCtx, release, ok
}

func (a *AutoScaler) now() time.Time {
	if a.nowFn != nil {
		return a.nowFn()
	}
	return time.Now()
}

func (a *AutoScaler) baseContext() context.Context {
	a.mu.Lock()
	ctx := a.runCtx
	a.mu.Unlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (a *AutoScaler) Start(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = defaultLoopInterval
	}
	a.mu.Lock()
	if a.timer != nil {
		a.mu.Unlock()
		return
	}
	a.lastScaleActionAt = map[string]time.Time{}
	a.lastEvacuateAt = map[string]time.Time{}
	a.lastEvaluatedAt = map[string]time.Time{}
	a.groupsInProgress = map[string]struct{}{}
	a.consecutiveCreateFailures = map[string]int{}
	a.pendingTerminalTriggers = map[string]*time.Timer{}
	a.pendingRetryAfterInProgress = map[string]struct{}{}
	a.transitionalSince = map[string]transitionalState{}
	a.surgeReadinessWaitSince = map[string]time.Time{}
	a.healHistory = map[string][]time.Time{}
	a.healCircuitOpen = map[string]bool{}
	a.lastGraceAt = a.now() // the panel start opened the first grace
	stop := make(chan struct{})
	ticker := time.NewTicker(interval)
	runCtx, cancel := context.WithCancel(ctx)
	a.stop = stop
	a.timer = ticker
	a.runCtx = runCtx
	a.cancel = cancel
	a.mu.Unlock()

	a.svc.log.Info("Group auto-scaler started", "source", "system", "intervalMs", interval.Milliseconds())
	go func(runCtx context.Context, ticker *time.Ticker, stop chan struct{}) {
		defer ticker.Stop()
		a.evaluateAllGroups(runCtx)
		for {
			select {
			case <-stop:
				return
			case <-runCtx.Done():
				a.stopInstance(stop)
				return
			default:
			}
			select {
			case <-stop:
				return
			case <-runCtx.Done():
				a.stopInstance(stop)
				return
			case <-ticker.C:
				a.evaluateAllGroups(runCtx)
			}
		}
	}(runCtx, ticker, stop)
}

func (a *AutoScaler) Stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.stopLocked()
}

func (a *AutoScaler) stopInstance(stop chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stop != stop {
		return
	}
	a.stopLocked()
}

func (a *AutoScaler) stopLocked() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.runCtx = nil
	if a.timer != nil {
		a.timer.Stop()
		a.timer = nil
	}
	if a.stop != nil {
		close(a.stop)
		a.stop = nil
	}
	for _, t := range a.pendingTerminalTriggers {
		t.Stop()
	}
	a.pendingTerminalTriggers = map[string]*time.Timer{}
}

func (a *AutoScaler) TriggerForGroup(groupID, reason string) {
	a.mu.Lock()
	delete(a.lastEvaluatedAt, groupID)
	delete(a.lastScaleActionAt, groupID)
	delete(a.lastEvacuateAt, groupID)
	if a.pendingTerminalTriggers == nil {
		a.pendingTerminalTriggers = map[string]*time.Timer{}
	}
	if t, ok := a.pendingTerminalTriggers[groupID]; ok {
		t.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(terminalStatusTriggerDebounce, func() {
		a.mu.Lock()
		if a.pendingTerminalTriggers[groupID] != timer {
			a.mu.Unlock()
			return
		}
		delete(a.pendingTerminalTriggers, groupID)
		a.mu.Unlock()
		safeGroupID := strings.ReplaceAll(strings.ReplaceAll(groupID, "\r", ""), "\n", "")
		safeReason := strings.ReplaceAll(strings.ReplaceAll(reason, "\r", ""), "\n", "")
		a.svc.log.Info("Group scaler terminal trigger", "source", "server", "groupId", safeGroupID, "reason", safeReason)
		ctx, cancel := context.WithTimeout(a.baseContext(), scalerTriggerTimeout)
		defer cancel()
		a.evaluateGroupByID(ctx, groupID)
	})
	a.pendingTerminalTriggers[groupID] = timer
	a.mu.Unlock()
}

func (a *AutoScaler) TriggerOnNodeConnect() {
	a.mu.Lock()
	a.nodeConnectPending = true
	if a.evaluationInProgress {
		a.evaluationPending = true
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(a.baseContext(), scalerNodeConnectTimeout)
		defer cancel()
		a.evaluateAllGroups(ctx)
	}()
}

func (a *AutoScaler) evaluateAllGroups(ctx context.Context) {
	leaseCtx, releaseLease, ok := a.acquireLease(ctx)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx
	a.mu.Lock()
	if a.evaluationInProgress {
		a.evaluationPending = true
		a.mu.Unlock()
		return
	}
	a.evaluationInProgress = true
	a.mu.Unlock()

	defer func() {
		a.mu.Lock()
		a.evaluationInProgress = false
		a.mu.Unlock()
	}()

	for {
		a.mu.Lock()
		if a.nodeConnectPending {
			a.nodeConnectPending = false
			a.lastEvaluatedAt = map[string]time.Time{}
		}
		a.evaluationPending = false
		a.mu.Unlock()

		statuses := []string{
			string(db.GroupStatusACTIVE), string(db.GroupStatusSCALING),
			string(db.GroupStatusPAUSED), string(db.GroupStatusERROR),
		}
		groups, err := a.svc.q.ListServerGroupsForScaler(ctx, statuses)
		if err != nil {
			a.svc.log.Error("Group auto-scaler loop failed", "source", "server", "error", err)
			return
		}
		for _, g := range groups {
			if ctx.Err() != nil {
				return
			}
			a.evaluateGroup(ctx, g)
		}

		a.mu.Lock()
		shouldRepeat := (a.evaluationPending || a.nodeConnectPending) && ctx.Err() == nil
		if !shouldRepeat {
			a.evaluationInProgress = false
			a.mu.Unlock()
			return
		}
		a.mu.Unlock()
	}
}

func (a *AutoScaler) evaluateGroupByID(ctx context.Context, groupID string) {
	leaseCtx, releaseLease, ok := a.acquireLease(ctx)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx
	row, err := a.svc.q.GetServerGroupScalerRow(ctx, groupID)
	if err != nil {
		return
	}
	a.evaluateGroup(ctx, db.ListServerGroupsForScalerRow(row))
}

func (a *AutoScaler) acquireGroupSlot(groupID string) (release func(context.Context), acquired bool) {
	a.mu.Lock()
	if _, busy := a.groupsInProgress[groupID]; busy {
		a.pendingRetryAfterInProgress[groupID] = struct{}{}
		a.mu.Unlock()
		return nil, false
	}
	a.groupsInProgress[groupID] = struct{}{}
	a.mu.Unlock()

	return func(ctx context.Context) {
		a.mu.Lock()
		delete(a.groupsInProgress, groupID)
		retry := false
		if _, ok := a.pendingRetryAfterInProgress[groupID]; ok {
			delete(a.pendingRetryAfterInProgress, groupID)
			delete(a.lastEvaluatedAt, groupID)
			delete(a.lastScaleActionAt, groupID)
			delete(a.lastEvacuateAt, groupID)
			retry = true
		}
		a.mu.Unlock()
		if retry {
			a.evaluateGroupByID(ctx, groupID)
		}
	}, true
}

func (a *AutoScaler) handleCooldownWindow(ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, healthyCount, autoscaleCount int, now time.Time) {
	if scaling.Enabled && scaling.MinInstances > 0 && healthyCount < scaling.MinInstances {
		a.setGroupCapacityStatus(ctx, group.ID, scaling, healthyCount, autoscaleCount)
		return
	}
	if group.Status == db.GroupStatusERROR {
		a.setStatus(ctx, group.ID, db.GroupStatusACTIVE)
	}
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At: now.UTC().Format(time.RFC3339), Action: "cooldown",
		Message: "Waiting for cooldown",
	})
}

func (a *AutoScaler) scaleUpGroup(
	ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, nodeSel *nodes.NodeSelectorOptions,
	autoscale []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap,
	healthyCount, desired int, belowMin bool,
) (created int, recordedSpecificError bool) {
	a.reclaimEmptyStoppedMembers(ctx, group, scaling, autoscale, runtimeMap, healthyCount, desired)
	toCreate := desired - healthyCount
	for i := 0; i < toCreate; i++ {
		a.mu.Lock()
		failures := a.consecutiveCreateFailures[group.ID]
		a.mu.Unlock()
		if failures >= maxConsecutiveCreateFailures {
			_ = a.svc.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: group.ID, Status: db.GroupStatusPAUSED})
			break
		}
		if !a.mayStillScale(ctx, group.ID) {
			break
		}
		provision, err := a.svc.ResolveProvisionForGroup(ctx, group)
		if err != nil {
			a.recordCapacityError(ctx, group.ID, scaling, "Failed to resolve provision: "+err.Error(), healthyCount, desired)
			recordedSpecificError = true
			break
		}
		nodeID, err := a.svc.nodes.SelectNode(ctx, int(provision.Memory), nodeSel, provision.Cores)
		if err != nil || nodeID == "" {
			msg := "No eligible node for group member"
			if err != nil {
				msg = "Node selection failed: " + err.Error()
			}
			if belowMin {
				a.recordCapacityError(ctx, group.ID, scaling, msg, healthyCount, desired)
				recordedSpecificError = true
			}
			break
		}
		name := fmt.Sprintf("%s-%s-%d", group.Name, strconv.FormatInt(time.Now().UnixMilli(), 36), i+1)
		if _, createErr := a.svc.CreateGroupManagedServer(ctx, group, name, nodeID); createErr != nil {
			a.recordCreateFailure(ctx, group.ID, scaling, healthyCount, desired, createErr)
			recordedSpecificError = true
			break
		}
		created++
		a.mu.Lock()
		a.lastScaleActionAt[group.ID] = time.Now()
		a.mu.Unlock()
	}
	if created > 0 {
		a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "scale_up",
			Message:          "Created group member(s) to meet desired count",
			CurrentInstances: &healthyCount, DesiredInstances: &desired,
		})
	}
	return created, recordedSpecificError
}

func (a *AutoScaler) scaleDownGroup(
	ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig,
	autoscale []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap,
	localCount, peerCount, desired int,
) {
	healthyCount := localCount + peerCount
	// Orphan STOPPED members are not in healthyCount; reclaim them without
	// consuming the stop budget for still-serving members.
	a.reclaimEmptyStoppedMembers(ctx, group, scaling, autoscale, runtimeMap, healthyCount, desired)

	alreadyStopping := 0
	for _, srv := range autoscale {
		if srv.Status == db.ServerStatusSTOPPING {
			alreadyStopping++
		}
	}
	// A dead node behind a panel that doesn't answer is noticed late, so the
	// minimum must be met by members this panel can reach.
	needToStop := min(
		scaleDownNeedToStop(healthyCount, desired, alreadyStopping),
		scaleDownNeedToStop(localCount, scaling.MinInstances, alreadyStopping),
	)

	stopped := 0
	for _, srv := range startingFirst(autoscale, runtimeMap) {
		if stopped >= needToStop {
			break
		}
		if srv.CurrentPlayers > 0 || srv.NodeID == "" || srv.Status == db.ServerStatusSTOPPED || srv.Status == db.ServerStatusSTOPPING {
			continue
		}
		if livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap) {
			continue
		}
		_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: db.ServerStatusSTOPPING})
		result := a.svc.nodes.RequestNodeControl(ctx, srv.NodeID, controls.StopServer(srv.ID), 15*time.Second, true)
		if result != nil && result.Success {
			stopped++
		} else {
			a.svc.log.Warn("Scale-down stop RPC failed, reverting server status",
				"source", "groups", "groupId", group.ID, "serverId", srv.ID, "previousStatus", srv.Status)
			_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: srv.Status})
		}
	}
	if stopped > 0 {
		a.mu.Lock()
		a.lastScaleActionAt[group.ID] = time.Now()
		a.mu.Unlock()
		a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "scale_down",
			Message:          "Stopping empty server(s) to meet desired count",
			CurrentInstances: &healthyCount, DesiredInstances: &desired,
		})
	}
}

// startingFirst orders members so that a scale-down gives up servers that are not
// up yet before servers that players can already join.
func startingFirst(members []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) []db.ListGroupServersForScalerRow {
	var starting, rest []db.ListGroupServersForScalerRow
	for _, srv := range members {
		switch {
		case srv.Status == db.ServerStatusSTARTING, srv.Status == db.ServerStatusPROVISIONING,
			srv.Status == db.ServerStatusRESTARTING, runtimeMap.IsReportedStarting(srv.ID, srv.NodeID):
			starting = append(starting, srv)
		default:
			rest = append(rest, srv)
		}
	}
	return append(starting, rest...)
}

func shouldEvaluateGroup(status db.GroupStatus, scalingEnabled, gradualRollout, capacityDrainActive bool) bool {
	statusAllows := status == db.GroupStatusACTIVE ||
		status == db.GroupStatusSCALING ||
		status == db.GroupStatusERROR ||
		(gradualRollout && status == db.GroupStatusPAUSED) ||
		capacityDrainActive
	return statusAllows && (scalingEnabled || gradualRollout || capacityDrainActive)
}

// ResetHealCircuit clears the sliding-window heal history and closes the
// heal circuit breaker for groupID so automatic healing can resume.
func (a *AutoScaler) ResetHealCircuit(groupID string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	delete(a.healHistory, groupID)
	delete(a.healCircuitOpen, groupID)
	delete(a.consecutiveCreateFailures, groupID)
	a.mu.Unlock()
}

// IsHealCircuitOpen reports whether groupID's heal circuit breaker is open.
func (a *AutoScaler) IsHealCircuitOpen(groupID string) bool {
	if a == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.healCircuitOpen[groupID]
}

func effectiveHealCircuitConfig(scaling ScalingConfig) (maxHeals int, window time.Duration) {
	maxHeals = scaling.HealCircuitMaxHeals
	if maxHeals <= 0 {
		maxHeals = defaultHealCircuitMaxHeals
	}
	windowSec := scaling.HealCircuitWindowSec
	if windowSec <= 0 {
		windowSec = defaultHealCircuitWindowSec
	}
	return maxHeals, time.Duration(windowSec) * time.Second
}

func (a *AutoScaler) checkAndRecordHealAttempt(groupID string, scaling ScalingConfig, now time.Time) (tripped bool, maxHeals int, window time.Duration) {
	maxHeals, window = effectiveHealCircuitConfig(scaling)
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.healHistory == nil {
		a.healHistory = map[string][]time.Time{}
	}
	if a.healCircuitOpen == nil {
		a.healCircuitOpen = map[string]bool{}
	}
	cutoff := now.Add(-window)
	prev := a.healHistory[groupID]
	pruned := prev[:0]
	for _, ts := range prev {
		if !ts.Before(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	if len(pruned) >= maxHeals {
		a.healHistory[groupID] = pruned
		a.healCircuitOpen[groupID] = true
		return true, maxHeals, window
	}
	a.healHistory[groupID] = append(pruned, now)
	return false, maxHeals, window
}

// dropLastHealAttempt takes back an attempt that replaced nothing.
func (a *AutoScaler) dropLastHealAttempt(groupID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if n := len(a.healHistory[groupID]); n > 0 {
		a.healHistory[groupID] = a.healHistory[groupID][:n-1]
	}
}

func (a *AutoScaler) openHealCircuit(ctx context.Context, groupID string, scaling ScalingConfig, maxHeals int, window time.Duration, healthyCount int) {
	a.tripHealCircuit(ctx, groupID, scaling, healthyCount,
		fmt.Sprintf("Heal circuit breaker tripped: %d heals within %s — inspect template/plugins and reset or resume group", maxHeals, window))
}

// tripHealCircuit stops automatic changes to a group until a person resets it.
func (a *AutoScaler) tripHealCircuit(ctx context.Context, groupID string, scaling ScalingConfig, healthyCount int, msg string) {
	event := GroupScaleEvent{
		At:               a.now().UTC().Format(time.RFC3339),
		Action:           "error",
		Message:          msg,
		CurrentInstances: &healthyCount,
		DesiredInstances: &scaling.MinInstances,
	}
	a.svc.withGroupScalingLock(groupID, func() {
		raw, err := a.svc.q.GetServerGroupScaling(ctx, groupID)
		if err != nil {
			raw = nil
		}
		var doc map[string]any
		if len(raw) == 0 || json.Unmarshal(raw, &doc) != nil || doc == nil {
			sc := scaling
			sc.HealCircuitOpen = true
			sc.LastScaleEvent = &event
			_ = a.svc.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
				ID: groupID, Scaling: marshalScaling(sc),
			})
			return
		}
		doc["healCircuitOpen"] = true
		doc["lastScaleEvent"] = event
		if out, err := json.Marshal(doc); err == nil {
			_ = a.svc.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
				ID: groupID, Scaling: out,
			})
		}
	})
	a.setStatus(ctx, groupID, db.GroupStatusERROR)
	a.svc.log.Warn("Group heal circuit breaker opened",
		"source", "groups", "groupId", groupID, "reason", msg)
	a.svc.publishUpdated(ctx, groupID)
}

func (a *AutoScaler) evaluateGroup(ctx context.Context, group db.ListServerGroupsForScalerRow) {
	release, acquired := a.acquireGroupSlot(group.ID)
	if !acquired {
		return
	}
	defer release(ctx)

	scaling := parseScalingJSON(group.Scaling)
	deploy := ParseTemplateDeploy(group.TemplateDeploy)
	var keep func(db.ListGroupServersForScalerRow) bool
	if deploy.Rollout != nil && deploy.Rollout.Mode == "gradual" && !scaling.HealCircuitOpen && !HasActiveCapacityDrain(group.Scaling) {
		// The rollout itself judges its new servers, otherwise a crash goes unnoticed.
		rollout := *deploy.Rollout
		keep = func(srv db.ListGroupServersForScalerRow) bool {
			// One that restarts after a crash has no process for a moment.
			return srv.ID == rollout.SurgeServerID || isCrashedReplacement(srv, rollout) ||
				(srv.Status == db.ServerStatusRESTARTING && !isStaleInRollout(srv, rollout))
		}
	}
	cleaned, reclaimFailed := a.svc.reclaimStaleGroupMembers(ctx, group.ID, keep)
	if cleaned > 0 || reclaimFailed > 0 {
		a.svc.publishUpdated(ctx, group.ID)
	}
	a.runCapacityDegradationCheck(ctx, group, scaling, reclaimFailed)

	if deploy.Rollout != nil && deploy.Rollout.Mode == "full" {
		a.endOrphanedFullRollout(ctx, group.ID, *deploy.Rollout)
		return
	}
	if deploy.Refill != nil {
		a.refillGroup(ctx, group, scaling, *deploy.Refill)
	}
	gradualRollout := deploy.Rollout != nil && deploy.Rollout.Mode == "gradual"
	capacityDrain := ParseCapacityDrainFromScaling(&scaling)
	capacityDrainActive := capacityDrain != nil && group.Status == db.GroupStatusPAUSED
	if !shouldEvaluateGroup(group.Status, scaling.Enabled, gradualRollout, capacityDrainActive) {
		return
	}

	now := a.now()
	evalPeriod := scaling.EvaluationPeriod
	if !scaling.Enabled {
		if capacityDrainActive {
			evalPeriod = drainOnlyEvaluationPeriodSec
		} else {
			evalPeriod = RolloutOnlyEvaluationPeriodSec
		}
	}

	includeStandalone := gradualRollout
	groupServers, err := a.svc.q.ListGroupServersForScaler(ctx, db.ListGroupServersForScalerParams{
		GroupID:           &group.ID,
		IncludeStandalone: &includeStandalone,
	})
	if err != nil {
		return
	}

	if err := a.svc.nodes.RefreshPeers(ctx); err != nil {
		a.svc.log.Warn("Skipping group evaluation: another panel did not answer",
			"source", "groups", "groupId", group.ID, "error", err)
		return
	}
	runtimeMap := servers.BuildRuntimeMap(a.svc.nodes)
	var autoscale []db.ListGroupServersForScalerRow
	for _, srv := range groupServers {
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			autoscale = append(autoscale, srv)
		}
	}
	a.recoverStuckTransitionalMembers(ctx, group.ID, autoscale, runtimeMap, now)
	healthy := a.filterHealthyWithReadiness(ctx, autoscale, runtimeMap)
	localHealthy := healthy
	awaitingNode, onPeerPanel, err := a.svc.membersOnOfflineNodes(ctx, autoscale, runtimeMap)
	if err != nil {
		a.svc.log.Warn("Skipping group evaluation: failed to check for nodes on other panels",
			"source", "groups", "groupId", group.ID, "error", err)
		return
	}
	healthy = append(healthy, onPeerPanel...)
	healthy = append(healthy, awaitingNode...)
	healthyCount := len(healthy)
	if hasLiveRunningMember(healthy, runtimeMap) {
		a.mu.Lock()
		delete(a.consecutiveCreateFailures, group.ID)
		a.mu.Unlock()
	}
	belowMin := scaling.Enabled && scaling.MinInstances > 0 && healthyCount < scaling.MinInstances
	// DB scaling.HealCircuitOpen is authoritative across HA replicas: if a
	// peer replica reset the heal circuit in Postgres, clear stale in-memory
	// circuit state on this leader replica immediately.
	if !scaling.HealCircuitOpen && a.IsHealCircuitOpen(group.ID) {
		a.ResetHealCircuit(group.ID)
	}
	circuitOpen := scaling.HealCircuitOpen
	var healCandidate *db.ListGroupServersForScalerRow
	if !circuitOpen {
		healCandidate = findHealCandidate(autoscale)
	}
	urgent := belowMin || healCandidate != nil

	a.mu.Lock()
	lastEval := a.lastEvaluatedAt[group.ID]
	if !urgent && !capacityDrainActive && !gradualRollout && now.Sub(lastEval) < time.Duration(evalPeriod)*time.Second {
		a.mu.Unlock()
		return
	}
	a.lastEvaluatedAt[group.ID] = now
	a.mu.Unlock()

	// Drains and rollouts delete members of offline nodes right away, so let
	// the node come back first.
	if len(awaitingNode) > 0 && (capacityDrainActive || gradualRollout) {
		return
	}
	if capacityDrainActive && capacityDrain != nil {
		a.handleCapacityDrain(ctx, group, *capacityDrain, groupServers, onPeerPanel, runtimeMap)
		return
	}
	if circuitOpen {
		return
	}
	if gradualRollout && deploy.Rollout != nil {
		a.handleGradualRollout(ctx, group, scaling, *deploy.Rollout, autoscale, runtimeMap)
		return
	}
	if healCandidate != nil {
		nodeSel := a.svc.nodeSelectorForTemplate(ctx, group.NodeSelector, group.TemplateID)
		a.healUnhealthyMember(ctx, group, scaling, nodeSel, *healCandidate, healthyCount, len(autoscale))
		return
	}
	if !scaling.Enabled {
		return
	}

	a.mu.Lock()
	lastAction := a.lastScaleActionAt[group.ID]
	a.mu.Unlock()
	if !urgent && now.Sub(lastAction) < time.Duration(scaling.CooldownPeriod)*time.Second {
		a.handleCooldownWindow(ctx, group, scaling, healthyCount, len(autoscale), now)
		return
	}

	totalPlayers, totalCapacity, nonEmpty := aggregateStats(healthy)
	var scheduled *int
	if mappers.ScalingMetricFromJSON(scaling.ScalingMetric) == types.ScalingMetric_SCALING_METRIC_TIME_BASED {
		scheduled = GetScheduledTarget(scaling.Schedule, now.Hour(), now.Minute())
	}
	desired := ComputeGroupDesiredCount(scaling, healthyCount, totalPlayers, totalCapacity, nonEmpty, scheduled)

	if desired == healthyCount {
		a.reclaimEmptyStoppedMembers(ctx, group, scaling, autoscale, runtimeMap, healthyCount, desired)
		a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
			At: now.UTC().Format(time.RFC3339), Action: "hold",
			Message:          "Utilization within thresholds",
			CurrentInstances: &healthyCount, DesiredInstances: &desired,
		})
		a.setGroupCapacityStatus(ctx, group.ID, scaling, healthyCount, len(autoscale))
		a.svc.publishUpdated(ctx, group.ID)
		return
	}

	a.setStatus(ctx, group.ID, db.GroupStatusSCALING)

	recordedSpecificError := false
	created := 0
	if desired > healthyCount {
		nodeSel := a.svc.nodeSelectorForTemplate(ctx, group.NodeSelector, group.TemplateID)
		created, recordedSpecificError = a.scaleUpGroup(ctx, group, scaling, nodeSel, autoscale, runtimeMap, healthyCount, desired, belowMin)
	} else {
		// Members awaiting their node don't count here: never stop a reachable
		// member in favor of one that may not return.
		evacuatingNodes, err := a.svc.q.ListEvacuatingNodeIDs(ctx)
		if err != nil {
			a.svc.log.Warn("Skipping scale-down: failed to look for draining nodes",
				"source", "groups", "groupId", group.ID, "error", err)
			return
		}
		// Servers on a draining node go anyway, so the ones that take over must stay.
		stayingLocal, _ := splitLeavingMembers(localHealthy, evacuatingNodes)
		stayingPeer, _ := splitLeavingMembers(onPeerPanel, evacuatingNodes)
		candidates, _ := splitLeavingMembers(autoscale, evacuatingNodes)
		a.scaleDownGroup(ctx, group, scaling, candidates, runtimeMap,
			countOnConnectedNodes(stayingLocal, runtimeMap), len(stayingPeer), desired)
	}
	if !recordedSpecificError {
		a.setGroupCapacityStatus(ctx, group.ID, scaling, healthyCount+created, len(autoscale))
	} else if belowMin {
		a.setStatus(ctx, group.ID, db.GroupStatusERROR)
	}
	a.svc.publishUpdated(ctx, group.ID)
}

func filterHealthy(rows []db.ListGroupServersForScalerRow, m livestatus.RuntimeMap) []db.ListGroupServersForScalerRow {
	var out []db.ListGroupServersForScalerRow
	for _, s := range rows {
		if !livestatus.IsGroupMemberUnhealthy(s.ID, s.NodeID, string(s.Status), m) {
			out = append(out, s)
		}
	}
	return out
}

func (a *AutoScaler) filterHealthyWithReadiness(ctx context.Context, rows []db.ListGroupServersForScalerRow, m livestatus.RuntimeMap) []db.ListGroupServersForScalerRow {
	base := filterHealthy(rows, m)
	if a == nil || a.svc == nil || (a.svc.aero == nil && a.svc.readinessLookup == nil) {
		return base
	}
	out := make([]db.ListGroupServersForScalerRow, 0, len(base))
	for _, s := range base {
		if snap, ok := a.svc.getServerReadiness(ctx, s.ID); ok && snap.State == servers.ReadinessStateFailed {
			continue
		}
		out = append(out, s)
	}
	return out
}

func countOnConnectedNodes(rows []db.ListGroupServersForScalerRow, m livestatus.RuntimeMap) int {
	count := 0
	for _, s := range rows {
		if m.RuntimeFor(s.NodeID).NodeConnected {
			count++
		}
	}
	return count
}

func hasLiveRunningMember(rows []db.ListGroupServersForScalerRow, m livestatus.RuntimeMap) bool {
	for _, s := range rows {
		if livestatus.ComputeWithRuntime(s.ID, s.NodeID, string(s.Status), m.RuntimeFor(s.NodeID)) == types.ServerStatus_SERVER_STATUS_RUNNING {
			return true
		}
	}
	return false
}

func findHealCandidate(rows []db.ListGroupServersForScalerRow) *db.ListGroupServersForScalerRow {
	for _, s := range rows {
		st := string(s.Status)
		if st == "CRASHED" || st == "ERROR" {
			cp := s
			return &cp
		}
	}
	return nil
}

func aggregateStats(healthy []db.ListGroupServersForScalerRow) (players, capacity, nonEmpty int) {
	for _, s := range healthy {
		players += int(s.CurrentPlayers)
		cap := int(s.MaxPlayers)
		if cap < 1 {
			cap = 1
		}
		capacity += cap
		if s.CurrentPlayers > 0 {
			nonEmpty++
		}
	}
	return players, capacity, nonEmpty
}

func stuckThresholdForStatus(status db.ServerStatus) (time.Duration, bool) {
	switch status {
	case db.ServerStatusSTOPPING:
		return stuckStoppingThreshold, true
	case db.ServerStatusSTARTING:
		return stuckStartingThreshold, true
	case db.ServerStatusPROVISIONING:
		return stuckProvisioningThreshold, true
	case db.ServerStatusRESTARTING:
		return stuckRestartingThreshold, true
	default:
		return 0, false
	}
}

func (a *AutoScaler) recoverStuckTransitionalMembers(
	ctx context.Context,
	groupID string,
	autoscale []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
	now time.Time,
) {
	for i := range autoscale {
		if next, recovered := a.recoverSingleTransitionalMember(ctx, groupID, autoscale[i], runtimeMap, now); recovered {
			autoscale[i].Status = next
		}
	}
}

func isLiveRunningStartup(srv db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) bool {
	if srv.Status != db.ServerStatusSTARTING && srv.Status != db.ServerStatusRESTARTING {
		return false
	}
	return livestatus.ComputeWithRuntime(srv.ID, srv.NodeID, string(srv.Status), runtimeMap.RuntimeFor(srv.NodeID)) == types.ServerStatus_SERVER_STATUS_RUNNING
}

func (a *AutoScaler) recoverSingleTransitionalMember(
	ctx context.Context,
	groupID string,
	srv db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
	now time.Time,
) (db.ServerStatus, bool) {
	threshold, transitional := stuckThresholdForStatus(srv.Status)
	if !transitional {
		a.clearTransitionalState(srv.ID)
		return "", false
	}
	if isLiveRunningStartup(srv, runtimeMap) {
		if srv.CurrentPlayers > 0 || !runtimeMap.IsReportedStarting(srv.ID, srv.NodeID) {
			a.clearTransitionalState(srv.ID)
			return "", false
		}
		threshold = stuckStartingWithProcessThreshold
	}
	if srv.Status == db.ServerStatusSTOPPING && srv.CurrentPlayers > 0 {
		return "", false
	}
	elapsed := a.recordTransitionalObserved(srv.ID, srv.Status, now)
	if elapsed < threshold {
		return "", false
	}
	nextStatus := db.ServerStatusERROR
	if srv.Status == db.ServerStatusSTOPPING && livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap) {
		nextStatus = db.ServerStatusSTOPPED
	}
	a.svc.log.Warn("Recovering group server stuck in transitional status",
		"source", "groups", "groupId", groupID, "serverId", srv.ID,
		"stuckStatus", srv.Status, "nextStatus", nextStatus, "elapsed", elapsed.Round(time.Second))
	if err := a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: nextStatus}); err != nil {
		return "", false
	}
	a.clearTransitionalState(srv.ID)
	return nextStatus, true
}

func (a *AutoScaler) clearTransitionalState(serverID string) {
	a.mu.Lock()
	delete(a.transitionalSince, serverID)
	a.mu.Unlock()
}

func (a *AutoScaler) recordTransitionalObserved(serverID string, status db.ServerStatus, now time.Time) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.transitionalSince == nil {
		a.transitionalSince = map[string]transitionalState{}
	}
	if len(a.transitionalSince) > transitionalPruneThreshold {
		for id, st := range a.transitionalSince {
			if now.Sub(st.since) > transitionalStaleEntryAge {
				delete(a.transitionalSince, id)
			}
		}
	}
	prev, ok := a.transitionalSince[serverID]
	if !ok || prev.status != status {
		a.transitionalSince[serverID] = transitionalState{status: status, since: now}
		return 0
	}
	return now.Sub(prev.since)
}

func patchScalingLastScaleEvent(raw []byte, fallback ScalingConfig, event GroupScaleEvent) []byte {
	if len(raw) > 0 {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) == nil && doc != nil {
			doc["lastScaleEvent"] = event
			if out, err := json.Marshal(doc); err == nil {
				return out
			}
		}
	}
	fallback.LastScaleEvent = &event
	return marshalScaling(fallback)
}

func (a *AutoScaler) persistScaleEvent(ctx context.Context, groupID string, scaling ScalingConfig, event GroupScaleEvent) {
	a.svc.withGroupScalingLock(groupID, func() {
		raw, err := a.svc.q.GetServerGroupScaling(ctx, groupID)
		if err != nil {
			raw = nil
		}
		updated := patchScalingLastScaleEvent(raw, scaling, event)
		_ = a.svc.q.UpdateServerGroupScaling(ctx, db.UpdateServerGroupScalingParams{
			ID: groupID, Scaling: updated,
		})
	})
	a.svc.publishUpdated(ctx, groupID)
}

// setStatus changes the group status, except while a person has paused the group.
func (a *AutoScaler) setStatus(ctx context.Context, groupID string, status db.GroupStatus) {
	_ = a.svc.q.UpdateServerGroupStatusUnlessPaused(ctx, db.UpdateServerGroupStatusUnlessPausedParams{ID: groupID, Status: status})
}

// mayStillScale re-reads the group, so that a pause, drain or rollout that started
// in the meantime stops the creation of more servers.
func (a *AutoScaler) mayStillScale(ctx context.Context, groupID string) bool {
	row, err := a.svc.q.GetServerGroupByID(ctx, groupID)
	if err != nil {
		return false
	}
	return row.Status != db.GroupStatusPAUSED && !HasActiveCapacityDrain(row.Scaling) && ParseTemplateDeploy(row.TemplateDeploy).Rollout == nil
}

func (a *AutoScaler) setGroupCapacityStatus(ctx context.Context, groupID string, scaling ScalingConfig, healthyCount, totalMembers int) {
	belowMin := scaling.Enabled && scaling.MinInstances > 0 && healthyCount < scaling.MinInstances
	if belowMin {
		desired := scaling.MinInstances
		a.recordCapacityError(ctx, groupID, scaling,
			fmt.Sprintf("Below minimum capacity: %d healthy, min %d", healthyCount, scaling.MinInstances),
			healthyCount, desired)
		return
	}
	if scaling.Enabled && healthyCount == 0 && totalMembers > 0 {
		return
	}
	a.setStatus(ctx, groupID, db.GroupStatusACTIVE)
}

func (a *AutoScaler) recordCapacityError(ctx context.Context, groupID string, scaling ScalingConfig, msg string, healthyCount, desired int) {
	a.persistScaleEvent(ctx, groupID, scaling, GroupScaleEvent{
		At: time.Now().UTC().Format(time.RFC3339), Action: "error",
		Message: msg, CurrentInstances: &healthyCount, DesiredInstances: &desired,
	})
	a.setStatus(ctx, groupID, db.GroupStatusERROR)
}

func (a *AutoScaler) healUnhealthyMember(ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, nodeSel *nodes.NodeSelectorOptions, unhealthy db.ListGroupServersForScalerRow, healthyCount, totalMembers int) {
	if !a.mayStillScale(ctx, group.ID) {
		return
	}
	if tripped, maxHeals, window := a.checkAndRecordHealAttempt(group.ID, scaling, a.now()); tripped {
		a.openHealCircuit(ctx, group.ID, scaling, maxHeals, window, healthyCount)
		return
	}
	// While the old row stays, every pass would add another replacement.
	if delErr := a.svc.servers.Delete(ctx, unhealthy.ID, true); delErr != nil && delErr.Code != "NOT_FOUND" {
		a.dropLastHealAttempt(group.ID)
		a.svc.log.Warn("Could not remove an unhealthy server, retrying before replacing it",
			"source", "groups", "groupId", group.ID, "serverId", unhealthy.ID, "error", delErr.Message)
		return
	}
	a.setStatus(ctx, group.ID, db.GroupStatusSCALING)
	provision, err := a.svc.ResolveProvisionForGroup(ctx, group)
	if err != nil {
		a.recordCapacityError(ctx, group.ID, scaling, "Heal failed (provision): "+err.Error(), healthyCount, scaling.MinInstances)
		return
	}
	nodeID, err := a.svc.nodes.SelectNode(ctx, int(provision.Memory), nodeSel, provision.Cores)
	if err != nil || nodeID == "" {
		msg := "Heal failed: no eligible node"
		if err != nil {
			msg = "Heal failed (node selection): " + err.Error()
		}
		a.recordCapacityError(ctx, group.ID, scaling, msg, healthyCount, scaling.MinInstances)
		return
	}
	healName := fmt.Sprintf("%s-%s-heal", group.Name, strconv.FormatInt(time.Now().UnixMilli(), 36))
	if _, createErr := a.svc.CreateGroupManagedServer(ctx, group, healName, nodeID); createErr != nil {
		msg := "Heal failed: failed to create replacement server"
		if createErr.Message != "" {
			msg = "Heal failed: " + createErr.Message
		}
		a.recordCapacityError(ctx, group.ID, scaling, msg, healthyCount, scaling.MinInstances)
		return
	}
	a.setGroupCapacityStatus(ctx, group.ID, scaling, healthyCount+1, totalMembers)
	a.svc.publishUpdated(ctx, group.ID)
}

func (a *AutoScaler) handleCapacityDrain(ctx context.Context, group db.ListServerGroupsForScalerRow, drain CapacityDrainState, servers, onPeerPanel []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap) {
	if !a.svc.IsCapacityDrainStillActive(ctx, group.ID, drain.StartedAt) {
		return
	}
	groupManaged := make([]db.ListGroupServersForScalerRow, 0)
	for _, s := range servers {
		if s.ManagementType == db.ServerManagementTypeGROUP {
			groupManaged = append(groupManaged, s)
		}
	}
	if len(groupManaged) == 0 {
		a.svc.ClearCapacityDrain(ctx, group.ID, drain.StartedAt, GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "scale_down",
			Message: "Capacity drain complete - all ephemeral group servers removed",
		})
		a.svc.publishUpdated(ctx, group.ID)
		return
	}
	for _, srv := range groupManaged {
		// Players on another panel's node cannot be moved from here, so wait
		// until they have left.
		if srv.CurrentPlayers > 0 && findScalerServerByID(onPeerPanel, srv.ID) != nil {
			continue
		}
		if livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap) {
			_ = a.svc.servers.Delete(ctx, srv.ID, true)
			a.svc.publishUpdated(ctx, group.ID)
			return
		}
		if srv.CurrentPlayers == 0 && srv.NodeID != "" && string(srv.Status) != "STOPPING" && string(srv.Status) != "STOPPED" {
			stopping := db.ServerStatusSTOPPING
			_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: stopping})
			res := a.svc.nodes.RequestNodeControl(ctx, srv.NodeID, controls.StopServer(srv.ID), 15*time.Second, true)
			if res == nil || !res.Success {
				a.svc.log.Warn("Capacity drain stop RPC failed, reverting server status",
					"source", "groups", "groupId", group.ID, "serverId", srv.ID, "previousStatus", srv.Status)
				_ = a.svc.q.UpdateServerStatusOnly(ctx, db.UpdateServerStatusOnlyParams{ID: srv.ID, Status: srv.Status})
				continue
			}
			return
		}
	}
	occupied := make([]db.ListGroupServersForScalerRow, 0)
	for _, srv := range groupManaged {
		if srv.CurrentPlayers > 0 && !livestatus.IsServerLiveStopped(srv.ID, srv.NodeID, string(srv.Status), runtimeMap) {
			occupied = append(occupied, srv)
		}
	}
	if len(occupied) == 0 {
		return
	}
	a.mu.Lock()
	lastEvac := a.lastEvacuateAt[group.ID]
	a.mu.Unlock()
	if time.Since(lastEvac) < drainOnlyEvaluationPeriodSec*time.Second {
		return
	}
	ownerID := ""
	if group.OwnerID != nil {
		ownerID = *group.OwnerID
	}
	stillActive := func(c context.Context) bool {
		return a.svc.IsCapacityDrainStillActive(c, group.ID, drain.StartedAt)
	}
	// Go through all of them: players who cannot be moved off one server must not
	// hold up the others.
	stuck, firstReason := 0, ""
	for _, target := range occupied {
		result := a.svc.EvacuateOccupiedDrainServer(ctx, struct {
			ServerID, GroupID, GroupType, OwnerID string
			CapacityDrain                         CapacityDrainState
			IsDrainStillActive                    func(context.Context) bool
		}{
			ServerID: target.ID, GroupID: group.ID, GroupType: string(group.Type), OwnerID: ownerID,
			CapacityDrain: drain, IsDrainStillActive: stillActive,
		})
		if result.Kind == "cancelled" {
			return
		}
		reason := ""
		switch result.Kind {
		case "waiting_lobby":
			reason = "no lobby group can take the players"
		case "passive":
			reason = "the players could not be moved: " + result.Reason
		}
		if reason != "" {
			if stuck == 0 {
				firstReason = target.Name + ": " + reason
			}
			stuck++
		}
	}
	a.mu.Lock()
	a.lastEvacuateAt[group.ID] = time.Now()
	a.mu.Unlock()
	if stuck > 0 {
		if stuck > 1 {
			firstReason = fmt.Sprintf("%s (and %d more)", firstReason, stuck-1)
		}
		a.persistScaleEvent(ctx, group.ID, parseScalingJSON(group.Scaling), GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "warning",
			Message: "Drain is waiting for players to leave. " + firstReason,
		})
	}
}

func (a *AutoScaler) reclaimEmptyStoppedMembers(ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, autoscale []db.ListGroupServersForScalerRow, runtimeMap livestatus.RuntimeMap, healthyCount, desired int) {
	cleaned, failed := a.svc.reclaimStaleMembers(ctx, group.ID, autoscale, runtimeMap)
	if cleaned > 0 {
		a.mu.Lock()
		a.lastScaleActionAt[group.ID] = time.Now()
		a.mu.Unlock()
		a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
			At: time.Now().UTC().Format(time.RFC3339), Action: "scale_down",
			Message:          "Reclaimed empty stopped server(s)",
			CurrentInstances: &healthyCount, DesiredInstances: &desired,
		})
	}
	if failed > 0 {
		a.runCapacityDegradationCheckWithMembers(ctx, group, scaling, autoscale, runtimeMap, failed)
	}
}

func (a *AutoScaler) runCapacityDegradationCheck(ctx context.Context, group db.ListServerGroupsForScalerRow, scaling ScalingConfig, reclaimFailed int) {
	includeStandalone := false
	rows, err := a.svc.q.ListGroupServersForScaler(ctx, db.ListGroupServersForScalerParams{
		GroupID:           &group.ID,
		IncludeStandalone: &includeStandalone,
	})
	if err != nil {
		return
	}
	if err := a.svc.nodes.RefreshPeers(ctx); err != nil {
		return
	}
	runtimeMap := servers.BuildRuntimeMap(a.svc.nodes)
	autoscale := filterGroupManagedMembers(rows)
	a.runCapacityDegradationCheckWithMembers(ctx, group, scaling, autoscale, runtimeMap, reclaimFailed)
}

func (a *AutoScaler) runCapacityDegradationCheckWithMembers(
	ctx context.Context,
	group db.ListServerGroupsForScalerRow,
	scaling ScalingConfig,
	autoscale []db.ListGroupServersForScalerRow,
	runtimeMap livestatus.RuntimeMap,
	reclaimFailed int,
) {
	awaitingNode, onPeerPanel, err := a.svc.membersOnOfflineNodes(ctx, autoscale, runtimeMap)
	if err != nil {
		return
	}
	healthyCount := len(filterHealthy(autoscale, runtimeMap)) + len(awaitingNode) + len(onPeerPanel)
	staleRemaining := countReclaimableStaleMembers(autoscale, runtimeMap)
	decision := decideCapacityDegradation(capacityDegradationInput{
		ScalingEnabled: scaling.Enabled,
		MinInstances:   scaling.MinInstances,
		TotalMembers:   len(autoscale),
		HealthyCount:   healthyCount,
		ReclaimFailed:  reclaimFailed,
		StaleRemaining: staleRemaining,
	})
	if decision.Action == "" {
		return
	}
	desired := scaling.MinInstances
	if desired < healthyCount {
		desired = healthyCount
	}
	a.persistScaleEvent(ctx, group.ID, scaling, GroupScaleEvent{
		At:               time.Now().UTC().Format(time.RFC3339),
		Action:           decision.Action,
		Message:          decision.Message,
		CurrentInstances: &healthyCount,
		DesiredInstances: &desired,
	})
	if decision.SetErrorStatus {
		a.setStatus(ctx, group.ID, db.GroupStatusERROR)
	}
}

func (a *AutoScaler) recordCreateFailure(ctx context.Context, groupID string, scaling ScalingConfig, healthyCount, desired int, createErr *common.ServiceError) {
	a.mu.Lock()
	a.consecutiveCreateFailures[groupID]++
	failures := a.consecutiveCreateFailures[groupID]
	a.mu.Unlock()
	msg := "Failed to create server"
	if createErr != nil && createErr.Message != "" {
		msg = "Failed to create server: " + createErr.Message
	}
	a.persistScaleEvent(ctx, groupID, scaling, GroupScaleEvent{
		At: time.Now().UTC().Format(time.RFC3339), Action: "error",
		Message: msg, CurrentInstances: &healthyCount, DesiredInstances: &desired,
	})
	if failures >= maxConsecutiveCreateFailures {
		_ = a.svc.q.UpdateServerGroupStatus(ctx, db.UpdateServerGroupStatusParams{ID: groupID, Status: db.GroupStatusPAUSED})
		a.mu.Lock()
		delete(a.consecutiveCreateFailures, groupID)
		a.mu.Unlock()
	} else {
		a.setStatus(ctx, groupID, db.GroupStatusERROR)
	}
}
