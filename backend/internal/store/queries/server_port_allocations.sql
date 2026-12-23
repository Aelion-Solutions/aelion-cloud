-- server_port_allocations queries (ports backend/services/ports/allocations.ts).
-- Scope note (phase 3a): only the PRIMARY allocation path is needed by
-- servers CRUD; AERO_CONTROL / EXTRA belong to the Aero sub-phase.

-- name: ListServerPortsForNode :many
SELECT port FROM servers WHERE node_id = $1;

-- name: ListAllocatedPortsForNode :many
SELECT port FROM server_port_allocations WHERE node_id = $1;

-- name: UpsertPrimaryPortAllocation :exec
INSERT INTO server_port_allocations (id, server_id, node_id, port, kind, label)
VALUES ($1, $2, $3, $4, 'PRIMARY', '')
ON CONFLICT (server_id, kind, label) DO UPDATE SET
  node_id = EXCLUDED.node_id,
  port    = EXCLUDED.port;

-- ==================== visible ports (phase 3c: routes/ports.ts) ====================

-- name: ListVisiblePortAllocations :many
-- Ports listVisiblePortAllocations (AERO_CONTROL stays hidden).
SELECT * FROM server_port_allocations
WHERE server_id = $1 AND kind IN ('PRIMARY', 'EXTRA')
ORDER BY kind ASC, port ASC;

-- name: CreateExtraPortAllocation :one
INSERT INTO server_port_allocations (id, server_id, node_id, port, kind, label)
VALUES ($1, $2, $3, $4, 'EXTRA', $5)
RETURNING *;

-- name: GetExtraPortAllocation :one
SELECT * FROM server_port_allocations
WHERE id = $1 AND server_id = $2 AND kind = 'EXTRA';

-- name: DeletePortAllocationByID :exec
DELETE FROM server_port_allocations WHERE id = $1;
