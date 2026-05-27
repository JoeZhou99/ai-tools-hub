-- ai-tools-hub portal-api: initial schema.
-- Conventions:
--   * snake_case
--   * every table has id (text, prefixed) + created_at + updated_at
--   * timestamps are timestamptz, default now()
--   * package "kind" enum is text-checked instead of an enum type, so adding
--     a kind in the future is a single ALTER TABLE.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS users (
  id           text PRIMARY KEY,
  email        text UNIQUE NOT NULL,
  display_name text NOT NULL,
  is_admin     boolean NOT NULL DEFAULT false,
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS teams (
  id          text PRIMARY KEY,
  slug        text UNIQUE NOT NULL,
  display_name text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS team_memberships (
  user_id text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  team_id text NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  role    text NOT NULL CHECK (role IN ('member','maintainer','owner')),
  PRIMARY KEY (user_id, team_id)
);

CREATE TABLE IF NOT EXISTS packages (
  id           text PRIMARY KEY,
  kind         text NOT NULL CHECK (kind IN ('mcp','skill')),
  namespace    text NOT NULL,                    -- team slug
  name         text NOT NULL,
  display_name text NOT NULL,
  description  text NOT NULL DEFAULT '',
  visibility   text NOT NULL CHECK (visibility IN ('private','internal','public'))
                 DEFAULT 'internal',
  owner_team   text NOT NULL REFERENCES teams(id),
  tags         text[] NOT NULL DEFAULT '{}',
  created_at   timestamptz NOT NULL DEFAULT now(),
  updated_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (kind, namespace, name)
);

CREATE INDEX IF NOT EXISTS packages_search_idx ON packages
  USING gin (to_tsvector('simple', display_name || ' ' || description));

CREATE TABLE IF NOT EXISTS versions (
  id            text PRIMARY KEY,
  package_id    text NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
  semver        text NOT NULL,
  manifest      jsonb NOT NULL,                  -- raw mcp.json or SKILL frontmatter
  artifact_uri  text NOT NULL,                   -- s3://bucket/key for skills, npm:@scope/x@1.2.3 for mcps, etc.
  artifact_sha  text NOT NULL,                   -- sha256 of the artifact
  status        text NOT NULL CHECK (status IN ('draft','pending','approved','published','yanked'))
                  DEFAULT 'draft',
  published_by  text REFERENCES users(id),
  published_at  timestamptz,
  yanked_at     timestamptz,
  yank_reason   text,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (package_id, semver)
);

CREATE INDEX IF NOT EXISTS versions_pkg_status_idx ON versions(package_id, status);

CREATE TABLE IF NOT EXISTS approvals (
  id          text PRIMARY KEY,
  version_id  text NOT NULL REFERENCES versions(id) ON DELETE CASCADE,
  state       text NOT NULL CHECK (state IN ('pending','approved','rejected')),
  reviewer_id text REFERENCES users(id),
  comment     text NOT NULL DEFAULT '',
  decided_at  timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS subscriptions (
  user_id    text NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  package_id text NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
  ide        text NOT NULL CHECK (ide IN ('cursor','codex','claude','copilot','any')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, package_id, ide)
);

CREATE TABLE IF NOT EXISTS install_tokens (
  id           text PRIMARY KEY,
  user_id      text NOT NULL REFERENCES users(id),
  version_id   text NOT NULL REFERENCES versions(id),
  token_hash   text NOT NULL,                    -- sha256(plaintext)
  expires_at   timestamptz NOT NULL,
  consumed_at  timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS install_tokens_hash_idx ON install_tokens(token_hash);

CREATE TABLE IF NOT EXISTS audit_events (
  id         bigserial PRIMARY KEY,
  ts         timestamptz NOT NULL DEFAULT now(),
  actor_id   text,
  action     text NOT NULL,                       -- "package.publish", "version.yank", ...
  target     text NOT NULL,                       -- e.g. "mcp/team-pay/db-tool@1.4.0"
  metadata   jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE INDEX IF NOT EXISTS audit_events_target_idx ON audit_events(target, ts DESC);
CREATE INDEX IF NOT EXISTS audit_events_actor_idx  ON audit_events(actor_id, ts DESC);
