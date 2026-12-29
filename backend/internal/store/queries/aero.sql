-- Aero plugin queries (ports backend/services/aero/*.ts).
-- Token mint/rotate, config-hash persistence, fleet/group listings for the
-- Aero panel API, and the AERO_CONTROL port-allocation path.

-- ==================== tokens ====================

-- name: ClaimServerAeroTokens :execrows
-- Ports the conditional updateMany in ensureServerAeroTokens: only claims
-- the row (and clears aeroConfigHash to force re-injection) when tokens are
-- still incomplete, so concurrent callers race safely.
UPDATE servers SET
  aero_enabled = true,
  aero_token_hash = $2,
  aero_token_prefix = $3,
  aero_panel_token = $4,
  aero_control_token = $5,
  aero_control_port = $6,
  aero_config_hash = NULL
WHERE id = $1
  AND (aero_enabled = false OR aero_token_hash IS NULL OR aero_panel_token IS NULL OR aero_control_token IS NULL);

-- name: SetServerAeroTokens :exec
-- Ports rotateServerAeroTokens's update (does not touch aeroConfigHash -
-- the hash is content-derived from the token, so it naturally invalidates).
UPDATE servers SET
  aero_enabled = true,
  aero_token_hash = $2,
  aero_token_prefix = $3,
  aero_panel_token = $4,
  aero_control_token = $5
WHERE id = $1;

-- name: SetServerAeroPanelToken :exec
UPDATE servers SET aero_panel_token = $2 WHERE id = $1;

-- name: SetServerAeroControlToken :exec
UPDATE servers SET aero_control_token = $2 WHERE id = $1;

-- name: SetServerAeroConfigHash :exec
UPDATE servers SET aero_config_hash = $2 WHERE id = $1;

-- name: FindServerByAeroTokenHash :one
-- Ports findServerByAeroToken.
SELECT id, name, software, status FROM servers WHERE aero_token_hash = $1;

-- ==================== AERO_CONTROL port allocation ====================

-- name: FindAeroControlPortAllocation :one
SELECT * FROM server_port_allocations WHERE server_id = $1 AND kind = 'AERO_CONTROL' LIMIT 1;

-- name: CreateAeroControlPortAllocation :one
INSERT INTO server_port_allocations (id, server_id, node_id, port, kind, label)
VALUES ($1, $2, $3, $4, 'AERO_CONTROL', '')
RETURNING *;

-- name: SetServerAeroControlPort :exec
UPDATE servers SET aero_control_port = $2 WHERE id = $1;

-- ==================== fleet notify ====================

-- name: ListRunningProxiesByOwner :many
-- Ports the proxies lookup in pushFleetNotifyToProxiesAsync.
SELECT id, node_id, software FROM servers
WHERE owner_id = $1 AND status = 'RUNNING' AND software IN ('VELOCITY', 'BUNGEECORD');

-- ==================== fleet / groups listings (servers.ts) ====================

-- name: GetAeroActorByID :one
SELECT id, owner_id FROM servers WHERE id = $1;

-- name: ListServersByOwnerForAero :many
-- Ports listAeroServersForActor's prisma.server.findMany (+ joined group name).
SELECT s.id, s.name, s.status, s.software, s.node_id, s.max_players, s.current_players,
       s.group_id, s.management_type, g.name AS group_name, r.config_name AS proxy_config_name
FROM servers s
LEFT JOIN server_groups g ON g.id = s.group_id
LEFT JOIN LATERAL (
  SELECT config_name FROM server_relations WHERE child_id = s.id ORDER BY created_at ASC LIMIT 1
) r ON true
WHERE s.owner_id = $1
ORDER BY s.name ASC;

-- name: ListServerGroupsByOwnerForAero :many
-- Ports listAeroGroupsForActor's prisma.serverGroup.findMany (member rows
-- come from ListServersByOwnerForAero, filtered by group_id in Go).
SELECT id, name, status, player_distribution
FROM server_groups
WHERE owner_id = $1
ORDER BY name ASC;

-- ==================== template lookups (create-from-aero) ====================

-- name: GetTemplateAeroFieldsByID :one
SELECT id, server_software, minecraft_version FROM templates WHERE id = $1;

-- name: FindTemplateAeroFieldsByName :one
SELECT id, server_software, minecraft_version FROM templates WHERE name = $1 LIMIT 1;
