-- Templates domain queries (phase 6a). Ports backend/services/templates/*
-- and Prisma access in routes/templates.ts.

-- name: ListTemplates :many
SELECT * FROM templates ORDER BY name ASC;

-- name: GetTemplateByID :one
SELECT * FROM templates WHERE id = $1;

-- name: GetTemplateNameByID :one
SELECT name FROM templates WHERE id = $1;

-- name: FindTemplateByName :one
SELECT id FROM templates WHERE name = $1 LIMIT 1;

-- name: FindTemplateByNameExcludingID :one
SELECT id FROM templates WHERE name = $1 AND id != $2 LIMIT 1;

-- name: CreateTemplate :one
INSERT INTO templates (
  id, name, description, server_software, minecraft_version, category,
  files, total_size, file_count, default_config, default_ram, allowed_node_ids
) VALUES (
  $1, $2, $3, $4, $5, $6, '[]', 0, 0, $7, $8, $9
)
RETURNING *;

-- name: UpdateTemplate :one
UPDATE templates SET
  name = COALESCE(sqlc.narg('name'), name),
  description = COALESCE(sqlc.narg('description'), description),
  server_software = COALESCE(sqlc.narg('server_software'), server_software),
  minecraft_version = COALESCE(sqlc.narg('minecraft_version'), minecraft_version),
  category = COALESCE(sqlc.narg('category'), category),
  default_config = COALESCE(sqlc.narg('default_config'), default_config),
  default_ram = COALESCE(sqlc.narg('default_ram'), default_ram),
  allowed_node_ids = COALESCE(sqlc.narg('allowed_node_ids'), allowed_node_ids),
  revision = revision + 1
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateTemplateEntryPoint :one
UPDATE templates SET
  entry_point_jar = $2,
  revision = revision + 1
WHERE id = $1
RETURNING *;

-- name: UpdateTemplateFileMetadata :one
UPDATE templates SET
  files = $2,
  total_size = $3,
  file_count = $4,
  checksum = $5,
  entry_point_jar = $6,
  revision = revision + 1
WHERE id = $1
RETURNING *;

-- name: UpdateTemplateChecksum :exec
UPDATE templates SET
  checksum = $2,
  total_size = $3,
  file_count = $4
WHERE id = $1;

-- name: MarkSyncedTemplateNodeSyncOutdated :exec
UPDATE template_node_sync
SET status = 'OUTDATED'
WHERE template_id = $1 AND status = 'SYNCED';

-- name: CountServersUsingTemplate :one
SELECT count(*)::bigint FROM servers
WHERE template_id = $1 AND management_type = 'GROUP';

-- name: CountGroupsUsingTemplate :one
SELECT count(*)::bigint FROM server_groups WHERE template_id = $1;

-- name: DeleteTemplate :exec
DELETE FROM templates WHERE id = $1;

-- name: DeleteTemplateNodeSyncByTemplateID :exec
DELETE FROM template_node_sync WHERE template_id = $1;

-- name: ListTemplateNodeSyncRows :many
SELECT
  tns.id, tns.template_id, tns.node_id, tns.status, tns.synced_at,
  tns.checksum, tns.error_message, tns.created_at, tns.updated_at,
  n.name AS node_name
FROM template_node_sync tns
JOIN nodes n ON n.id = tns.node_id
WHERE tns.template_id = $1
ORDER BY n.name ASC;

-- name: ListAllTemplateNodeSyncRows :many
SELECT
  tns.id, tns.template_id, tns.node_id, tns.status, tns.synced_at,
  tns.checksum, tns.error_message, tns.created_at, tns.updated_at,
  n.name AS node_name
FROM template_node_sync tns
JOIN nodes n ON n.id = tns.node_id
ORDER BY n.name ASC;

-- name: CountServersByTemplate :many
SELECT template_id, count(*)::bigint AS count FROM servers
WHERE template_id IS NOT NULL AND management_type = 'GROUP'
GROUP BY template_id;

-- name: CountGroupsByTemplate :many
SELECT template_id, count(*)::bigint AS count FROM server_groups GROUP BY template_id;

-- name: ListNodesBasic :many
SELECT id, name, status FROM nodes ORDER BY name ASC;

-- name: GetTemplateAllowedNodeIDs :one
SELECT allowed_node_ids FROM templates WHERE id = $1;

-- name: GetTemplateChecksum :one
SELECT checksum FROM templates WHERE id = $1;

-- name: GetTemplateNodeSync :one
SELECT * FROM template_node_sync WHERE template_id = $1 AND node_id = $2;

-- name: ListTemplateNodeSyncForNodes :many
SELECT * FROM template_node_sync
WHERE template_id = $1 AND node_id = ANY($2::text[]);

-- name: UpsertTemplateNodeSync :exec
INSERT INTO template_node_sync (
  id, template_id, node_id, status, checksum, error_message, synced_at
) VALUES (
  $1, $2, $3, $4, $5, $6, $7
)
ON CONFLICT (template_id, node_id) DO UPDATE SET
  status = EXCLUDED.status,
  checksum = COALESCE(EXCLUDED.checksum, template_node_sync.checksum),
  error_message = EXCLUDED.error_message,
  synced_at = EXCLUDED.synced_at;

-- name: UpdateTemplateNodeSyncProgress :exec
-- A late progress report must not reopen a sync that has already ended.
UPDATE template_node_sync SET error_message = $3
WHERE template_id = $1 AND node_id = $2 AND status = 'SYNCING';

-- name: ListTemplateNodeSyncByTemplateID :many
SELECT * FROM template_node_sync WHERE template_id = $1;

-- name: ListAllTemplateIDs :many
SELECT id FROM templates;

-- name: ListTemplateIDsOnNode :many
SELECT template_id FROM template_node_sync WHERE node_id = $1;

-- name: UpdateServerTemplateAssignment :exec
UPDATE servers SET template_id = $2 WHERE id = $1;

-- name: SetTemplateModules :one
-- A module change is a new revision, so groups show as outdated and roll out as usual.
UPDATE templates SET
  modules = sqlc.narg('modules'),
  revision = revision + 1
WHERE id = sqlc.arg('id')
RETURNING *;
