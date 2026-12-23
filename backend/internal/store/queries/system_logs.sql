-- name: InsertSystemLog :exec
INSERT INTO system_logs (id, source, level, message, context, stack_trace, node_id, server_id, user_id, session_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);

-- name: DeleteSystemLogsBefore :execrows
DELETE FROM system_logs WHERE timestamp < $1;
