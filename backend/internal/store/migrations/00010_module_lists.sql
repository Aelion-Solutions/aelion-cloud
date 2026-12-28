-- +goose Up
-- NULL means "no module list": the server keeps the plugin rules it had before.
ALTER TABLE templates ADD COLUMN IF NOT EXISTS modules jsonb;
ALTER TABLE server_groups ADD COLUMN IF NOT EXISTS module_overrides jsonb;
ALTER TABLE servers ADD COLUMN IF NOT EXISTS modules jsonb;
-- What the panel last sent to the server, next to the reported state from Aero.
ALTER TABLE servers ADD COLUMN IF NOT EXISTS module_state jsonb;

-- +goose Down
ALTER TABLE servers DROP COLUMN IF EXISTS module_state;
ALTER TABLE servers DROP COLUMN IF EXISTS modules;
ALTER TABLE server_groups DROP COLUMN IF EXISTS module_overrides;
ALTER TABLE templates DROP COLUMN IF EXISTS modules;
