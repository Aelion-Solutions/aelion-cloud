package nodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/updater"
	servicespb "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/services"
	pkgupdater "github.com/Aelion-Solutions/aelion-cloud/pkg/updater"
)

const (
	daemonUpdateRPCTimeout     = 120 * time.Second
	postUpdateReconnectTimeout = 5 * time.Minute
	postUpdatePollInterval     = 2 * time.Second
)

// TriggerNodeUpdateInput describes POST /api/nodes/{id}/update options.
type TriggerNodeUpdateInput struct {
	Channel       string `json:"channel,omitempty"`
	TargetVersion string `json:"targetVersion,omitempty"`
	DrainFirst    bool   `json:"drainFirst,omitempty"`
	DryRun        bool   `json:"dryRun,omitempty"`

	// Optional test hooks for deterministic reconnect watcher tests.
	ReconnectTimeout time.Duration `json:"-"`
	PollInterval     time.Duration `json:"-"`
}

// NodeUpdateResult is returned by POST /api/nodes/{id}/update.
type NodeUpdateResult struct {
	NodeID             string `json:"nodeId"`
	NodeName           string `json:"nodeName"`
	CurrentVersion     string `json:"currentVersion"`
	TargetVersion      string `json:"targetVersion"`
	Channel            string `json:"channel"`
	UpdateAvailable    bool   `json:"updateAvailable"`
	ReleaseURL         string `json:"releaseUrl,omitempty"`
	ArchiveName        string `json:"archiveName,omitempty"`
	VerifiedSignature  bool   `json:"verifiedSignature"`
	VerifiedChecksum   bool   `json:"verifiedChecksum"`
	DryRun             bool   `json:"dryRun"`
	Applied            bool   `json:"applied"`
	RestartScheduled   bool   `json:"restartScheduled"`
	DrainedFirst       bool   `json:"drainedFirst"`
	AutoUndrainPending bool   `json:"autoUndrainPending"`
	Status             string `json:"status"`
}

type daemonUpdateRPCPayload struct {
	CurrentVersion    string `json:"currentVersion"`
	TargetVersion     string `json:"targetVersion"`
	Channel           string `json:"channel"`
	UpdateAvailable   bool   `json:"updateAvailable"`
	ReleaseURL        string `json:"releaseUrl"`
	ArchiveName       string `json:"archiveName"`
	VerifiedSignature bool   `json:"verifiedSignature"`
	VerifiedChecksum  bool   `json:"verifiedChecksum"`
	DryRun            bool   `json:"dryRun"`
	Applied           bool   `json:"applied"`
	RestartScheduled  bool   `json:"restartScheduled"`
	Status            string `json:"status"`
}

// FleetUpdateStatuses builds the per-node daemon version matrix included in
// GET /api/system/update-status.
func (s *Service) FleetUpdateStatuses(ctx context.Context, latestVersion string) ([]updater.NodeUpdateStatus, error) {
	if s == nil || s.q == nil {
		return []updater.NodeUpdateStatus{}, nil
	}
	nodeRows, err := s.q.ListNodes(ctx)
	if err != nil {
		return nil, err
	}
	hwByNode := make(map[string]db.NodeHardware)
	if hwRows, hwErr := s.q.ListNodeHardware(ctx); hwErr == nil {
		for _, hw := range hwRows {
			hwByNode[hw.NodeID] = hw
		}
	}
	var connections map[string]*Connection
	if s.manager != nil {
		connections = s.manager.Connections()
	}

	out := make([]updater.NodeUpdateStatus, 0, len(nodeRows))
	for _, n := range nodeRows {
		conn := connections[n.ID]
		currentVersion := ""
		if conn != nil && strings.TrimSpace(conn.DaemonVersion) != "" {
			currentVersion = strings.TrimSpace(conn.DaemonVersion)
		} else if hw, ok := hwByNode[n.ID]; ok && hw.DaemonVersion != nil {
			currentVersion = strings.TrimSpace(*hw.DaemonVersion)
		}
		updateAvail := currentVersion != "" && latestVersion != "" && pkgupdater.IsNewer(currentVersion, latestVersion)
		out = append(out, updater.NodeUpdateStatus{
			NodeID:          n.ID,
			NodeName:        n.Name,
			Status:          liveStatus(n.Status, conn != nil),
			CurrentVersion:  currentVersion,
			LatestVersion:   latestVersion,
			UpdateAvailable: updateAvail,
		})
	}
	return out, nil
}

