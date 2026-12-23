-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserWithRoleByID :one
SELECT u.*, r.slug AS role_slug, r.name AS role_name, r.color AS role_color, r.hierarchy AS role_hierarchy
FROM users u
LEFT JOIN roles r ON r.id = u.role_id
WHERE u.id = $1;

-- name: GetUserWithRoleByLogin :one
SELECT u.*, r.slug AS role_slug, r.name AS role_name, r.color AS role_color, r.hierarchy AS role_hierarchy
FROM users u
LEFT JOIN roles r ON r.id = u.role_id
WHERE u.username = $1 OR u.email = $1
LIMIT 1;

-- name: ListUsersWithRole :many
SELECT u.*, r.slug AS role_slug, r.name AS role_name, r.color AS role_color, r.hierarchy AS role_hierarchy
FROM users u
LEFT JOIN roles r ON r.id = u.role_id
ORDER BY u.created_at ASC;

-- name: CountUsers :one
SELECT count(*) FROM users;

-- name: CreateUser :one
INSERT INTO users (id, username, email, password_hash, first_name, last_name, role_id, permissions, is_active)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateUser :one
UPDATE users SET
  username      = coalesce(sqlc.narg('username'), username),
  email         = coalesce(sqlc.narg('email'), email),
  password_hash = coalesce(sqlc.narg('password_hash'), password_hash),
  permissions   = coalesce(sqlc.narg('permissions'), permissions),
  is_active     = coalesce(sqlc.narg('is_active'), is_active),
  role_id       = coalesce(sqlc.narg('role_id'), role_id),
  first_name    = CASE WHEN sqlc.arg('set_first_name')::boolean THEN sqlc.narg('first_name') ELSE first_name END,
  last_name     = CASE WHEN sqlc.arg('set_last_name')::boolean THEN sqlc.narg('last_name') ELSE last_name END
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;

-- name: GetFirstUserID :one
SELECT id FROM users ORDER BY created_at ASC LIMIT 1;

-- name: UsernameOrEmailExists :one
SELECT EXISTS(SELECT 1 FROM users WHERE username = $1 OR email = $2);

-- name: UsernameInUseByOther :one
SELECT EXISTS(SELECT 1 FROM users WHERE username = $1 AND id <> $2);

-- name: EmailInUseByOther :one
SELECT EXISTS(SELECT 1 FROM users WHERE email = $1 AND id <> $2);

-- name: UpdateUserLastLogin :exec
UPDATE users SET last_login = $2 WHERE id = $1;

-- name: UpdateUserPasswordHash :exec
UPDATE users SET password_hash = $2 WHERE id = $1;

-- name: UpdateUserEmail :exec
UPDATE users SET email = $2 WHERE id = $1;

-- name: UpdateUserAvatar :exec
UPDATE users SET avatar_url = sqlc.narg('avatar_url') WHERE id = sqlc.arg('id');

-- name: GetAdminUser :one
SELECT u.* FROM users u
JOIN roles r ON r.id = u.role_id
WHERE r.slug = 'admin'
ORDER BY u.created_at ASC
LIMIT 1;

-- name: AdminUserExists :one
SELECT EXISTS(
  SELECT 1 FROM users u JOIN roles r ON r.id = u.role_id WHERE r.slug = 'admin'
);

-- name: UpdateSetupAdminUser :one
UPDATE users SET username = $2, email = $3, password_hash = $4, role_id = $5
WHERE id = $1
RETURNING *;

-- name: CountUsersByRole :many
SELECT role_id, count(*) AS user_count FROM users WHERE role_id IS NOT NULL GROUP BY role_id;

-- name: ListUsersByRoleID :many
SELECT id, username, email, created_at FROM users WHERE role_id = $1 ORDER BY created_at ASC;

-- name: AssignUsersToRole :execrows
UPDATE users SET role_id = $1 WHERE id = ANY($2::text[]);

-- name: RemoveUsersFromRole :execrows
UPDATE users SET role_id = sqlc.narg('new_role_id') WHERE id = ANY(sqlc.arg('user_ids')::text[]) AND role_id = sqlc.arg('role_id');

-- name: SetTwoFactorPending :exec
UPDATE users SET two_factor_secret = $2, two_factor_backup_codes = $3 WHERE id = $1;

-- name: EnableTwoFactor :exec
UPDATE users SET two_factor_enabled = true, two_factor_verified_at = now() WHERE id = $1;

-- name: DisableTwoFactor :exec
UPDATE users SET two_factor_enabled = false, two_factor_secret = NULL, two_factor_backup_codes = NULL, two_factor_verified_at = NULL
WHERE id = $1;

-- name: UpdateTwoFactorBackupCodes :exec
UPDATE users SET two_factor_backup_codes = $2 WHERE id = $1;
