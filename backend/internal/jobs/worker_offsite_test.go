package jobs

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/servers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

type offsiteSnapStubDB struct {
	jobStubDB
	snapshots []db.ServerSnapshot
	listErr   error
}

func (d *offsiteSnapStubDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	if strings.Contains(sql, "ListServerSnapshots") {
		if d.listErr != nil {
			return nil, d.listErr
		}
		items := make([]any, len(d.snapshots))
		for i := range d.snapshots {
			items[i] = d.snapshots[i]
		}
		return &jobStubRows{items: items}, nil
	}
	return d.jobStubDB.Query(ctx, sql, args...)
}

type captureOffsiteUploader struct {
	reqs []servers.OffsiteUploadRequest
}

func (c *captureOffsiteUploader) Upload(_ context.Context, req servers.OffsiteUploadRequest) servers.OffsiteUploadResult {
	c.reqs = append(c.reqs, req)
	key := req.ServerID + "/" + req.SnapshotID
	return servers.OffsiteUploadResult{Success: true, Status: "UPLOADED", Key: &key}
}

func TestCreateFromRESTOffsiteRejectsSourcePath(t *testing.T) {
	stub := &jobStubDB{}
	st := &store.Store{Queries: db.New(stub)}
	d := NewDispatcher(st, nil)
	resID := "srv-1"

	_, err := d.CreateFromREST(context.Background(), db.JobTypeOFFSITEBACKUPUPLOAD, map[string]any{
		"snapshotId": "snap-1",
		"sourcePath": "/etc/passwd",
	}, DispatchOptions{ResourceID: &resID})
	if err == nil || !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload when sourcePath supplied in REST payload, got %v", err)
	}
}

func TestOffsiteBackupUploadWorkerResolvesVerifiedDBSnapshotOnly(t *testing.T) {
	target := "s3"
	dbPath := "/var/lib/aelion/panel/snapshots/srv-1/snap-1.tar.gz"
	dbSize := int64(4096)
	forgedPath := "/etc/shadow"
	forgedSize := int64(999)

	stub := &offsiteSnapStubDB{
		jobStubDB: jobStubDB{
			serversByID: map[string]db.Server{
				"srv-1": {
					ID:                     "srv-1",
					SnapshotOffsiteEnabled: true,
					SnapshotOffsiteTarget:  &target,
					SnapshotOffsiteConfig:  []byte(`{"bucket":"b","accessKeyId":"ak","secretAccessKey":"sk"}`),
				},
			},
		},
		snapshots: []db.ServerSnapshot{
			{
				ID:          "row-1",
				ServerID:    "srv-1",
				SnapshotID:  "snap-1",
				StoragePath: &dbPath,
				SizeBytes:   &dbSize,
			},
		},
	}

	uploader := &captureOffsiteUploader{}
	worker := &OffsiteBackupUploadWorker{
		Queries:  db.New(stub),
		Uploader: uploader,
		Log:      slog.Default(),
	}

	// Even when job.Args carries a forged SourcePath, the worker must use the DB snapshot record.
	err := worker.Work(context.Background(), &river.Job[OffsiteBackupUploadArgs]{
		Args: OffsiteBackupUploadArgs{
			ServerID:   "srv-1",
			SnapshotID: "snap-1",
			SourcePath: &forgedPath,
			SizeBytes:  &forgedSize,
		},
	})
	if err != nil {
		t.Fatalf("unexpected worker error: %v", err)
	}
	if len(uploader.reqs) != 1 {
		t.Fatalf("expected 1 upload request, got %d", len(uploader.reqs))
	}
	got := uploader.reqs[0]
	if got.SourcePath == nil || *got.SourcePath != dbPath {
		t.Fatalf("expected DB storage path %q, got %v", dbPath, got.SourcePath)
	}
	if got.SizeBytes == nil || *got.SizeBytes != dbSize {
		t.Fatalf("expected DB size %d, got %v", dbSize, got.SizeBytes)
	}

	// Empty snapshotId fails.
	if err := worker.Work(context.Background(), &river.Job[OffsiteBackupUploadArgs]{
		Args: OffsiteBackupUploadArgs{ServerID: "srv-1", SnapshotID: "   "},
	}); err == nil {
		t.Fatal("expected error for empty snapshotId")
	}

	// Unknown snapshotId fails (cannot upload snapshot not owned by server).
	if err := worker.Work(context.Background(), &river.Job[OffsiteBackupUploadArgs]{
		Args: OffsiteBackupUploadArgs{ServerID: "srv-1", SnapshotID: "snap-other"},
	}); err == nil {
		t.Fatal("expected error for unknown snapshotId")
	}

	// ListServerSnapshots DB error propagates cleanly.
	stub.listErr = errors.New("db query fail")
	if err := worker.Work(context.Background(), &river.Job[OffsiteBackupUploadArgs]{
		Args: OffsiteBackupUploadArgs{ServerID: "srv-1", SnapshotID: "snap-1"},
	}); err == nil {
		t.Fatal("expected error when ListServerSnapshots fails")
	}
}
