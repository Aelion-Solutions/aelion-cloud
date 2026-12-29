package servers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

const (
	gracefulOperationTarget    = "server"
	gracefulHeartbeatInterval  = 5 * time.Second
	gracefulStoreTimeout       = 5 * time.Second
	gracefulResumeMinCountdown = 5 * time.Second
)

// storedGracefulAction is a graceful stop or restart that a panel restart must not lose.
type storedGracefulAction struct {
	Action          LifecycleAction `json:"action"`
	ActAt           time.Time       `json:"actAt"`
	TransferGroupID string          `json:"transferGroupId,omitempty"`
	Message         string          `json:"message,omitempty"`
}

func (s *LifecycleService) saveGracefulAction(ctx context.Context, serverID string, action LifecycleAction, opts GracefulDrainOptions, countdown int) {
	raw, err := json.Marshal(storedGracefulAction{
		Action:          action,
		ActAt:           time.Now().Add(time.Duration(countdown) * time.Second),
		TransferGroupID: opts.TransferGroupID,
		Message:         opts.Message,
	})
	if err == nil {
		err = s.q.UpsertDrainOperation(ctx, db.UpsertDrainOperationParams{
			TargetType: gracefulOperationTarget, TargetID: serverID, Options: raw,
		})
	}
	if err != nil {
		s.log.Warn("Failed to store graceful server action; it will not continue after a panel restart",
			"source", "server", "serverId", sanitizeDrainText(serverID), "error", err)
	}
}

func (s *LifecycleService) forgetGracefulAction(serverID string) {
	if s.q == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), gracefulStoreTimeout)
	defer cancel()
	if err := s.q.DeleteDrainOperation(ctx, db.DeleteDrainOperationParams{
		TargetType: gracefulOperationTarget, TargetID: serverID,
	}); err != nil {
		s.log.Warn("Failed to remove stored graceful server action",
			"source", "server", "serverId", sanitizeDrainText(serverID), "error", err)
	}
}

func (s *LifecycleService) keepGracefulActionAlive(ctx context.Context, serverID string) {
	ticker := time.NewTicker(gracefulHeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = s.q.TouchDrainOperation(ctx, db.TouchDrainOperationParams{
				TargetType: gracefulOperationTarget, TargetID: serverID,
			})
		}
	}
}

// ResumeGracefulActions continues graceful stops and restarts whose panel stopped
// during the countdown, for servers on the nodes that can be reached.
func (s *LifecycleService) ResumeGracefulActions(ctx context.Context) {
	if s.nodes == nil {
		return
	}
	connected := s.nodes.ConnectedNodeIDs()
	if len(connected) == 0 {
		return
	}
	rows, err := s.q.ClaimAbandonedServerDrains(ctx, connected)
	if err != nil {
		s.log.Warn("Failed to look for interrupted graceful actions", "source", "server", "error", err)
		return
	}
	for _, row := range rows {
		if s.IsGracefullyDraining(row.TargetID) {
			continue
		}
		var stored storedGracefulAction
		server, getErr := s.q.GetServerByID(ctx, row.TargetID)
		if json.Unmarshal(row.Options, &stored) != nil || getErr != nil ||
			(server.Status != db.ServerStatusRUNNING && server.Status != db.ServerStatusSTARTING) {
			s.forgetGracefulAction(row.TargetID)
			continue
		}
		countdown := int(max(time.Until(stored.ActAt), gracefulResumeMinCountdown).Seconds())
		s.log.Info("Continuing interrupted graceful action",
			"source", "server", "serverId", row.TargetID, "action", string(stored.Action))
		if _, svcErr := s.StartGracefulAction(ctx, server, stored.Action, GracefulDrainOptions{
			GracefulDrain: true, CountdownSeconds: &countdown,
			TransferGroupID: stored.TransferGroupID, Message: stored.Message,
		}); svcErr != nil {
			s.log.Warn("Could not continue graceful action",
				"source", "server", "serverId", row.TargetID, "error", svcErr.Message)
			s.forgetGracefulAction(row.TargetID)
		}
	}
}
