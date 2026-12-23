-- server_relations queries (ports backend/services/topology/relations.ts).

-- name: ListChildrenOfProxy :many
SELECT r.id, r.parent_id, r.child_id, r.role, r.config_name, r.address_override, r.created_at,
       p.name AS parent_name,
       c.name AS child_name, c.status AS child_status, c.port AS child_port,
       c.group_id AS child_group_id, c.max_players AS child_max_players,
       c.current_players AS child_current_players,
       g.player_distribution AS child_player_distribution,
       n.hostname AS child_hostname
FROM server_relations r
JOIN servers p ON p.id = r.parent_id
JOIN servers c ON c.id = r.child_id
JOIN nodes n ON n.id = c.node_id
LEFT JOIN server_groups g ON g.id = c.group_id
WHERE r.parent_id = $1
ORDER BY r.created_at ASC;

-- name: ListParentsOfServer :many
SELECT r.id, r.parent_id, r.child_id, r.role, r.config_name, r.address_override, r.created_at,
       p.name AS parent_name,
       c.name AS child_name, c.status AS child_status, c.port AS child_port,
       c.group_id AS child_group_id, c.max_players AS child_max_players,
       c.current_players AS child_current_players,
       g.player_distribution AS child_player_distribution,
       n.hostname AS child_hostname
FROM server_relations r
JOIN servers p ON p.id = r.parent_id
JOIN servers c ON c.id = r.child_id
JOIN nodes n ON n.id = c.node_id
LEFT JOIN server_groups g ON g.id = c.group_id
WHERE r.child_id = $1
ORDER BY r.created_at ASC;

-- name: ListProxyRelationEdges :many
SELECT r.parent_id, r.child_id, p.name AS parent_name
FROM server_relations r
JOIN servers p ON p.id = r.parent_id
ORDER BY r.created_at ASC;

-- name: GetServerRelation :one
SELECT * FROM server_relations WHERE parent_id = $1 AND child_id = $2;

-- name: FindOtherProxyParentForChild :one
-- Ports assertSingleProxyParent: any parent other than the given one.
SELECT r.parent_id, p.name AS parent_name
FROM server_relations r
JOIN servers p ON p.id = r.parent_id
WHERE r.child_id = $1 AND r.parent_id <> $2
LIMIT 1;

-- name: ListSiblingRelations :many
-- Ports assertUniqueRegistryName: other children of the same proxy.
SELECT r.child_id, r.config_name, c.name AS child_name
FROM server_relations r
JOIN servers c ON c.id = r.child_id
WHERE r.parent_id = $1 AND r.child_id <> $2;

-- name: UpsertServerRelation :one
INSERT INTO server_relations (id, parent_id, child_id, role, config_name, address_override)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (parent_id, child_id) DO UPDATE SET
  role             = EXCLUDED.role,
  config_name      = EXCLUDED.config_name,
  address_override = EXCLUDED.address_override
RETURNING *;

-- name: DeleteServerRelation :execrows
DELETE FROM server_relations WHERE parent_id = $1 AND child_id = $2;

-- name: DeleteServerRelationsForChild :many
DELETE FROM server_relations WHERE child_id = $1
RETURNING parent_id;

-- name: CountServerRelationsForChild :one
-- Ports serverHasProxyInFront's relation check.
SELECT count(*) FROM server_relations WHERE child_id = $1;
