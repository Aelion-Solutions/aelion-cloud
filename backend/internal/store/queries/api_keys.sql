-- name: CreateAPIKey :one
INSERT INTO api_keys (id, name, key_prefix, key_hash, permissions, user_id, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetActiveAPIKeyByHash :one
SELECT * FROM api_keys
WHERE key_hash = $1 AND is_active = true AND (expires_at IS NULL OR expires_at > now())
LIMIT 1;

-- name: TouchAPIKey :exec
UPDATE api_keys SET last_used_at = now() WHERE id = $1;

-- name: ListAPIKeysByUser :many
SELECT * FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC;

-- name: ListAllAPIKeysWithUser :many
SELECT k.*, u.username AS user_username, u.email AS user_email, u.role_id AS user_role_id, r.slug AS user_role_slug
FROM api_keys k
JOIN users u ON u.id = k.user_id
LEFT JOIN roles r ON r.id = u.role_id
ORDER BY k.created_at DESC;

-- name: GetAPIKeyByIDAndUser :one
SELECT * FROM api_keys WHERE id = $1 AND user_id = $2;

-- name: GetAPIKeyByID :one
SELECT * FROM api_keys WHERE id = $1;

-- name: DeleteAPIKey :execrows
DELETE FROM api_keys WHERE id = $1;
