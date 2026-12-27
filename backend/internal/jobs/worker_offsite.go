package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/notifications"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// OffsiteBackupUploadWorker runs snapshot offsite uploads via S3OffsiteUploader.
// It always resolves the snapshot storage path from the verified DB snapshot
// record for (ServerID, SnapshotID) and ignores any sourcePath supplied in job
// arguments to prevent panel-host arbitrary file exfiltration (P0-1).
type OffsiteBackupUploadWorker struct {
	river.WorkerDefaults[OffsiteBackupUploadArgs]
	Queries  *db.Queries
	Uploader servers.OffsiteUploader
	Alerts   AlertEmitter
	Log      *slog.Logger
}

func (w *OffsiteBackupUploadWorker) Timeout(*river.Job[OffsiteBackupUploadArgs]) time.Duration {
	return LongRunningJobTimeout
}

func (w *OffsiteBackupUploadWorker) Work(ctx context.Context, job *river.Job[OffsiteBackupUploadArgs]) error {
	args := job.Args
	server, err := w.Queries.GetServerByID(ctx, args.ServerID)
	if err != nil {
		return fmt.Errorf("load server for offsite upload job: %w", err)
	}
	if !server.SnapshotOffsiteEnabled {
		return nil
	}
	snapshotID := strings.TrimSpace(args.SnapshotID)
	if snapshotID == "" {
		return fmt.Errorf("missing snapshotId for offsite upload job")
	}

	snapshots, err := w.Queries.ListServerSnapshots(ctx, args.ServerID)
	if err != nil {
		return fmt.Errorf("list server snapshots for offsite upload job: %w", err)
	}
	var matched *db.ServerSnapshot
	for i := range snapshots {
		if snapshots[i].SnapshotID == snapshotID {
			matched = &snapshots[i]
			break
		}
	}
	if matched == nil {
		return fmt.Errorf("snapshot %q not found for server %q", snapshotID, args.ServerID)
	}

	if err := servers.SyncOffsiteForSnapshot(ctx, w.Queries, w.Uploader, servers.SyncOffsiteInput{
		ServerID:       args.ServerID,
		SnapshotID:     snapshotID,
		SourcePath:     matched.StoragePath,
		SizeBytes:      matched.SizeBytes,
		OffsiteEnabled: server.SnapshotOffsiteEnabled,
		OffsiteTarget:  server.SnapshotOffsiteTarget,
		OffsiteConfig:  server.SnapshotOffsiteConfig,
	}); err != nil {
		if w.Alerts != nil {
			w.Alerts.Emit(ctx, notifications.Event{
				Type:         notifications.EventBackupOffsiteFailed,
				Severity:     notifications.SeverityWarning,
				Title:        "Offsite Backup Upload Failed",
				Message:      fmt.Sprintf("Offsite backup upload for server %s snapshot %s failed: %v", server.Name, snapshotID, err),
				ResourceType: "server",
				ResourceID:   args.ServerID,
				Timestamp:    time.Now().UTC(),
			})
		}
		return fmt.Errorf("sync offsite for snapshot: %w", err)
	}
	return nil
}
