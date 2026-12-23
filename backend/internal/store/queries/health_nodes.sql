-- name: ListNodesHealth :many
SELECT
  n.id, n.name, n.status, n.is_draining, n.last_heartbeat,
  COALESCE(ns.is_registered, false) AS is_registered,
  ns.key_rotation_due
FROM nodes n
LEFT JOIN node_security ns ON ns.node_id = n.id
ORDER BY n.name ASC;
