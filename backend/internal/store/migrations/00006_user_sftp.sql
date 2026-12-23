-- +goose Up
DROP TABLE IF EXISTS server_sftp_accounts;

CREATE TABLE IF NOT EXISTS user_sftp_credentials (
  user_id text PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  password_hash text NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  last_used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS user_sftp_node_accounts (
  id text PRIMARY KEY,
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  node_id text NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  username text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (user_id, node_id),
  UNIQUE (node_id, username)
);

CREATE INDEX IF NOT EXISTS user_sftp_node_accounts_user_idx ON user_sftp_node_accounts (user_id);
CREATE INDEX IF NOT EXISTS user_sftp_node_accounts_node_idx ON user_sftp_node_accounts (node_id);

-- +goose Down
DROP TABLE IF EXISTS user_sftp_node_accounts;
DROP TABLE IF EXISTS user_sftp_credentials;

CREATE TABLE IF NOT EXISTS server_sftp_accounts (
  id text PRIMARY KEY,
  server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  node_id text NOT NULL REFERENCES nodes(id) ON DELETE CASCADE,
  username text NOT NULL,
  password_hash text NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  created_by text,
  last_used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (node_id, username)
);

CREATE INDEX IF NOT EXISTS server_sftp_accounts_server_idx ON server_sftp_accounts (server_id);
CREATE INDEX IF NOT EXISTS server_sftp_accounts_node_idx ON server_sftp_accounts (node_id);
