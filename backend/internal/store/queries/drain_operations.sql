-- name: UpsertDrainOperation :exec
INSERT INTO drain_operations (id, target_type, target_id, options)
VALUES (sqlc.arg('target_type')::text || ':' || sqlc.arg('target_id')::text, sqlc.arg('target_type'), sqlc.arg('target_id'), sqlc.arg('options'))
ON CONFLICT (id) DO UPDATE SET
  options = EXCLUDED.options,
  started_at = now(),
  heartbeat_at = now();

-- name: UpdateDrainOperationOptions :exec
UPDATE drain_operations SET options = $3 WHERE target_type = $1 AND target_id = $2;

-- name: TouchDrainOperation :execrows
UPDATE drain_operations SET heartbeat_at = now() WHERE target_type = $1 AND target_id = $2;

-- name: DeleteDrainOperation :exec
DELETE FROM drain_operations WHERE target_type = $1 AND target_id = $2;

-- name: GetDrainOperation :one
SELECT * FROM drain_operations WHERE target_type = $1 AND target_id = $2;

-- name: ListEvacuatingNodeIDs :many
SELECT target_id FROM drain_operations
WHERE target_type = 'node' AND NOT options ?| ARRAY['cordon', 'failed'];

-- name: ClaimAbandonedNodeDrains :many
UPDATE drain_operations SET heartbeat_at = now()
WHERE target_type = 'node' AND NOT options ?| ARRAY['cordon', 'failed']
  AND heartbeat_at < now() - interval '20 seconds'
  AND target_id = ANY(sqlc.arg('node_ids')::text[])
RETURNING *;

-- name: ClaimAbandonedServerDrains :many
UPDATE drain_operations SET heartbeat_at = now()
WHERE target_type = 'server'
  AND heartbeat_at < now() - interval '20 seconds'
  AND target_id IN (SELECT s.id FROM servers s WHERE s.node_id = ANY(sqlc.arg('node_ids')::text[]))
RETURNING *;