func isValidNodeUpdateVersion(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 128 || strings.Contains(s, "..") {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r == '.', r == '-', r == '_', r == '+':
		default:
			return false
		}
	}
	return true
}

// requireEmptyOfGroupServers refuses to go on while a drain has left group servers on
// the node, because restarting the daemon ends them together with their players.
func (s *Service) requireEmptyOfGroupServers(ctx context.Context, nodeID string) *common.ServiceError {
	srvs, err := s.listNodeServers(ctx, nodeID)
	if err != nil {
		return common.Err("Failed to list servers on node", "FETCH_ERROR")
	}
	left := 0
	for _, srv := range srvs {
		if srv.ManagementType == db.ServerManagementTypeGROUP {
			left++
		}
	}
	if left == 0 {
		return nil
	}
	return common.Err(fmt.Sprintf(
		"The node was not updated, because %d group server(s) could not be moved to another node in time. Free up another node, or drain this one first",
		left), "DRAIN_INCOMPLETE")
}

// TriggerDaemonUpdate validates input, optionally orchestrates an R4 node drain
// before upgrading, dispatches trigger_daemon_update over the daemon session,
// and auto-undrains the node once the daemon reconnects on the new version.
func (s *Service) TriggerDaemonUpdate(ctx context.Context, id string, input TriggerNodeUpdateInput, evac DrainEvacuator) (*NodeUpdateResult, *common.ServiceError) {
	channel := strings.TrimSpace(input.Channel)
	if channel != "" {
		parsed, err := pkgupdater.ParseChannel(channel)
		if err != nil {
			return nil, common.Err("Invalid channel: must be stable, rc, or nightly", "VALIDATION_ERROR")
		}
		channel = string(parsed)
	}
	targetVersion := strings.TrimSpace(input.TargetVersion)
	if targetVersion != "" && !isValidNodeUpdateVersion(targetVersion) {
		return nil, common.Err("Invalid targetVersion format", "VALIDATION_ERROR")
	}

	node, err := s.q.GetNodeByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, common.Err("Node not found", "NOT_FOUND")
		}
		return nil, common.Err("Failed to load node", "FETCH_ERROR")
	}

	if s.manager == nil || !s.manager.IsNodeConnected(id) {
		return nil, common.Err("Node is not connected", "NOT_CONNECTED")
	}

	prevVersion := s.resolveCurrentDaemonVersion(ctx, id)
	wasDraining := node.IsDraining
	drainedByUs := false

	if input.DrainFirst && !input.DryRun {
		if _, drainErr := s.Drain(ctx, id, DrainOptions{
			Reason:              "Daemon update in progress",
			StopStandalone:      false,
			GraceTimeoutSeconds: defaultNodeDrainGraceSec,
			Sync:                true,
		}, evac); drainErr != nil {
			return nil, drainErr
		}
		drainedByUs = true
		if svcErr := s.requireEmptyOfGroupServers(ctx, id); svcErr != nil {
			if !wasDraining {
				_, _ = s.StopDrain(context.WithoutCancel(ctx), id)
			}
			return nil, svcErr
		}
	}

	triggeredAt := time.Now()
	rpcReq := &servicespb.TriggerDaemonUpdateRequest{
		DryRun: input.DryRun,
	}
	if channel != "" {
		rpcReq.Channel = &channel
	}
	if targetVersion != "" {
		rpcReq.TargetVersion = &targetVersion
	}

	res := s.manager.RequestNodeControl(ctx, id, controls.TriggerDaemonUpdate(rpcReq), daemonUpdateRPCTimeout, false)
	if res == nil {
		if drainedByUs && !wasDraining {
			_, _ = s.StopDrain(context.WithoutCancel(ctx), id)
		}
		return nil, common.Err("Node is unavailable for daemon update", "NOT_CONNECTED")
	}
	if !res.Success {
		if drainedByUs && !wasDraining {
			_, _ = s.StopDrain(context.WithoutCancel(ctx), id)
		}
		msg := res.Error
		if msg == "" {
			msg = "Daemon update failed"
		}
		return nil, common.Err(msg, "UPDATE_FAILED")
	}

	var parsed daemonUpdateRPCPayload
	if len(res.Data) > 0 {
		_ = json.Unmarshal(res.Data, &parsed)
	}
	curVer := parsed.CurrentVersion
	if curVer == "" {
		curVer = prevVersion
	}
	autoUndrainPending := false
	if drainedByUs {
		if parsed.Applied || parsed.RestartScheduled {
			autoUndrainPending = true
			timeout := input.ReconnectTimeout
			if timeout <= 0 {
				timeout = postUpdateReconnectTimeout
			}
			poll := input.PollInterval
			if poll <= 0 {
				poll = postUpdatePollInterval
			}
			go s.watchPostUpdateReconnectAndUndrain(id, curVer, parsed.TargetVersion, triggeredAt, timeout, poll)
		} else if !wasDraining {
			_, _ = s.StopDrain(context.WithoutCancel(ctx), id)
		}
	}

	return &NodeUpdateResult{
		NodeID:             node.ID,
		NodeName:           node.Name,
		CurrentVersion:     curVer,
		TargetVersion:      parsed.TargetVersion,
		Channel:            parsed.Channel,
		UpdateAvailable:    parsed.UpdateAvailable,
		ReleaseURL:         parsed.ReleaseURL,
		ArchiveName:        parsed.ArchiveName,
		VerifiedSignature:  parsed.VerifiedSignature,
		VerifiedChecksum:   parsed.VerifiedChecksum,
		DryRun:             input.DryRun,
		Applied:            parsed.Applied,
		RestartScheduled:   parsed.RestartScheduled,
		DrainedFirst:       drainedByUs,
		AutoUndrainPending: autoUndrainPending,
		Status:             parsed.Status,
	}, nil
}

