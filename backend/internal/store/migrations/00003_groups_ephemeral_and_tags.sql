-- +goose Up
-- Game Server Groups are ephemeral-only: detach any standalone members.
-- Tags replace organizational grouping (GitHub-style labels).

UPDATE servers
SET group_id = NULL
WHERE management_type = 'STANDALONE'
  AND group_id IS NOT NULL;

CREATE TABLE IF NOT EXISTS tags (
  id text PRIMARY KEY,
  name text NOT NULL,
  color text NOT NULL,
  description text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS tags_name_uidx ON tags (lower(name));

CREATE TABLE IF NOT EXISTS server_tags (
  id text PRIMARY KEY,
  server_id text NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
  tag_id text NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  UNIQUE (server_id, tag_id)
);

CREATE INDEX IF NOT EXISTS server_tags_tag_idx ON server_tags (tag_id);

CREATE TABLE IF NOT EXISTS group_tags (
  id text PRIMARY KEY,
  group_id text NOT NULL REFERENCES server_groups(id) ON DELETE CASCADE,
  tag_id text NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  UNIQUE (group_id, tag_id)
);

CREATE INDEX IF NOT EXISTS group_tags_tag_idx ON group_tags (tag_id);

-- Round-robin join tactic (player_distribution_strategy enum).
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_enum e
    JOIN pg_type t ON t.oid = e.enumtypid
    WHERE t.typname = 'player_distribution_strategy'
      AND e.enumlabel = 'ROUND_ROBIN'
  ) THEN
    ALTER TYPE player_distribution_strategy ADD VALUE 'ROUND_ROBIN';
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS group_tags;
DROP TABLE IF EXISTS server_tags;
DROP TABLE IF EXISTS tags;
