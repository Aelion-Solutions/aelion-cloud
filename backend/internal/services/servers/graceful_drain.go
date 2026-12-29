package servers

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

const (
	defaultGracefulCountdownSec = 30
	maxGracefulCountdownSec     = 300
	defaultDrainGraceTimeoutSec = 15
	defaultDrainPollInterval    = 1 * time.Second
	maxDrainMessageLen          = 200
)

// GracefulDrainOptions configures a player-aware graceful stop or restart (F8).
type GracefulDrainOptions struct {
	GracefulDrain    bool   `json:"gracefulDrain"`
	CountdownSeconds *int   `json:"countdownSeconds,omitempty"`
	TransferGroupID  string `json:"transferGroupId,omitempty"`
	Message          string `json:"message,omitempty"`

	// Test hooks (zero values use production defaults).
	GraceTimeout time.Duration                                    `json:"-"`
	PollInterval time.Duration                                    `json:"-"`
	SleepFunc    func(ctx context.Context, d time.Duration) error `json:"-"`
}

// GracefulDrainPlayer identifies an online player reported by Aero.
type GracefulDrainPlayer struct {
	UUID string
	Name string
}

// GracefulDrainBridge decouples servers.LifecycleService from services/aero
// (preventing circular imports) for fleet-draining notifications, player
// listing, fallback lobby discovery, and player transfer.
type GracefulDrainBridge interface {
	PushFleetNotify(ctx context.Context, event FleetNotifyEvent)
	ListPlayers(ctx context.Context, serverID string) ([]GracefulDrainPlayer, error)
	TransferPlayer(ctx context.Context, serverID, playerUUID, targetGroupID string) error
	FindFallbackLobbyGroup(ctx context.Context, ownerID, excludeGroupID string) (string, error)
}

// GracefulDrainBroadcaster is optionally implemented by a GracefulDrainBridge
// to deliver rich Aero /v1/broadcast countdown notices (title/actionbar/chat)
// before falling back to raw daemon console commands.
type GracefulDrainBroadcaster interface {
	BroadcastCountdown(ctx context.Context, serverID, broadcastType, message, subtitle string) error
}

var drainLogSanitizer = strings.NewReplacer("\r", "", "\n", "")

func sanitizeDrainText(s string) string {
	cleaned := strings.TrimSpace(drainLogSanitizer.Replace(s))
	if len(cleaned) > maxDrainMessageLen {
		cleaned = cleaned[:maxDrainMessageLen]
	}
	return cleaned
}

func resolveCountdownSeconds(opt *int) int {
	if opt == nil {
		return defaultGracefulCountdownSec
	}
	v := *opt
	if v < 0 {
		return 0
	}
	if v > maxGracefulCountdownSec {
		return maxGracefulCountdownSec
	}
	return v
}

// computeCountdownMilestones returns descending warning checkpoints (e.g. 30, 10, 5)
// clamped to <= countdownSeconds, plus countdownSeconds itself when > 0.
func computeCountdownMilestones(countdownSeconds int) []int {
	if countdownSeconds <= 0 {
		return nil
	}
	seen := map[int]struct{}{countdownSeconds: {}}
	out := []int{countdownSeconds}
	for _, cp := range []int{30, 10, 5} {
		if cp < countdownSeconds {
			if _, ok := seen[cp]; !ok {
				seen[cp] = struct{}{}
				out = append(out, cp)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] > out[j] })
	return out
}

func formatDrainBroadcastCommand(software db.ServerSoftware, message string, seconds int) string {
	safeMsg := sanitizeDrainText(message)
	if safeMsg == "" {
		safeMsg = "Server is shutting down"
	}
	text := fmt.Sprintf("%s (%ds)", safeMsg, seconds)
	switch software {
	case db.ServerSoftwareBUNGEECORD:
		return "alert " + text
	case db.ServerSoftwareVELOCITY:
		return "say " + text
	default:
		return "say " + text
	}
}

// SetGracefulDrainBridge attaches the Aero bridge used during graceful stop/restart.
func (s *LifecycleService) SetGracefulDrainBridge(bridge GracefulDrainBridge) {
	s.drainMu.Lock()
	s.drainBridge = bridge
	s.drainMu.Unlock()
}

func (s *LifecycleService) getGracefulDrainBridge() GracefulDrainBridge {
	s.drainMu.RLock()
	b := s.drainBridge
	s.drainMu.RUnlock()
	return b
}