func (s *Service) resolveCurrentDaemonVersion(ctx context.Context, nodeID string) string {
	if s.manager != nil {
		if conn := s.manager.GetConnection(nodeID); conn != nil && strings.TrimSpace(conn.DaemonVersion) != "" {
			return strings.TrimSpace(conn.DaemonVersion)
		}
	}
	if hw, err := s.q.GetNodeHardwareByNodeID(ctx, nodeID); err == nil && hw.DaemonVersion != nil {
		return strings.TrimSpace(*hw.DaemonVersion)
	}
	return ""
}

func (s *Service) watchPostUpdateReconnectAndUndrain(
	nodeID, prevVersion, targetVersion string,
	triggeredAt time.Time,
	timeout, pollInterval time.Duration,
) {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	sawDisconnect := false
	for {
		if time.Now().After(deadline) {
			s.log.Warn("Timed out waiting for daemon reconnect after update; node remains draining",
				"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "targetVersion", sanitizeDrainLog(targetVersion))
			return
		}
		<-ticker.C

		conn := s.manager.GetConnection(nodeID)
		if conn == nil {
			sawDisconnect = true
			continue
		}

		reconnected := sawDisconnect || conn.ConnectedAt.After(triggeredAt)
		if !reconnected {
			continue
		}

		ver := strings.TrimSpace(conn.DaemonVersion)
		versionMatches := false
		switch {
		case targetVersion != "" && ver != "":
			versionMatches = pkgupdater.NormalizeVersion(ver) == pkgupdater.NormalizeVersion(targetVersion) ||
				pkgupdater.IsNewer(prevVersion, ver)
		case prevVersion != "" && ver != "":
			versionMatches = pkgupdater.IsNewer(prevVersion, ver)
		default:
			versionMatches = sawDisconnect
		}
		if !versionMatches {
			continue
		}

		undrainCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, svcErr := s.StopDrain(undrainCtx, nodeID)
		cancel()
		if svcErr != nil {
			s.log.Warn("Auto-undrain after daemon update failed",
				"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "error", sanitizeDrainLog(svcErr.Message))
			return
		}
		s.log.Info("Auto-undrained node after daemon reconnected on upgraded version",
			"source", "nodes", "nodeId", sanitizeDrainLog(nodeID), "version", sanitizeDrainLog(ver))
		return
	}
}
