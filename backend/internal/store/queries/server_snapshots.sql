-- server_snapshots queries (ports the Prisma access in
-- backend/services/servers/routes/snapshots.ts and routes/helpers.ts).

-- name: ListServerSnapshots :many
SELECT * FROM server_snapshots
WHERE server_id = $1 AND deleted_at IS NULL
ORDER BY COALESCE(backup_created_at, created_at) DESC;

-- name: CountAndSumServerSnapshots :one
SELECT count(*) AS count, COALESCE(SUM(size_bytes), 0)::bigint AS total_size
FROM server_snapshots
WHERE server_id = $1 AND deleted_at IS NULL;

-- name: UpsertServerSnapshot :exec
-- Ports the create/update branches shared by syncSnapshotsFromDaemon,
-- controlCreateSnapshot's success path and the pre-restore snapshot.
INSERT INTO server_snapshots (
  id, server_id, node_id, snapshot_id, server_name, backup_created_at,
  size_bytes, compressed, storage_path, status, metadata, deleted_at, last_error
) VALUES (
  $1, $2, $3, $4, $5, $6,
  $7, $8, $9, 'AVAILABLE', $10, NULL, NULL
)
ON CONFLICT (server_id, snapshot_id) DO UPDATE SET
  node_id           = EXCLUDED.node_id,
  server_name       = EXCLUDED.server_name,
  backup_created_at = EXCLUDED.backup_created_at,
  size_bytes        = EXCLUDED.size_bytes,
  compressed        = EXCLUDED.compressed,
  storage_path      = EXCLUDED.storage_path,
  status            = 'AVAILABLE',
  metadata          = EXCLUDED.metadata,
  deleted_at        = NULL,
  last_error        = NULL;

-- name: MarkSnapshotsMissingFromDaemonDeleted :exec
-- Ports syncSnapshotsFromDaemon's tail updateMany (notIn keep_ids, or ALL
-- non-deleted rows when keep_ids is empty, matching the omitted TS filter).
UPDATE server_snapshots SET
  status = 'DELETED',
  deleted_at = $2
WHERE server_id = $1 AND deleted_at IS NULL
  AND (cardinality(sqlc.arg('keep_ids')::text[]) = 0 OR NOT (snapshot_id = ANY(sqlc.arg('keep_ids')::text[])));

-- name: SetSnapshotPending :exec
UPDATE server_snapshots SET status = 'PENDING', last_error = NULL
WHERE server_id = $1 AND snapshot_id = $2 AND deleted_at IS NULL;

-- name: SetSnapshotFailed :exec
-- Ports the restore-stop-failure branch (no deleted_at filter in TS).
UPDATE server_snapshots SET status = 'FAILED', last_error = $3
WHERE server_id = $1 AND snapshot_id = $2;

-- name: SetSnapshotFailedIfNotDeleted :exec
UPDATE server_snapshots SET status = 'FAILED', last_error = $3
WHERE server_id = $1 AND snapshot_id = $2 AND deleted_at IS NULL;

-- name: SetSnapshotRestored :exec
UPDATE server_snapshots SET
  status = 'RESTORED', restored_at = $3, last_error = NULL, metadata = $4
WHERE server_id = $1 AND snapshot_id = $2 AND deleted_at IS NULL;

-- name: SetSnapshotDeleted :exec
UPDATE server_snapshots SET status = 'DELETED', deleted_at = $3
WHERE server_id = $1 AND snapshot_id = $2 AND deleted_at IS NULL;

-- name: SetSnapshotOffsiteStatus :exec
UPDATE server_snapshots SET
  offsite_status = $3, offsite_provider = $4, offsite_key = $5, offsite_error = $6, offsite_updated_at = $7
WHERE server_id = $1 AND snapshot_id = $2;

-- name: GetServerBackupSettings :one
SELECT
  id, snapshot_schedule_enabled, snapshot_schedule_interval_minutes,
  snapshot_schedule_include_worlds, snapshot_schedule_include_logs, snapshot_schedule_include_cache,
  snapshot_schedule_last_run_at, snapshot_offsite_enabled, snapshot_offsite_target, snapshot_offsite_config
FROM servers WHERE id = $1;

-- name: UpdateServerBackupSettings :one
UPDATE servers SET
  snapshot_schedule_enabled          = COALESCE(sqlc.narg('schedule_enabled')::boolean, snapshot_schedule_enabled),
  snapshot_schedule_interval_minutes = COALESCE(sqlc.narg('interval_minutes')::integer, snapshot_schedule_interval_minutes),
  snapshot_schedule_include_worlds   = COALESCE(sqlc.narg('include_worlds')::boolean, snapshot_schedule_include_worlds),
  snapshot_schedule_include_logs     = COALESCE(sqlc.narg('include_logs')::boolean, snapshot_schedule_include_logs),
  snapshot_schedule_include_cache    = COALESCE(sqlc.narg('include_cache')::boolean, snapshot_schedule_include_cache),
  snapshot_offsite_enabled           = COALESCE(sqlc.narg('offsite_enabled')::boolean, snapshot_offsite_enabled),
  snapshot_offsite_target            = COALESCE(sqlc.narg('offsite_target')::text, snapshot_offsite_target),
  snapshot_offsite_config            = COALESCE(sqlc.narg('offsite_config')::jsonb, snapshot_offsite_config)
WHERE id = $1
RETURNING
  id, snapshot_schedule_enabled, snapshot_schedule_interval_minutes,
  snapshot_schedule_include_worlds, snapshot_schedule_include_logs, snapshot_schedule_include_cache,
  snapshot_schedule_last_run_at, snapshot_offsite_enabled, snapshot_offsite_target, snapshot_offsite_config;
