-- server_members / access queries (ports backend/services/server-access.ts
-- and the members endpoints in backend/services/servers/routes/crud.ts).
--
-- Scope note (phase 3a): group ownership/membership is included in the access
-- resolution (server_groups / group_members already exist in the schema),
-- matching server-access.ts, even though group CRUD itself is a later phase.

-- name: UpsertServerMember :exec
INSERT INTO server_members (id, server_id, user_id, level)
VALUES ($1, $2, $3, $4)
ON CONFLICT (server_id, user_id) DO UPDATE SET level = EXCLUDED.level;

-- name: ListServerMembersWithUser :many
SELECT sm.id, sm.server_id, sm.user_id, sm.level, sm.created_at, sm.updated_at,
       u.username, u.email
FROM server_members sm
JOIN users u ON u.id = sm.user_id
WHERE sm.server_id = $1
ORDER BY sm.created_at ASC;

-- name: DeleteServerMember :exec
DELETE FROM server_members WHERE server_id = $1 AND user_id = $2;

-- name: GetServerAccessContext :one
SELECT
  s.owner_id AS server_owner_id,
  s.group_id AS group_id,
  g.owner_id AS group_owner_id,
  sm.level   AS server_member_level,
  gm.level   AS group_member_level
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
LEFT JOIN server_members sm ON sm.server_id = s.id AND sm.user_id = sqlc.arg('user_id')
LEFT JOIN group_members gm ON gm.group_id = s.group_id AND gm.user_id = sqlc.arg('user_id')
WHERE s.id = sqlc.arg('server_id');

-- name: ListAccessibleServerIDs :many
SELECT DISTINCT s.id
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
WHERE s.owner_id = sqlc.arg('user_id')
   OR g.owner_id = sqlc.arg('user_id')
   OR EXISTS (
     SELECT 1 FROM server_members sm
     WHERE sm.server_id = s.id AND sm.user_id = sqlc.arg('user_id')
       AND sm.level = ANY(sqlc.arg('levels')::server_access_level[])
   )
   OR EXISTS (
     SELECT 1 FROM group_members gm
     WHERE gm.group_id = s.group_id AND gm.user_id = sqlc.arg('user_id')
       AND gm.level = ANY(sqlc.arg('levels')::server_access_level[])
   );

-- name: GetUserRoleAndPermissions :one
SELECT r.slug AS role_slug, u.permissions
FROM users u
LEFT JOIN roles r ON r.id = u.role_id
WHERE u.id = $1 AND u.is_active = true;

-- name: GetUserAuthStatus :one
SELECT is_active
FROM users
WHERE id = $1;

-- name: ListAccessibleGroupIDs :many
-- Ports getAccessibleGroupIds from backend/services/group-access.ts
-- (non-admin branch; admin bypass is resolved in Go before calling this).
SELECT DISTINCT g.id
FROM server_groups g
LEFT JOIN group_members gm ON gm.group_id = g.id AND gm.user_id = sqlc.arg('user_id')
WHERE g.owner_id = sqlc.arg('user_id')
   OR (gm.user_id IS NOT NULL AND gm.level = ANY(sqlc.arg('levels')::server_access_level[]));
