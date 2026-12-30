-- groups.sql ports backend/services/groups/* and routes/groups.ts queries.

-- name: ListServerGroups :many
SELECT
  g.id, g.name, g.description, g.type, g.template_id, g.template_deploy,
  g.scaling, g.server_config, g.node_selector, g.player_distribution,
  g.static_template_policy, g.status, g.owner_id, g.created_at, g.updated_at,
  g.module_overrides,
  t.id AS template_row_id, t.name AS template_name, t.revision AS template_revision,
  t.file_count AS template_file_count, t.checksum AS template_checksum
FROM server_groups g
LEFT JOIN templates t ON t.id = g.template_id
WHERE (sqlc.narg('ids')::text[] IS NULL OR g.id = ANY(sqlc.narg('ids')::text[]))
ORDER BY g.name ASC;

-- name: GetServerGroupByID :one
SELECT
  g.id, g.name, g.description, g.type, g.template_id, g.template_deploy,
  g.scaling, g.server_config, g.node_selector, g.player_distribution,
  g.static_template_policy, g.status, g.owner_id, g.created_at, g.updated_at,
  g.module_overrides,
  t.id AS template_row_id, t.name AS template_name, t.revision AS template_revision,
  t.file_count AS template_file_count, t.checksum AS template_checksum
FROM server_groups g
LEFT JOIN templates t ON t.id = g.template_id
WHERE g.id = $1;

-- name: FindServerGroupIDByName :one
SELECT id FROM server_groups WHERE name = $1 LIMIT 1;

-- name: FindServerGroupIDByNameExcluding :one
SELECT id FROM server_groups WHERE name = $1 AND id <> $2 LIMIT 1;

-- name: InsertServerGroup :one
INSERT INTO server_groups (
  id, name, description, type, template_id, template_deploy, scaling,
  server_config, node_selector, player_distribution, static_template_policy, status
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: UpdateServerGroupFields :one
UPDATE server_groups
SET
  name = COALESCE(sqlc.narg('name'), name),
  description = COALESCE(sqlc.narg('description'), description),
  type = COALESCE(sqlc.narg('type'), type),
  template_id = COALESCE(sqlc.narg('template_id'), template_id),
  template_deploy = COALESCE(sqlc.narg('template_deploy'), template_deploy),
  scaling = COALESCE(sqlc.narg('scaling'), scaling),
  server_config = COALESCE(sqlc.narg('server_config'), server_config),
  node_selector = COALESCE(sqlc.narg('node_selector'), node_selector),
  player_distribution = COALESCE(sqlc.narg('player_distribution'), player_distribution),
  static_template_policy = COALESCE(sqlc.narg('static_template_policy'), static_template_policy),
  status = COALESCE(sqlc.narg('status'), status)
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateServerGroupScaling :exec
UPDATE server_groups SET scaling = $2 WHERE id = $1;

-- name: UpdateServerGroupTemplateDeploy :exec
UPDATE server_groups SET template_deploy = $2 WHERE id = $1;

-- name: UpdateServerGroupStatus :exec
UPDATE server_groups SET status = $2 WHERE id = $1;

-- name: UpdateServerGroupStatusUnlessPaused :exec
-- For automatic status changes: a pause made by a person in the meantime stays.
UPDATE server_groups SET status = $2 WHERE id = $1 AND status <> 'PAUSED';

-- name: SetServerGroupOwner :exec
UPDATE server_groups SET owner_id = $2 WHERE id = $1;

-- name: DeleteServerGroup :exec
DELETE FROM server_groups WHERE id = $1;

-- name: CountServersInGroup :one
SELECT count(*)::bigint FROM servers WHERE group_id = $1;

-- name: CountStaticGroupMembers :one
SELECT count(*)::bigint FROM servers
WHERE group_id = $1 AND management_type = 'STANDALONE';

-- name: ListGroupServerSummaries :many
SELECT id, template_id, template_revision, status, current_players, management_type
FROM servers
WHERE group_id = $1
ORDER BY name ASC;

-- name: ListGroupServersForScaler :many
SELECT
  id, name, node_id, port, status, memory, current_players, max_players,
  auto_start, template_id, template_revision, management_type
FROM servers
WHERE group_id = $1
  AND (
    sqlc.narg('include_standalone')::boolean IS TRUE
    OR management_type = 'GROUP'
  )
ORDER BY name ASC;

-- name: ListServerSummariesOfGroups :many
SELECT group_id, node_id, id, template_id, template_revision, status, current_players, management_type
FROM servers
WHERE group_id = ANY(sqlc.arg('group_ids')::text[])
ORDER BY name ASC;

-- name: ReleaseServersFromGroup :execrows
UPDATE servers
SET group_id = NULL, management_type = 'STANDALONE',
  -- The server leaves its template behind, so it keeps the list it had there. A
  -- group with differences on a template without a list started from the plugin
  -- rules, and what those gave the server is only known from its last start.
  modules = (
    SELECT CASE
      WHEN g.module_overrides IS NULL THEN COALESCE(t.modules, servers.modules)
      WHEN t.modules IS NULL AND servers.module_state->>'syncedAt' IS NULL THEN servers.modules
      ELSE COALESCE((
        SELECT jsonb_agg(CASE WHEN t.modules IS NOT NULL THEN m
          ELSE jsonb_build_object('id', m->'id', 'required', COALESCE(m->'required', 'false'::jsonb)) END)
        FROM jsonb_array_elements(CASE
          WHEN t.modules IS NOT NULL THEN t.modules
          WHEN jsonb_typeof(servers.module_state->'modules') = 'array' THEN servers.module_state->'modules'
          ELSE '[]'::jsonb END) m
        WHERE NOT COALESCE(g.module_overrides->'remove', '[]'::jsonb) @> jsonb_build_array(m->'id')
          AND NOT EXISTS (
            SELECT 1 FROM jsonb_array_elements(COALESCE(g.module_overrides->'add', '[]'::jsonb)) a WHERE a->'id' = m->'id'
          )
      ), '[]'::jsonb) || COALESCE(g.module_overrides->'add', '[]'::jsonb)
    END
    FROM server_groups g LEFT JOIN templates t ON t.id = COALESCE(servers.template_id, g.template_id)
    WHERE g.id = servers.group_id
  )
WHERE group_id = $1;

-- name: ListServerIDsInGroup :many
SELECT id FROM servers WHERE group_id = $1;

-- name: ListServerGroupsForScaler :many
SELECT
  id, name, type, status, template_id, template_deploy, scaling,
  server_config, node_selector, owner_id
FROM server_groups
WHERE status::text = ANY(sqlc.arg('statuses')::text[])
ORDER BY name ASC;

-- name: GetServerGroupScalerRow :one
SELECT
  id, name, type, status, template_id, template_deploy, scaling,
  server_config, node_selector, owner_id
FROM server_groups
WHERE id = $1;

-- name: GetServerGroupScaling :one
SELECT scaling FROM server_groups WHERE id = $1;

-- name: GetServerGroupForDrain :one
SELECT id, name, status, scaling, template_deploy FROM server_groups WHERE id = $1;

-- name: GetServerGroupOwner :one
SELECT owner_id FROM server_groups WHERE id = $1;

-- name: ListGroupMembersWithUser :many
SELECT gm.id, gm.group_id, gm.user_id, gm.level, gm.created_at, gm.updated_at,
       u.username, u.email, u.role_id
FROM group_members gm
JOIN users u ON u.id = gm.user_id
WHERE gm.group_id = $1
ORDER BY gm.created_at ASC;

-- name: UpsertGroupMember :exec
INSERT INTO group_members (id, group_id, user_id, level)
VALUES ($1, $2, $3, $4)
ON CONFLICT (group_id, user_id) DO UPDATE SET level = EXCLUDED.level;

-- name: DeleteGroupMember :exec
DELETE FROM group_members WHERE group_id = $1 AND user_id = $2;

-- name: GetGroupAccessContext :one
SELECT g.owner_id, gm.level AS member_level
FROM server_groups g
LEFT JOIN group_members gm ON gm.group_id = g.id AND gm.user_id = sqlc.arg('user_id')
WHERE g.id = sqlc.arg('group_id');

-- name: ListDistinctOfflineGroupNodeIDs :many
SELECT DISTINCT node_id
FROM servers
WHERE management_type = 'GROUP'
  AND node_id <> ALL(sqlc.arg('connected_node_ids')::text[]);

-- name: ListGroupManagedServerIDsOnNode :many
SELECT id FROM servers WHERE node_id = $1 AND management_type = 'GROUP';

-- name: ListOwnerLobbyGroupsForAero :many
SELECT
  g.id, g.name, g.scaling,
  s.id AS server_id, s.name AS server_name, s.status, s.software, s.node_id,
  s.max_players, s.current_players, s.group_id, s.management_type
FROM server_groups g
LEFT JOIN servers s ON s.group_id = g.id
WHERE g.owner_id = $1
  AND g.type = 'LOBBY'
  AND g.id <> $2
ORDER BY g.name ASC, s.name ASC;

-- name: SetServerGroupModuleOverrides :one
UPDATE server_groups SET module_overrides = sqlc.narg('module_overrides')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ListServerGroupIDsByTemplate :many
SELECT id FROM server_groups WHERE template_id = $1 ORDER BY id;
