-- name: GetSetting :one
SELECT * FROM system_settings WHERE key = $1;

-- name: ListSettings :many
SELECT * FROM system_settings ORDER BY category, key;

-- name: ListSettingsByCategory :many
SELECT * FROM system_settings WHERE category = $1 ORDER BY key;

-- name: UpsertSetting :one
INSERT INTO system_settings (id, key, value, type, category)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, type = EXCLUDED.type, category = EXCLUDED.category
RETURNING *;

-- name: DeleteSetting :execrows
DELETE FROM system_settings WHERE key = $1;

-- name: InsertSettingHistory :exec
INSERT INTO setting_history (id, key, category, old_value, new_value, changed_by)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: ListSettingHistory :many
SELECT * FROM setting_history
WHERE (sqlc.narg('key')::text IS NULL OR key = sqlc.narg('key'))
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: ListSettingHistoryWithUser :many
SELECT h.*, u.username AS changed_by_username
FROM setting_history h
LEFT JOIN users u ON u.id = h.changed_by
WHERE (sqlc.narg('key')::text IS NULL OR h.key = sqlc.narg('key'))
  AND (sqlc.narg('category')::text IS NULL OR h.category = sqlc.narg('category'))
ORDER BY h.created_at DESC
LIMIT sqlc.arg('row_limit');

-- name: CountServers :one
SELECT count(*) FROM servers;

-- name: CountRunningServers :one
SELECT count(*) FROM servers WHERE status = 'RUNNING';

-- name: CountNodes :one
SELECT count(*) FROM nodes;

-- name: CountTemplates :one
SELECT count(*) FROM templates;

-- name: CountServerGroups :one
SELECT count(*) FROM server_groups;
