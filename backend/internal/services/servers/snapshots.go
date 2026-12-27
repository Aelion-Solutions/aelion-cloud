// snapshots.go ports the snapshot-related helpers from
// backend/services/servers/routes/helpers.ts used by routes/snapshots.ts
// (syncSnapshotsFromDaemon, mapSnapshotToResponse, parseDaemonSnapshot*,
// parseOffsiteConfig/sanitizeOffsiteConfigForResponse, syncOffsiteForSnapshot).
package servers

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/generated/mappers"
	applog "github.com/Aelion-Solutions/aelion-cloud/backend/internal/log"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/secrets"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/services/common"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store"
	"github.com/Aelion-Solutions/aelion-cloud/backend/internal/store/db"
)

// OffsiteSecretPlaceholder is the redacted value returned in API responses
// for a configured offsite secretAccessKey.
const OffsiteSecretPlaceholder = "********"

func offsiteSecretContext(serverID string) string {
	return "offsite-s3-" + serverID
}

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
// Redacts secretAccessKey (whether plaintext or encrypted ciphertext) so secret
// material is never returned by API or job endpoints.
func SanitizeOffsiteConfigForResponse(config map[string]any) map[string]any {
	out := make(map[string]any, len(config))
	for k, v := range config {
		out[k] = v
	}
	if secret, ok := out["secretAccessKey"].(string); ok && strings.TrimSpace(secret) != "" {
		out["secretAccessKey"] = OffsiteSecretPlaceholder
	}
	return out
}

// SealOffsiteConfig encrypts secretAccessKey at rest with the panel master
// secret when available. Already-encrypted values are left intact.
func SealOffsiteConfig(config map[string]any, serverID string, secretsMgr *secrets.Manager) (map[string]any, error) {
	out := make(map[string]any, len(config))
	for k, v := range config {
		out[k] = v
	}
	secret, ok := out["secretAccessKey"].(string)
	if !ok || strings.TrimSpace(secret) == "" {
		return out, nil
	}
	if secrets.IsRecoverableSecretCiphertext(secret) {
		return out, nil
	}
	if secretsMgr == nil || !secretsMgr.HasMasterSecret() {
		applog.With("backups").Warn("Master secret unavailable; storing offsite secretAccessKey without at-rest encryption",
			"serverId", serverID)
		return out, nil
	}
	master, err := secretsMgr.MasterSecret()
	if err != nil {
		applog.With("backups").Warn("Master secret unavailable; storing offsite secretAccessKey without at-rest encryption",
			"serverId", serverID)
		return out, nil
	}
	sealed, err := secrets.EncryptRecoverableSecret(secret, master, offsiteSecretContext(serverID))
	if err != nil {
		return nil, err
	}
	out["secretAccessKey"] = sealed
	return out, nil
}

// MergeAndSealOffsiteConfig merges an incoming settings update with existing
// persisted offsite config (preserving an existing secret when the client
// echoes back the redacted placeholder or omits it) and seals secretAccessKey
// at rest.
func MergeAndSealOffsiteConfig(incoming, existing map[string]any, serverID string, secretsMgr *secrets.Manager) (map[string]any, error) {
	merged := make(map[string]any, len(incoming))
	for k, v := range incoming {
		merged[k] = v
	}
	incomingSecret, _ := merged["secretAccessKey"].(string)
	if strings.TrimSpace(incomingSecret) == "" || incomingSecret == OffsiteSecretPlaceholder {
		if prev, ok := existing["secretAccessKey"].(string); ok && strings.TrimSpace(prev) != "" {
			merged["secretAccessKey"] = prev
		}
	}
	return SealOffsiteConfig(merged, serverID, secretsMgr)
}

// OpenOffsiteSecret decrypts an encrypted offsite secretAccessKey. Legacy
// plaintext values written prior to at-rest encryption are returned unchanged
// for backward compatibility until re-saved.
func OpenOffsiteSecret(value, serverID string, secretsMgr *secrets.Manager) (string, error) {
	if !secrets.IsRecoverableSecretCiphertext(value) {
		return value, nil
	}
	if secretsMgr == nil || !secretsMgr.HasMasterSecret() {
		return "", errors.New("master secret required to decrypt offsite credentials")
	}
	master, err := secretsMgr.MasterSecret()
	if err != nil {
		return "", errors.New("master secret required to decrypt offsite credentials")
	}
	return secrets.DecryptRecoverableSecret(value, master, offsiteSecretContext(serverID))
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
	if err := q.SetSnapshotOffsiteStatus(ctx, db.SetSnapshotOffsiteStatusParams{
		ServerID:         input.ServerID,
		SnapshotID:       input.SnapshotID,
		OffsiteStatus:    db.SnapshotOffsiteStatus(result.Status),
		OffsiteProvider:  &target,
		OffsiteKey:       result.Key,
		OffsiteError:     result.Error,
		OffsiteUpdatedAt: &now,
	}); err != nil {
		return err
	}
	if !result.Success {
		errMsg := "offsite upload failed"
		if result.Error != nil && strings.TrimSpace(*result.Error) != "" {
			errMsg = strings.TrimSpace(*result.Error)
		}
		return errors.New(errMsg)
	}
	return nil
}
