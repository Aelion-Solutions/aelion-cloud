// backupscheduler.go ports backend/services/backups/scheduler.ts's
// startSnapshotScheduler/tickScheduler/runScheduledSnapshotForServer.
package loops

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/controls"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/ha"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/nodes"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
	types "github.com/Aelion-Solutions/aelion-cloud/gen/go/aelion/cloud/v2/types"
)

// SnapshotSchedulerInterval matches TS's default intervalMs (60s).
const SnapshotSchedulerInterval = 60 * time.Second

// scheduledSnapshotControlTimeout matches the 120_000ms daemon control
// timeout runScheduledSnapshotForServer uses (longer than the interactive
// 15s default since scheduled backups can be large).
const (
	scheduledSnapshotControlTimeout = 120 * time.Second
	scheduledSnapshotRunTimeout     = 150 * time.Second
	scheduledSnapshotListTimeout    = 15 * time.Second
	maxConcurrentScheduledSnapshots = 3
)

// BackupAlertEmitter optionally receives backup failure alerts.
type BackupAlertEmitter interface {
	Emit(ctx context.Context, ev notifications.Event)
}

// BackupScheduler ports the module-level schedulerTimer/activeRuns state.
type BackupScheduler struct {
	q              *db.Queries
	nodes          *nodes.Manager
	uploader       servers.OffsiteUploader
	alerts         BackupAlertEmitter
	leader         *ha.Manager
	log            *slog.Logger
	maxConcurrency int

	mu         sync.Mutex
	activeRuns map[string]bool
}

// SetLeader attaches an optional HA distributed leader manager.
func (s *BackupScheduler) SetLeader(leader *ha.Manager) {
	if s != nil {
		s.leader = leader
	}
}

// SetAlertEmitter attaches an optional alert emitter for scheduled backup failures.
func (s *BackupScheduler) SetAlertEmitter(emitter BackupAlertEmitter) {
	if s != nil {
		s.alerts = emitter
	}
}

func NewBackupScheduler(q *db.Queries, nodeManager *nodes.Manager, uploader servers.OffsiteUploader) *BackupScheduler {
	return &BackupScheduler{
		q:              q,
		nodes:          nodeManager,
		uploader:       uploader,
		log:            applog.With("server"),
		maxConcurrency: maxConcurrentScheduledSnapshots,
		activeRuns:     make(map[string]bool),
	}
}

// StartLoop ports startSnapshotScheduler.
func (s *BackupScheduler) StartLoop(ctx context.Context) {
	Start(ctx, SnapshotSchedulerInterval, s.tick)
	s.log.Info("Snapshot scheduler started", "source", "server", "intervalMs", SnapshotSchedulerInterval.Milliseconds())
}

// tick ports tickScheduler with bounded concurrent fan-out so one slow
// 120s snapshot cannot stall scheduled backups for the rest of the fleet.
func (s *BackupScheduler) tick(ctx context.Context) {
	defer recoverPanic(s.log, "backup-scheduler")
	leaseCtx, releaseLease, ok := s.leader.AcquireOrHoldContext(ctx, ha.LockBackupScheduler, ha.TTLBackupScheduler)
	if !ok {
		return
	}
	defer releaseLease()
	ctx = leaseCtx

	now := time.Now()
	listCtx, listCancel := context.WithTimeout(ctx, scheduledSnapshotListTimeout)
	rows, err := s.q.ListServersWithSnapshotScheduleEnabled(listCtx)
	listCancel()
	if err != nil {
		s.log.Error("Snapshot scheduler tick failed", "source", "server", "error", err)
		return
	}

	due := collectDueSnapshotRows(rows, now)
	if len(due) == 0 {
		return
	}

	concurrency := s.maxConcurrency
	if concurrency <= 0 {
		concurrency = maxConcurrentScheduledSnapshots
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, row := range due {
		if ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
			wg.Wait()
			return
		case sem <- struct{}{}:
		}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func(r db.ListServersWithSnapshotScheduleEnabledRow) {
			defer wg.Done()
			defer func() { <-sem }()
			defer recoverPanic(s.log, "backup-scheduler-worker")
			runCtx, runCancel := context.WithTimeout(ctx, scheduledSnapshotRunTimeout)
			defer runCancel()
			s.runScheduledSnapshot(runCtx, r)
		}(row)
	}
	wg.Wait()
}

func collectDueSnapshotRows(rows []db.ListServersWithSnapshotScheduleEnabledRow, now time.Time) []db.ListServersWithSnapshotScheduleEnabledRow {
	due := make([]db.ListServersWithSnapshotScheduleEnabledRow, 0, len(rows))
	for _, row := range rows {
		var intervalMinutes int32
		if row.SnapshotScheduleIntervalMinutes != nil {
			intervalMinutes = *row.SnapshotScheduleIntervalMinutes
		}
		if intervalMinutes <= 0 {
			continue
		}
		var lastRunAt time.Time
		if row.SnapshotScheduleLastRunAt != nil {
			lastRunAt = *row.SnapshotScheduleLastRunAt
		}
		if !snapshotScheduleDue(now, lastRunAt, intervalMinutes) {
			continue
		}
		due = append(due, row)
	}
	return due
}

