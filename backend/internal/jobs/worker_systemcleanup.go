package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/rpc/events"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// defaultCleanupRetentionDays matches system-cleanup.ts's hardcoded
// `jobQueue.cleanup(30)` call.
const defaultCleanupRetentionDays = 30

// DefaultLogRetentionDays is the fallback retention window for
// LogRetentionCleanupArgs.
const (
	DefaultLogRetentionDays      = 30
	DefaultAuditLogRetentionDays = 90
)

// retentionDays returns configured when positive, otherwise defaultDays.
func retentionDays(configured, defaultDays int) int {
	if configured > 0 {
		return configured
	}
	return defaultDays
}

// MetricsPruner is optionally called by SystemCleanupWorker to enforce metrics
// retention alongside job cleanup.
type MetricsPruner interface {
	PruneOldMetrics(ctx context.Context) error
}

// SystemCleanupWorker ports the JobType.SYSTEM_CLEANUP processor
// (system-cleanup.ts): purge old terminal `jobs` tracking rows.
type SystemCleanupWorker struct {
	river.WorkerDefaults[SystemCleanupArgs]
	Queries       *db.Queries
	MetricsPruner MetricsPruner
	Pub           events.Publisher
	Log           *slog.Logger
}

func (w *SystemCleanupWorker) Work(ctx context.Context, job *river.Job[SystemCleanupArgs]) error {
	days := retentionDays(job.Args.OlderThanDays, defaultCleanupRetentionDays)

	if job.Args.TrackingID != "" {
		if err := UpdateJobProgress(ctx, w.Queries, w.Pub, db.UpdateJobProgressParams{ID: job.Args.TrackingID, Progress: 50}); err != nil {
			w.Log.Warn("failed to update job progress", "trackingId", job.Args.TrackingID, "error", err)
		}
	}

	cutoff := time.Now().AddDate(0, 0, -days)
	deleted, err := w.Queries.CleanupOldJobs(ctx, &cutoff)
	if err != nil {
		return fmt.Errorf("cleanup old jobs: %w", err)
	}
	if w.MetricsPruner != nil {
		if err := w.MetricsPruner.PruneOldMetrics(ctx); err != nil {
			w.Log.Warn("failed to prune old metrics during system cleanup", "error", err)
		}
	}
	now := time.Now().UTC()
	if deletedTokens, err := w.Queries.DeleteExpiredOrRevokedRefreshTokensBefore(ctx, db.DeleteExpiredOrRevokedRefreshTokensBeforeParams{
		ExpiredBefore: now,
		RevokedBefore: now.Add(-24 * time.Hour),
	}); err != nil {
		w.Log.Warn("failed to prune expired refresh tokens during system cleanup", "error", err)
	} else if deletedTokens > 0 {
		w.Log.Info("cleaned up expired or revoked refresh tokens", "count", deletedTokens)
	}
	w.Log.Info("cleaned up old jobs", "count", deleted)
	return nil
}

// LogRetentionCleanupWorker is a new job kind (phase 5 debt fix): TS never
// purged system_logs/console_logs at all. See args.go's
// LogRetentionCleanupArgs doc comment.
type LogRetentionCleanupWorker struct {
	river.WorkerDefaults[LogRetentionCleanupArgs]
	Queries *db.Queries
	Log     *slog.Logger
}

func (w *LogRetentionCleanupWorker) Work(ctx context.Context, job *river.Job[LogRetentionCleanupArgs]) error {
	days := retentionDays(job.Args.OlderThanDays, DefaultLogRetentionDays)
	now := time.Now()
	cutoff := now.AddDate(0, 0, -days)

	systemDeleted, err := w.Queries.DeleteSystemLogsBefore(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("delete system logs: %w", err)
	}
	consoleDeleted, err := w.Queries.DeleteConsoleLogsBefore(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("delete console logs: %w", err)
	}
	auditDays := days
	if auditDays < DefaultAuditLogRetentionDays {
		auditDays = DefaultAuditLogRetentionDays
	}
	auditDeleted, err := w.Queries.DeleteAuditLogsBefore(ctx, now.AddDate(0, 0, -auditDays))
	if err != nil {
		w.Log.Warn("failed to prune audit logs during retention cleanup", "error", err)
	}

	w.Log.Info("log retention cleanup",
		"systemLogsDeleted", systemDeleted,
		"consoleLogsDeleted", consoleDeleted,
		"auditLogsDeleted", auditDeleted,
	)
	return nil
}
