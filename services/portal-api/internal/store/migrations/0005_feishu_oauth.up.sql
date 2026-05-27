-- Adds Feishu OAuth identity columns to users.
-- union_id is stable across apps within a tenant; open_id is per-app. We
-- key the upsert on open_id (per-app uniqueness) and store union_id for
-- future cross-app correlation. email is kept as a backfill path so dev-mode
-- users created by the old flow continue to resolve.

ALTER TABLE users ADD COLUMN IF NOT EXISTS feishu_open_id  text;
ALTER TABLE users ADD COLUMN IF NOT EXISTS feishu_union_id text;
ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_url      text NOT NULL DEFAULT '';

CREATE UNIQUE INDEX IF NOT EXISTS users_feishu_open_id_idx
  ON users (feishu_open_id) WHERE feishu_open_id IS NOT NULL;
