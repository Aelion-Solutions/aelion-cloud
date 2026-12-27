-- Node queries (ports the Prisma access in backend/services/nodes/* and
-- backend/rpc/daemon-service.ts / middleware/daemon-auth.ts).

-- name: GetNodeByID :one
SELECT * FROM nodes WHERE id = $1;

-- name: ListNodes :many
SELECT * FROM nodes ORDER BY created_at ASC;

-- name: FindNodeIDByName :one
SELECT id FROM nodes WHERE name = $1 LIMIT 1;

-- name: FindNodeNameConflict :one
SELECT id FROM nodes WHERE name = $1 AND id <> $2 LIMIT 1;

-- name: CreateNode :one
INSERT INTO nodes (id, name, hostname, location, tags)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateNodeRow :exec
UPDATE nodes SET
  name             = $2,
  hostname         = $3,
  location         = $4,
  tags             = $5,
  status           = $6,
  is_draining      = $7,
  drain_started_at = $8,
  drain_reason     = $9
WHERE id = $1;

-- name: DeleteNode :exec
DELETE FROM nodes WHERE id = $1;

-- name: CountServersOnNode :one
SELECT count(*) FROM servers WHERE node_id = $1;

-- name: ListServersBasicByIDs :many
SELECT id, name, status, port FROM servers WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: UpdateNodeDrain :one
UPDATE nodes SET
  status           = $2,
  is_draining      = $3,
  drain_started_at = $4,
  drain_reason     = $5
WHERE id = $1
RETURNING *;

-- name: UpdateNodeStatus :exec
UPDATE nodes SET status = $2 WHERE id = $1;

-- name: UpdateNodeLastHeartbeat :exec
UPDATE nodes SET last_heartbeat = $2 WHERE id = $1;

-- name: ListRecentlyActiveNodeIDs :many
SELECT id FROM nodes
WHERE last_heartbeat IS NOT NULL AND last_heartbeat >= $1;

-- name: IsNodeRecentlyActive :one
SELECT EXISTS(
  SELECT 1 FROM nodes
  WHERE id = $1 AND last_heartbeat IS NOT NULL AND last_heartbeat >= $2
)::bool;

-- ==================== node_resources ====================

-- name: GetNodeResourcesByNodeID :one
SELECT * FROM node_resources WHERE node_id = $1;

-- name: ListNodeResources :many
SELECT * FROM node_resources;

-- name: CreateNodeResources :exec
INSERT INTO node_resources (
  id, node_id, total_cpu_cores, total_memory_mb, total_disk_mb,
  cpu_warning_threshold, memory_warning_threshold, disk_warning_threshold
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: UpdateNodeResourcesRow :exec
UPDATE node_resources SET
  total_memory_mb             = $2,
  total_disk_mb               = $3,
  cpu_warning_threshold       = $4,
  memory_warning_threshold    = $5,
  disk_warning_threshold      = $6,
  max_allocatable_cpu_cores   = $7,
  max_allocatable_memory_mb   = $8,
  max_allocatable_disk_mb     = $9,
  reserved_cpu_cores          = $10,
  reserved_memory_mb          = $11,
  reserved_disk_mb            = $12,
  allow_cpu_overallocation    = $13,
  allow_memory_overallocation = $14,
  port_range_start            = $15,
  port_range_end              = $16,
  reserved_ports              = $17
WHERE node_id = $1;

-- name: UpdateNodeResourceTotals :exec
UPDATE node_resources SET
  total_cpu_cores = COALESCE(sqlc.narg('total_cpu_cores'), total_cpu_cores),
  total_memory_mb = COALESCE(sqlc.narg('total_memory_mb'), total_memory_mb),
  total_disk_mb   = COALESCE(sqlc.narg('total_disk_mb'), total_disk_mb)
WHERE node_id = $1;

-- name: UpdateNodeAllocatedResources :exec
UPDATE node_resources SET
  allocated_cpu_cores = $2,
  allocated_memory_mb = $3,
  allocated_disk_mb   = $4
WHERE node_id = $1;

-- name: SumServerResourcesForNode :one
SELECT
  COALESCE(SUM(memory), 0)::bigint            AS memory,
  COALESCE(SUM(disk), 0)::bigint              AS disk,
  COALESCE(SUM(cores), 0)::double precision   AS cores
FROM servers
WHERE node_id = $1
  AND status <> 'ERROR'
  AND (sqlc.arg(exclude_server_id)::text = '' OR id <> sqlc.arg(exclude_server_id)::text);

-- ==================== node_security ====================

-- name: GetNodeSecurityByNodeID :one
SELECT * FROM node_security WHERE node_id = $1;

-- name: ListNodeSecurity :many
SELECT * FROM node_security;

-- name: CreateNodeSecurity :exec
INSERT INTO node_security (id, node_id, is_registered) VALUES ($1, $2, false);

-- name: UpsertNodeSecurityRegistrationToken :exec
INSERT INTO node_security (id, node_id, registration_token, token_expires_at, is_registered)
VALUES ($1, $2, $3, $4, false)
ON CONFLICT (node_id) DO UPDATE SET
  registration_token = EXCLUDED.registration_token,
  token_expires_at   = EXCLUDED.token_expires_at,
  is_registered      = false;

-- name: RegisterNodeSecurity :execrows
UPDATE node_security SET
  public_key          = $2,
  backend_public_key  = $3,
  backend_private_key = $4,
  registration_token  = NULL,
  token_expires_at    = NULL,
  is_registered       = true,
  key_fingerprint     = $5,
  key_created_at      = $6,
  key_rotation_due    = $7,
  last_auth_at        = $8,
  auth_failures       = 0,
  locked_until        = NULL
WHERE node_id = $1
  AND registration_token = sqlc.arg('expected_registration_token')::text
  AND token_expires_at > NOW();

-- name: RotateNodeSecurityKeys :exec
UPDATE node_security SET
  public_key          = $2,
  backend_public_key  = $3,
  backend_private_key = $4,
  key_fingerprint     = $5,
  key_created_at      = $6,
  key_rotation_due    = $7
WHERE node_id = $1;

-- name: RevokeNodeSecurity :exec
UPDATE node_security SET
  public_key          = NULL,
  backend_public_key  = NULL,
  backend_private_key = NULL,
  registration_token  = NULL,
  token_expires_at    = NULL,
  is_registered       = false,
  key_fingerprint     = NULL,
  key_created_at      = NULL,
  key_rotation_due    = NULL,
  last_auth_at        = NULL,
  auth_failures       = 0,
  locked_until        = NULL
WHERE node_id = $1;

-- name: MigrateNodeSecurity :exec
UPDATE node_security SET
  is_registered       = false,
  public_key          = NULL,
  backend_public_key  = $2,
  backend_private_key = $3,
  registration_token  = $4,
  token_expires_at    = $5,
  key_fingerprint     = NULL,
  key_created_at      = NULL,
  key_rotation_due    = NULL,
  last_auth_at        = NULL,
  auth_failures       = 0,
  locked_until        = NULL
WHERE node_id = $1;

-- name: FindNodeSecurityFingerprintConflict :one
SELECT node_id FROM node_security
WHERE node_id <> $1 AND is_registered = true AND key_fingerprint = $2
LIMIT 1;

-- name: UpdateNodeSecurityAuthFailures :exec
UPDATE node_security SET auth_failures = $2 WHERE node_id = $1;

-- name: LockNodeSecurity :exec
UPDATE node_security SET auth_failures = $2, locked_until = $3 WHERE node_id = $1;

-- name: ResetNodeSecurityAuth :exec
UPDATE node_security SET auth_failures = 0, locked_until = NULL, last_auth_at = $2 WHERE node_id = $1;

-- name: ListOverdueNodeSecurity :many
SELECT s.node_id, s.key_rotation_due, n.name AS node_name
FROM node_security s
JOIN nodes n ON n.id = s.node_id
WHERE s.is_registered = true
  AND s.key_rotation_due IS NOT NULL
  AND s.key_rotation_due <= $1;

-- ==================== node_hardware ====================

-- name: GetNodeHardwareByNodeID :one
SELECT * FROM node_hardware WHERE node_id = $1;

-- name: ListNodeHardware :many
SELECT * FROM node_hardware;

-- name: UpsertNodeHardware :exec
INSERT INTO node_hardware (
  id, node_id, cpu_model, cpu_cores, cpu_threads, cpu_frequency_mhz,
  total_memory_mb, available_memory_mb, total_disk_mb, available_disk_mb,
  disk_type, platform, platform_version, architecture, hostname, daemon_version
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (node_id) DO UPDATE SET
  cpu_model           = COALESCE(EXCLUDED.cpu_model, node_hardware.cpu_model),
  cpu_cores           = COALESCE(EXCLUDED.cpu_cores, node_hardware.cpu_cores),
  cpu_threads         = COALESCE(EXCLUDED.cpu_threads, node_hardware.cpu_threads),
  cpu_frequency_mhz   = COALESCE(EXCLUDED.cpu_frequency_mhz, node_hardware.cpu_frequency_mhz),
  total_memory_mb     = COALESCE(EXCLUDED.total_memory_mb, node_hardware.total_memory_mb),
  available_memory_mb = COALESCE(EXCLUDED.available_memory_mb, node_hardware.available_memory_mb),
  total_disk_mb       = COALESCE(EXCLUDED.total_disk_mb, node_hardware.total_disk_mb),
  available_disk_mb   = COALESCE(EXCLUDED.available_disk_mb, node_hardware.available_disk_mb),
  disk_type           = COALESCE(EXCLUDED.disk_type, node_hardware.disk_type),
  platform            = COALESCE(EXCLUDED.platform, node_hardware.platform),
  platform_version    = COALESCE(EXCLUDED.platform_version, node_hardware.platform_version),
  architecture        = COALESCE(EXCLUDED.architecture, node_hardware.architecture),
  hostname            = COALESCE(EXCLUDED.hostname, node_hardware.hostname),
  daemon_version      = COALESCE(EXCLUDED.daemon_version, node_hardware.daemon_version);

-- ==================== node_config ====================

-- name: GetNodeConfigByNodeID :one
SELECT * FROM node_config WHERE node_id = $1;

-- name: ListNodeConfigs :many
SELECT * FROM node_config;

-- name: CreateNodeConfig :exec
INSERT INTO node_config (id, node_id) VALUES ($1, $2);

-- name: UpsertNodeConfig :one
INSERT INTO node_config (id, node_id, config, config_version)
VALUES ($1, $2, $3, $4)
ON CONFLICT (node_id) DO UPDATE SET
  config         = EXCLUDED.config,
  config_version = EXCLUDED.config_version
RETURNING *;

-- name: SetNodeConfigPushedAt :exec
UPDATE node_config SET pushed_at = $2 WHERE node_id = $1;

-- name: UpsertNodeConfigPushedAt :exec
INSERT INTO node_config (id, node_id, config, config_version, pushed_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (node_id) DO UPDATE SET pushed_at = EXCLUDED.pushed_at;
