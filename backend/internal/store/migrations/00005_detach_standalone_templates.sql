-- +goose Up
UPDATE servers
SET template_id = NULL, template_revision = NULL
WHERE management_type = 'STANDALONE';

-- +goose Down
-- Standalone template assignments cannot be restored after detach.
SELECT 1;
