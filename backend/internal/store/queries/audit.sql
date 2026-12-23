-- name: InsertAuditLog :exec
INSERT INTO audit_logs (id, user_id, username, action, resource, resource_id, details, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);
