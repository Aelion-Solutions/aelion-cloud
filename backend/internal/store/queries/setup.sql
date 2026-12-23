-- name: GetSetupState :one
SELECT * FROM setup_state WHERE id = 'setup';

-- name: EnsureSetupState :exec
INSERT INTO setup_state (id, is_completed) VALUES ('setup', false)
ON CONFLICT (id) DO NOTHING;

-- name: CompleteSetup :exec
UPDATE setup_state SET is_completed = true, completed_at = now(), completed_by = $1, initial_admin_id = $1
WHERE id = 'setup';