// runScheduledSnapshot ports runScheduledSnapshotForServer.
func (s *BackupScheduler) runScheduledSnapshot(ctx context.Context, row db.ListServersWithSnapshotScheduleEnabledRow) {
	s.mu.Lock()
	if s.activeRuns[row.ID] {
		s.mu.Unlock()
		return
	}
	s.activeRuns[row.ID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.activeRuns, row.ID)
		s.mu.Unlock()
	}()

	compress := true
	result := s.nodes.RequestNodeControl(ctx, row.NodeID, controls.CreateSnapshot(&types.CreateSnapshotRequest{
		ServerId:      row.ID,
		IncludeWorlds: &row.SnapshotScheduleIncludeWorlds,
		IncludeLogs:   &row.SnapshotScheduleIncludeLogs,
		IncludeCache:  &row.SnapshotScheduleIncludeCache,
		Compressed:    &compress,
	}), scheduledSnapshotControlTimeout, true)

	if result == nil {
		s.log.Warn("Scheduled snapshot skipped: node unavailable", "source", "server", "serverId", row.ID, "nodeId", row.NodeID)
		return
	}
	if !result.Success {
		s.log.Warn("Scheduled snapshot failed on daemon", "source", "server", "serverId", row.ID, "nodeId", row.NodeID, "error", result.Error)
		if s.alerts != nil {
			s.alerts.Emit(ctx, notifications.Event{
				Type:         notifications.EventBackupFailed,
				Severity:     notifications.SeverityWarning,
				Title:        "Scheduled Backup Failed",
				Message:      "Scheduled snapshot for server " + row.Name + " failed: " + result.Error,
				ResourceType: "server",
				ResourceID:   row.ID,
				Timestamp:    time.Now().UTC(),
			})
		}
		return
	}

	now := time.Now()
	if err := s.q.SetSnapshotScheduleLastRunAt(ctx, db.SetSnapshotScheduleLastRunAtParams{ID: row.ID, SnapshotScheduleLastRunAt: &now}); err != nil {
		s.log.Error("Failed to update snapshot schedule last-run", "source", "server", "serverId", row.ID, "error", err)
	}

	raw := decodeJSONObject(result.Data)
	snapshotID, _ := raw["id"].(string)
	if snapshotID == "" {
		return
	}

	snapshotSize := servers.ParseDaemonSnapshotSize(raw["size"])
	var storagePath *string
	if p, ok := raw["path"].(string); ok && p != "" {
		storagePath = &p
	}
	serverName := row.Name
	if name, ok := raw["serverName"].(string); ok && name != "" {
		serverName = name
	}
	var compressed *bool
	if c, ok := raw["compressed"].(bool); ok {
		compressed = &c
	}
	metadata, _ := json.Marshal(map[string]any{"source": "snapshot-scheduler", "raw": raw})

	if err := s.q.UpsertServerSnapshot(ctx, db.UpsertServerSnapshotParams{
		ID:              store.NewID(),
		ServerID:        row.ID,
		NodeID:          row.NodeID,
		SnapshotID:      snapshotID,
		ServerName:      &serverName,
		BackupCreatedAt: servers.ParseDaemonSnapshotTimestamp(raw["timestamp"]),
		SizeBytes:       snapshotSize,
		Compressed:      compressed,
		StoragePath:     storagePath,
		Metadata:        metadata,
	}); err != nil {
		s.log.Error("Failed to record scheduled snapshot", "source", "server", "serverId", row.ID, "error", err)
		return
	}

	if err := servers.SyncOffsiteForSnapshot(ctx, s.q, s.uploader, servers.SyncOffsiteInput{
		ServerID:       row.ID,
		SnapshotID:     snapshotID,
		SourcePath:     storagePath,
		SizeBytes:      snapshotSize,
		OffsiteEnabled: row.SnapshotOffsiteEnabled,
		OffsiteTarget:  row.SnapshotOffsiteTarget,
		OffsiteConfig:  row.SnapshotOffsiteConfig,
	}); err != nil {
		s.log.Error("Scheduled snapshot offsite sync failed", "source", "server", "serverId", row.ID, "snapshotId", snapshotID, "error", err)
		if s.alerts != nil {
			s.alerts.Emit(ctx, notifications.Event{
				Type:         notifications.EventBackupOffsiteFailed,
				Severity:     notifications.SeverityWarning,
				Title:        "Scheduled Offsite Backup Failed",
				Message:      "Scheduled offsite sync for server " + row.Name + " snapshot " + snapshotID + " failed: " + err.Error(),
				ResourceType: "server",
				ResourceID:   row.ID,
				Timestamp:    time.Now().UTC(),
			})
		}
	}
}

func decodeJSONObject(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return map[string]any{}
	}
	return obj
}

// snapshotScheduleDue reports whether a scheduled snapshot should run at now.
// A zero lastRunAt means "never run" and is always due.
func snapshotScheduleDue(now, lastRunAt time.Time, intervalMinutes int32) bool {
	if lastRunAt.IsZero() {
		return true
	}
	dueAt := lastRunAt.Add(time.Duration(intervalMinutes) * time.Minute)
	return !now.Before(dueAt)
}
