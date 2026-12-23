package jobs

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// OffsiteBackupUploadWorker runs snapshot offsite uploads via S3OffsiteUploader.
type OffsiteBackupUploadWorker struct {
	river.WorkerDefaults[OffsiteBackupUploadArgs]
	Queries  *db.Queries
	Uploader servers.OffsiteUploader
	Log      *slog.Logger
}

func (w *OffsiteBackupUploadWorker) Work(ctx context.Context, job *river.Job[OffsiteBackupUploadArgs]) error {
	args := job.Args
	server, err := w.Queries.GetServerByID(ctx, args.ServerID)
	if err != nil {
		return fmt.Errorf("load server for offsite upload job: %w", err)
	}

	if err := servers.SyncOffsiteForSnapshot(ctx, w.Queries, w.Uploader, servers.SyncOffsiteInput{
		ServerID:       args.ServerID,
		SnapshotID:     args.SnapshotID,
		SourcePath:     args.SourcePath,
		SizeBytes:      args.SizeBytes,
		OffsiteEnabled: server.SnapshotOffsiteEnabled,
		OffsiteTarget:  server.SnapshotOffsiteTarget,
		OffsiteConfig:  server.SnapshotOffsiteConfig,
	}); err != nil {
		return fmt.Errorf("sync offsite for snapshot: %w", err)
	}
	return nil
}
