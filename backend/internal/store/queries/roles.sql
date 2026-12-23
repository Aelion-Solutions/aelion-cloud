-- name: ListRoles :many
SELECT * FROM roles ORDER BY hierarchy DESC;

-- name: GetRoleByID :one
SELECT * FROM roles WHERE id = $1;

-- name: GetRoleBySlug :one
SELECT * FROM roles WHERE slug = $1;

-- name: CreateRole :one
INSERT INTO roles (id, name, slug, description, color, permissions, hierarchy, is_system, is_default)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: UpdateRole :one
UPDATE roles SET
  name        = coalesce(sqlc.narg('name'), name),
  description = coalesce(sqlc.narg('description'), description),
  color       = coalesce(sqlc.narg('color'), color),
  permissions = coalesce(sqlc.narg('permissions'), permissions),
  hierarchy   = coalesce(sqlc.narg('hierarchy'), hierarchy),
  is_default  = coalesce(sqlc.narg('is_default'), is_default)
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateSystemRoleDefaults :exec
UPDATE roles SET name = $2, description = $3, color = $4, permissions = $5, hierarchy = $6, is_default = $7
WHERE id = $1;

-- name: DeleteRole :execrows
DELETE FROM roles WHERE id = $1;

-- name: UnsetDefaultRoles :exec
UPDATE roles SET is_default = false WHERE is_default = true;

-- name: UnsetOtherDefaultRoles :exec
UPDATE roles SET is_default = false WHERE is_default = true AND id <> $1;

-- name: CountUsersWithRoleID :one
SELECT count(*) FROM users WHERE role_id = $1;
