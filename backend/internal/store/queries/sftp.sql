-- name: GetSftpCredentials :one
SELECT * FROM user_sftp_credentials
WHERE user_id = $1;

-- name: ListEnabledSftpCredentials :many
SELECT * FROM user_sftp_credentials
WHERE enabled = true
ORDER BY user_id ASC;

-- name: UpsertSftpCredentials :one
INSERT INTO user_sftp_credentials (user_id, password_hash, enabled)
VALUES ($1, $2, true)
ON CONFLICT (user_id) DO UPDATE SET
  password_hash = EXCLUDED.password_hash,
  enabled = true,
  updated_at = now()
RETURNING *;

-- name: DeleteSftpCredentials :exec
DELETE FROM user_sftp_credentials WHERE user_id = $1;

-- name: TouchSftpCredentialsLastUsed :exec
UPDATE user_sftp_credentials
SET last_used_at = now(),
    updated_at = now()
WHERE user_id = $1;

-- name: GetSftpNodeAccount :one
SELECT * FROM user_sftp_node_accounts
WHERE user_id = $1 AND node_id = $2;

-- name: GetSftpNodeAccountByNodeUsername :one
SELECT * FROM user_sftp_node_accounts
WHERE node_id = $1 AND username = $2
LIMIT 1;

-- name: ListSftpNodeAccountsByUserID :many
SELECT * FROM user_sftp_node_accounts
WHERE user_id = $1
ORDER BY username ASC;

-- name: ListEnabledSftpNodeAccountsByNodeID :many
SELECT a.id, a.user_id, a.node_id, a.username, a.created_at, a.updated_at,
       c.password_hash, c.enabled
FROM user_sftp_node_accounts a
JOIN user_sftp_credentials c ON c.user_id = a.user_id
WHERE a.node_id = $1 AND c.enabled = true
ORDER BY a.username ASC;

-- name: CreateSftpNodeAccount :one
INSERT INTO user_sftp_node_accounts (id, user_id, node_id, username)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: DeleteSftpNodeAccount :exec
DELETE FROM user_sftp_node_accounts WHERE id = $1;

-- name: DeleteSftpNodeAccountsByUserID :exec
DELETE FROM user_sftp_node_accounts WHERE user_id = $1;

-- name: ListSftpEligibleServersByNodeID :many
SELECT id, name, owner_id, group_id
FROM servers
WHERE node_id = $1
ORDER BY lower(name) ASC, id ASC;