// IsGracefullyDraining reports whether serverID is currently in a graceful
// stop/restart drain window.
func (s *LifecycleService) IsGracefullyDraining(serverID string) bool {
	s.drainMu.RLock()
	_, ok := s.draining[serverID]
	s.drainMu.RUnlock()
	return ok
}

func (s *LifecycleService) markGracefullyDraining(serverID string) bool {
	s.drainMu.Lock()
	defer s.drainMu.Unlock()
	if s.draining == nil {
		s.draining = make(map[string]struct{})
	}
	if _, exists := s.draining[serverID]; exists {
		return false
	}
	s.draining[serverID] = struct{}{}
	return true
}

func (s *LifecycleService) unmarkGracefullyDraining(serverID string) {
	s.drainMu.Lock()
	delete(s.draining, serverID)
	s.drainMu.Unlock()
}

// StartGracefulAction marks the server as draining synchronously, pushes the
// Aero fleet-draining notice, and executes the countdown/evacuation/action
// sequence asynchronously so REST callers do not block on multi-second drains.
func (s *LifecycleService) StartGracefulAction(ctx context.Context, server db.Server, action LifecycleAction, opts GracefulDrainOptions) (string, *common.ServiceError) {
	if action != ActionStop && action != ActionRestart {
		return "", common.Err("Graceful drain is only supported for stop and restart actions", "INVALID_ACTION")
	}
	if !s.markGracefullyDraining(server.ID) {
		return "", common.Err("A graceful drain is already in progress for this server", "CONFLICT")
	}

	bridge := s.getGracefulDrainBridge()
	if bridge != nil {
		bridge.PushFleetNotify(ctx, FleetNotifyEvent{
			ID:      server.ID,
			Name:    server.Name,
			Status:  "draining",
			GroupID: server.GroupID,
			OwnerID: server.OwnerID,
		})
	}

	countdown := resolveCountdownSeconds(opts.CountdownSeconds)
	s.saveGracefulAction(ctx, server.ID, action, opts, countdown)
	graceTimeout := opts.GraceTimeout
	if graceTimeout <= 0 {
		graceTimeout = defaultDrainGraceTimeoutSec * time.Second
	}
	totalBudget := time.Duration(countdown)*time.Second + graceTimeout + 45*time.Second

	bgCtx, cancel := context.WithTimeout(context.Background(), totalBudget)
	go s.keepGracefulActionAlive(bgCtx, server.ID)
	go func() {
		defer cancel()
		defer s.unmarkGracefullyDraining(server.ID)
		_, _, svcErr := s.executeGracefulDrainBody(bgCtx, server, action, opts, bridge)
		if svcErr != nil {
			s.log.Warn("Graceful server action failed",
				"source", "server",
				"serverId", sanitizeDrainText(server.ID),
				"action", string(action),
				"code", svcErr.Code,
				"error", sanitizeDrainText(svcErr.Message))
		}
	}()

	return fmt.Sprintf("Server graceful %s initiated", action), nil
}

// PerformGracefulAction executes the complete player-aware graceful drain flow
// synchronously: mark unjoinable via Aero -> broadcast countdown warnings ->
// evacuate players via Aero -> wait up to grace timeout for 0 players ->
// execute daemon stop/restart.
func (s *LifecycleService) PerformGracefulAction(ctx context.Context, server db.Server, action LifecycleAction, opts GracefulDrainOptions) (string, types.ServerStatus, *common.ServiceError) {
	if action != ActionStop && action != ActionRestart {
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err("Graceful drain is only supported for stop and restart actions", "INVALID_ACTION")
	}
	if !s.markGracefullyDraining(server.ID) {
		return "", types.ServerStatus_SERVER_STATUS_UNSPECIFIED, common.Err("A graceful drain is already in progress for this server", "CONFLICT")
	}
	defer s.unmarkGracefullyDraining(server.ID)

	bridge := s.getGracefulDrainBridge()
	if bridge != nil {
		bridge.PushFleetNotify(ctx, FleetNotifyEvent{
			ID:      server.ID,
			Name:    server.Name,
			Status:  "draining",
			GroupID: server.GroupID,
			OwnerID: server.OwnerID,
		})
	}
	return s.executeGracefulDrainBody(ctx, server, action, opts, bridge)
}

