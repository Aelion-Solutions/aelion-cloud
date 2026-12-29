-- Server queries (ports the Prisma access in backend/services/servers/*
-- and backend/services/servers/routes/crud.ts).
--
-- Scope note (phase 3a): the `type` REST field has no DB column (dropped -
-- see migrations/00001_init.sql); callers filter by a resolved `software_in`
-- list instead of a `type` column.

-- name: FindServerIDByName :one
SELECT id FROM servers WHERE name = $1 LIMIT 1;

-- name: GetServerByID :one
SELECT * FROM servers WHERE id = $1;

-- name: GetServerByIDWithGroup :one
SELECT s.*, g.name AS group_name
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
WHERE s.id = $1;

-- name: ListServers :many
SELECT * FROM servers
WHERE (sqlc.narg('group_id')::text IS NULL OR group_id = sqlc.narg('group_id'))
  AND (sqlc.narg('node_id')::text IS NULL OR node_id = sqlc.narg('node_id'))
  AND (sqlc.narg('status')::server_status IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('software_in')::text[] IS NULL OR software::text = ANY(sqlc.narg('software_in')::text[]))
  AND (sqlc.narg('ids')::text[] IS NULL OR id = ANY(sqlc.narg('ids')::text[]))
ORDER BY created_at ASC;

-- name: CreateServer :one
INSERT INTO servers (
  id, name, group_id, node_id, software, version, custom_jar_url, proxy_mode,
  status, management_type, port, memory, disk, cores, max_players, current_players,
  template_id, template_revision, java_path, jvm_args, server_args, environment,
  auto_start, auto_start_on_boot, restart_on_crash, max_restarts, modules
) VALUES (
  $1, $2, $3, $4, $5, $6, $7, $8,
  'PROVISIONING', $9, $10, $11, $12, $13, $14, 0,
  $15, $16, $17, $18, $19, $20,
  $21, $22, $23, $24, sqlc.narg('modules')
)
RETURNING *;

-- name: UpdateServerRow :one
UPDATE servers SET
  name               = $2,
  group_id           = $3,
  proxy_mode         = $4,
  memory             = $5,
  disk               = $6,
  cores              = $7,
  max_players        = $8,
  auto_start         = $9,
  auto_start_on_boot = $10,
  restart_on_crash   = $11,
  max_restarts       = $12,
  jvm_args           = $13,
  server_args        = $14,
  environment        = $15
WHERE id = $1
RETURNING *;

-- name: SetServerOwner :exec
UPDATE servers SET owner_id = $2 WHERE id = $1;

-- name: DeleteServer :exec
DELETE FROM servers WHERE id = $1;

-- name: FindServerPortConflictOnNode :one
SELECT id FROM servers WHERE node_id = $1 AND port = $2 LIMIT 1;

-- name: ListServerPortsExcluding :many
SELECT port FROM servers
WHERE node_id = sqlc.arg('node_id')
  AND (sqlc.arg('exclude_server_id')::text = '' OR id <> sqlc.arg('exclude_server_id')::text);

-- name: FindServerIDOnNode :one
SELECT id FROM servers WHERE id = $1 AND node_id = $2;

-- ==================== daemon event lifecycle (phase 3b) ====================
-- Ports buildServerStatusLifecycleUpdate (backend/rpc/server-status-lifecycle.ts)
-- as four targeted updates instead of one dynamic query, since each status
-- branch touches a different, statically-known field set.

-- name: UpdateServerStatusRunning :exec
UPDATE servers SET
  status = 'RUNNING',
  started_at = $2,
  stopped_at = NULL,
  last_boot_duration_ms = COALESCE(sqlc.narg('boot_duration_ms')::integer, last_boot_duration_ms),
  last_error = NULL
WHERE id = $1;

-- name: UpdateServerStatusStarting :exec
UPDATE servers SET status = 'STARTING', last_error = NULL WHERE id = $1;

-- name: UpdateServerStatusTerminal :exec
UPDATE servers SET
  status = sqlc.arg('status')::server_status,
  stopped_at = $2,
  current_players = 0,
  last_error = COALESCE(sqlc.narg('last_error'), last_error)
WHERE id = $1;

-- name: ReleaseServerFromGroup :one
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
WHERE servers.id = $1 AND management_type = 'GROUP'
RETURNING *;

-- name: UpdateServerStatusOnly :exec
UPDATE servers SET status = sqlc.arg('status')::server_status WHERE id = $1;

-- name: UpdateServerProxyMode :exec
UPDATE servers SET proxy_mode = $2 WHERE id = $1;

-- name: SetServerErrorStatus :exec
UPDATE servers SET status = 'ERROR', last_error = $2 WHERE id = $1;

-- name: PersistPlayerCountIfChanged :exec
-- Ports persistPlayerCount (backend/utils/player-count.ts).
UPDATE servers SET current_players = $2 WHERE id = $1 AND current_players <> $2;

-- name: UpdateServerVersionRecord :one
-- Ports updateServerVersionRecord (backend/services/servers/change-version-helpers.ts).
UPDATE servers SET
  version = $2,
  custom_jar_url = COALESCE(sqlc.narg('custom_jar_url'), custom_jar_url),
  status = 'STOPPED',
  last_error = NULL
WHERE id = $1
RETURNING *;

-- name: ListStaleProvisioningServers :many
SELECT id, node_id FROM servers
WHERE status = 'PROVISIONING' AND created_at < $1
LIMIT 100;

-- name: MarkServerErrorIfProvisioning :one
UPDATE servers SET status = 'ERROR', stopped_at = now()
WHERE id = $1 AND status = 'PROVISIONING'
RETURNING node_id;

-- name: ListServersForDesiredSync :many
SELECT id, name, node_id, status, auto_start, auto_start_on_boot, memory, port,
       max_players, java_path, jvm_args, server_args, environment,
       restart_on_crash, max_restarts
FROM servers
WHERE node_id = $1;

-- name: GetTemplateDefaultsByID :one
SELECT default_ram, default_disk, default_cores, revision, modules FROM templates WHERE id = $1;

-- name: GetTemplateForApplyByID :one
SELECT id, name, allowed_node_ids FROM templates WHERE id = $1;

-- name: GetNodeWithResourcesByID :one
SELECT n.is_draining, r.*
FROM nodes n
JOIN node_resources r ON r.node_id = n.id
WHERE n.id = $1;

-- name: ListNodesWithResourcesByIDs :many
SELECT r.*
FROM node_resources r
JOIN nodes n ON n.id = r.node_id
WHERE r.node_id = ANY(sqlc.arg('ids')::text[]) AND n.is_draining = false;

-- name: IncrementNodeAllocatedResources :exec
UPDATE node_resources SET
  allocated_memory_mb = allocated_memory_mb + sqlc.arg('memory_delta')::integer,
  allocated_disk_mb    = allocated_disk_mb + sqlc.arg('disk_delta')::bigint,
  allocated_cpu_cores  = allocated_cpu_cores + sqlc.arg('cores_delta')::double precision
WHERE node_id = sqlc.arg('node_id');

-- name: ListServersWithSnapshotScheduleEnabled :many
-- Ports backend/services/backups/scheduler.ts's tickScheduler prisma
-- query (the interval-due check itself stays in Go so it's unit-testable).
SELECT id, name, node_id, snapshot_schedule_interval_minutes, snapshot_schedule_last_run_at,
       snapshot_schedule_include_worlds, snapshot_schedule_include_logs, snapshot_schedule_include_cache,
       snapshot_offsite_enabled, snapshot_offsite_target, snapshot_offsite_config
FROM servers
WHERE snapshot_schedule_enabled = true AND snapshot_schedule_interval_minutes IS NOT NULL;

-- name: SetSnapshotScheduleLastRunAt :exec
UPDATE servers SET snapshot_schedule_last_run_at = $2 WHERE id = $1;

-- name: SetServerModules :one
UPDATE servers SET modules = sqlc.narg('modules')
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: SetServerModuleState :exec
UPDATE servers SET module_state = sqlc.narg('module_state')
WHERE id = sqlc.arg('id');

-- name: GetServerModuleSources :one
SELECT
  s.id, s.name, s.node_id, s.software, s.version, s.group_id, s.modules, s.module_state,
  g.type AS group_type, g.module_overrides,
  t.id AS template_id, t.name AS template_name, t.modules AS template_modules
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
LEFT JOIN templates t ON t.id = COALESCE(s.template_id, g.template_id)
WHERE s.id = $1;

-- name: ListGroupModuleSources :many
SELECT
  s.id, s.name, s.node_id, s.software, s.version, s.group_id, s.modules, s.module_state,
  g.type AS group_type, g.module_overrides,
  t.id AS template_id, t.name AS template_name, t.modules AS template_modules
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
LEFT JOIN templates t ON t.id = COALESCE(s.template_id, g.template_id)
WHERE s.group_id = $1
ORDER BY s.name;
