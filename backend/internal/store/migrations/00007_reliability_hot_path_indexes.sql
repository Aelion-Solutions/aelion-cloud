-- +goose Up
-- Hot-path non-unique indexes for server name lookups, node registration token
-- lookups, refresh token expiration sweeps, and console log retention queries.
-- Non-unique + IF NOT EXISTS so existing live data migrates safely on Postgres 18.

CREATE INDEX IF NOT EXISTS servers_name_idx
  ON servers (name);

CREATE INDEX IF NOT EXISTS node_security_registration_token_idx
  ON node_security (registration_token)
  WHERE registration_token IS NOT NULL;

CREATE INDEX IF NOT EXISTS refresh_tokens_expires_at_idx
  ON refresh_tokens (expires_at);

CREATE INDEX IF NOT EXISTS console_logs_timestamp_idx
  ON console_logs (timestamp);

-- +goose Down
DROP INDEX IF EXISTS console_logs_timestamp_idx;
DROP INDEX IF EXISTS refresh_tokens_expires_at_idx;
DROP INDEX IF EXISTS node_security_registration_token_idx;
DROP INDEX IF EXISTS servers_name_idx;
