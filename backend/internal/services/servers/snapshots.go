// snapshots.go ports the snapshot-related helpers from
// backend/services/servers/routes/helpers.ts used by routes/snapshots.ts
// (syncSnapshotsFromDaemon, mapSnapshotToResponse, parseDaemonSnapshot*,
// parseOffsiteConfig/sanitizeOffsiteConfigForResponse, syncOffsiteForSnapshot).
package servers

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// ParseDaemonSnapshotTimestamp ports parseDaemonSnapshotTimestamp.
func ParseDaemonSnapshotTimestamp(raw any) *time.Time {
	switch v := raw.(type) {
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000Z", "2006-01-02T15:04:05Z"} {
			if t, err := time.Parse(layout, v); err == nil {
				return &t
			}
		}
		return nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		t := time.UnixMilli(int64(v))
		return &t
	default:
		return nil
	}
}

// ParseDaemonSnapshotSize ports parseDaemonSnapshotSize.
func ParseDaemonSnapshotSize(raw any) *int64 {
	v, ok := raw.(float64)
	if !ok || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return nil
	}
	n := int64(math.Floor(v))
	return &n
}

// ParseOffsiteConfig ports parseOffsiteConfig (bad/non-object JSON -> {}).
func ParseOffsiteConfig(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

// SanitizeOffsiteConfigForResponse ports sanitizeOffsiteConfigForResponse.
func SanitizeOffsiteConfigForResponse(config map[string]any) map[string]any {
	out := make(map[string]any, len(config))
	for k, v := range config {
		out[k] = v
	}
	if secret, ok := out["secretAccessKey"].(string); ok && secret != "" {
		out["secretAccessKey"] = "********"
	}
	return out
}

// MapSnapshotToResponse ports mapSnapshotToResponse.
func MapSnapshotToResponse(s db.ServerSnapshot) map[string]any {
	ts := s.CreatedAt
	if s.BackupCreatedAt != nil {
		ts = *s.BackupCreatedAt
	}

	compressed := false
	if s.Compressed != nil {
		compressed = *s.Compressed
	}

	var size any
	if s.SizeBytes != nil {
		size = *s.SizeBytes
	}

	out := map[string]any{
		"id":            s.SnapshotID,
		"snapshotId":    s.SnapshotID,
		"serverId":      s.ServerID,
		"serverName":    s.ServerName,
		"timestamp":     common.ISO(ts),
		"size":          size,
		"compressed":    compressed,
		"path":          s.StoragePath,
		"status":        mappers.SnapshotStatusToJSON(mappers.SnapshotStatusFromDb(string(s.Status))),
		"offsiteStatus": mappers.SnapshotOffsiteStatusToJSON(mappers.SnapshotOffsiteStatusFromDb(string(s.OffsiteStatus))),
		"restoredAt":    common.ISOPtr(s.RestoredAt),
		"deletedAt":     common.ISOPtr(s.DeletedAt),
		"createdAt":     common.ISO(s.CreatedAt),
		"updatedAt":     common.ISO(s.UpdatedAt),
	}
	return out
}

func stringOrNil(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}

func boolOrNil(v any) *bool {
	if b, ok := v.(bool); ok {
		return &b
	}
	return nil
}

// SyncSnapshotsFromDaemon ports syncSnapshotsFromDaemon: upserts every
// snapshot the daemon reports, then marks any row not present in that list
// as DELETED (matching the omitted TS notIn filter when the list is empty).
func SyncSnapshotsFromDaemon(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, server db.Server, daemonSnapshots []map[string]any) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := q.WithTx(tx)

	keepIDs := make([]string, 0, len(daemonSnapshots))
	for _, snapshot := range daemonSnapshots {
		snapshotID, _ := snapshot["id"].(string)
		if snapshotID == "" {
			continue
		}
		keepIDs = append(keepIDs, snapshotID)

		serverName := server.Name
		if name, ok := snapshot["serverName"].(string); ok && name != "" {
			serverName = name
		}
		metadata, _ := json.Marshal(map[string]any{"source": "daemon", "raw": snapshot})

		if err := qtx.UpsertServerSnapshot(ctx, db.UpsertServerSnapshotParams{
			ID:              store.NewID(),
			ServerID:        server.ID,
			NodeID:          server.NodeID,
			SnapshotID:      snapshotID,
			ServerName:      &serverName,
			BackupCreatedAt: ParseDaemonSnapshotTimestamp(snapshot["timestamp"]),
			SizeBytes:       ParseDaemonSnapshotSize(snapshot["size"]),
			Compressed:      boolOrNil(snapshot["compressed"]),
			StoragePath:     stringOrNil(snapshot["path"]),
			Metadata:        metadata,
		}); err != nil {
			return err
		}
	}

	now := time.Now()
	if err := qtx.MarkSnapshotsMissingFromDaemonDeleted(ctx, db.MarkSnapshotsMissingFromDaemonDeletedParams{
		ServerID:  server.ID,
		DeletedAt: &now,
		KeepIds:   keepIDs,
	}); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// SyncOffsiteInput ports syncOffsiteForSnapshot's input.
type SyncOffsiteInput struct {
	ServerID       string
	SnapshotID     string
	SourcePath     *string
	SizeBytes      *int64
	OffsiteEnabled bool
	OffsiteTarget  *string
	OffsiteConfig  []byte
}

// SyncOffsiteForSnapshot ports syncOffsiteForSnapshot.
func SyncOffsiteForSnapshot(ctx context.Context, q *db.Queries, uploader OffsiteUploader, input SyncOffsiteInput) error {
	target := ""
	if input.OffsiteTarget != nil {
		target = *input.OffsiteTarget
	}
	if !input.OffsiteEnabled || (target != "s3" && target != "minio") {
		return nil
	}

	result := uploader.Upload(ctx, OffsiteUploadRequest{
		ServerID:   input.ServerID,
		SnapshotID: input.SnapshotID,
		Provider:   target,
		SourcePath: input.SourcePath,
		SizeBytes:  input.SizeBytes,
		Config:     ParseOffsiteConfig(input.OffsiteConfig),
	})

	now := time.Now()
	return q.SetSnapshotOffsiteStatus(ctx, db.SetSnapshotOffsiteStatusParams{
		ServerID:         input.ServerID,
		SnapshotID:       input.SnapshotID,
		OffsiteStatus:    db.SnapshotOffsiteStatus(result.Status),
		OffsiteProvider:  &target,
		OffsiteKey:       result.Key,
		OffsiteError:     result.Error,
		OffsiteUpdatedAt: &now,
	})
}