func (s *LifecycleService) executeGracefulDrainBody(
	ctx context.Context,
	server db.Server,
	action LifecycleAction,
	opts GracefulDrainOptions,
	bridge GracefulDrainBridge,
) (string, types.ServerStatus, *common.ServiceError) {
	sleep := opts.SleepFunc
	if sleep == nil {
		sleep = sleepWithContext
	}
	countdown := resolveCountdownSeconds(opts.CountdownSeconds)
	msg := sanitizeDrainText(opts.Message)
	if msg == "" {
		if action == ActionRestart {
			msg = "Server is restarting"
		} else {
			msg = "Server is stopping"
		}
	}

	// 1. Broadcast countdown warnings at clamped milestones (e.g., 30s, 10s, 5s).
	// Prefer Aero /v1/broadcast (rich title/actionbar/chat) when supported by
	// the bridge, cleanly falling back to daemon console commands otherwise.
	broadcaster, _ := bridge.(GracefulDrainBroadcaster)
	milestones := computeCountdownMilestones(countdown)
	for i, remaining := range milestones {
		if ctx.Err() != nil {
			break
		}
		deliveredViaAero := false
		if broadcaster != nil {
			subtitle := fmt.Sprintf("In %ds", remaining)
			bType := "title"
			if remaining > 10 && i > 0 {
				bType = "actionbar"
			}
			if err := broadcaster.BroadcastCountdown(ctx, server.ID, bType, msg, subtitle); err == nil {
				deliveredViaAero = true
			}
		}
		if !deliveredViaAero && s.nodes != nil && server.NodeID != "" {
			cmd := formatDrainBroadcastCommand(server.Software, msg, remaining)
			s.nodes.SendConsoleCommand(ctx, server.NodeID, server.ID, cmd)
		}
		nextRemaining := 0
		if i+1 < len(milestones) {
			nextRemaining = milestones[i+1]
		}
		waitSec := remaining - nextRemaining
		if waitSec > 0 {
			if err := sleep(ctx, time.Duration(waitSec)*time.Second); err != nil {
				break
			}
		}
	}

	// 2. Evacuate online players via Aero to transferGroupId or fallback lobby.
	if bridge != nil && ctx.Err() == nil {
		s.evacuateServerPlayersForGracefulAction(ctx, server, opts, bridge, sleep)
	}

	// 3. Execute daemon stop/restart. From here on a panel restart must not repeat it.
	s.forgetGracefulAction(server.ID)
	return s.PerformAction(ctx, server, action)
}

func (s *LifecycleService) evacuateServerPlayersForGracefulAction(
	ctx context.Context,
	server db.Server,
	opts GracefulDrainOptions,
	bridge GracefulDrainBridge,
	sleep func(context.Context, time.Duration) error,
) {
	players, err := bridge.ListPlayers(ctx, server.ID)
	if err != nil || len(players) == 0 {
		return
	}

	targetGroupID := strings.TrimSpace(opts.TransferGroupID)
	if targetGroupID == "" && server.OwnerID != nil && strings.TrimSpace(*server.OwnerID) != "" {
		excludeGroupID := ""
		if server.GroupID != nil {
			excludeGroupID = strings.TrimSpace(*server.GroupID)
		}
		if lobbyID, lobbyErr := bridge.FindFallbackLobbyGroup(ctx, strings.TrimSpace(*server.OwnerID), excludeGroupID); lobbyErr == nil {
			targetGroupID = strings.TrimSpace(lobbyID)
		}
	}

	if targetGroupID != "" {
		for _, p := range players {
			if ctx.Err() != nil {
				return
			}
			if transferErr := bridge.TransferPlayer(ctx, server.ID, p.UUID, targetGroupID); transferErr != nil {
				s.log.Debug("Graceful drain player transfer failed",
					"source", "server",
					"serverId", sanitizeDrainText(server.ID),
					"playerUuid", sanitizeDrainText(p.UUID),
					"targetGroupId", sanitizeDrainText(targetGroupID),
					"error", sanitizeDrainText(transferErr.Error()))
			}
		}
	}

	graceTimeout := opts.GraceTimeout
	if graceTimeout <= 0 {
		graceTimeout = defaultDrainGraceTimeoutSec * time.Second
	}
	pollInterval := opts.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultDrainPollInterval
	}

	deadline := time.Now().Add(graceTimeout)
	for {
		remPlayers, listErr := bridge.ListPlayers(ctx, server.ID)
		if listErr != nil || len(remPlayers) == 0 {
			return
		}
		if !time.Now().Before(deadline) {
			return
		}
		wait := pollInterval
		if left := time.Until(deadline); left < wait {
			wait = left
		}
		if err := sleep(ctx, wait); err != nil {
			return
		}
	}
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
