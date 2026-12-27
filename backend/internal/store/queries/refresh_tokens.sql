-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (id, token, user_id, family_id, expires_at, ip_address, user_agent, device_name, last_used_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: GetRefreshTokenByToken :one
SELECT * FROM refresh_tokens WHERE token = $1;

-- name: ClaimRefreshToken :execrows
UPDATE refresh_tokens SET is_revoked = true, last_used_at = $2
WHERE id = $1 AND is_revoked = false;

-- name: RevokeTokenFamily :execrows
UPDATE refresh_tokens SET is_revoked = true WHERE family_id = $1 AND is_revoked = false;

-- name: RevokeRefreshTokenByToken :execrows
UPDATE refresh_tokens SET is_revoked = true WHERE token = $1;

-- name: RevokeSessionByIDAndUser :execrows
UPDATE refresh_tokens SET is_revoked = true WHERE id = $1 AND user_id = $2;

-- name: RevokeAllUserTokens :exec
UPDATE refresh_tokens SET is_revoked = true WHERE user_id = $1 AND is_revoked = false;

-- name: ListUserSessions :many
SELECT * FROM refresh_tokens WHERE user_id = $1 AND is_revoked = false ORDER BY last_used_at DESC;

-- name: DeleteExpiredOrRevokedRefreshTokensBefore :execrows
DELETE FROM refresh_tokens
WHERE expires_at < sqlc.arg('expired_before')
   OR (is_revoked = true AND last_used_at < sqlc.arg('revoked_before'));
