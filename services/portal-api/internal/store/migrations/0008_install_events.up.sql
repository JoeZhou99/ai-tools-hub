-- install_events: every successful kai install / kai sync write writes
-- one row, per (package, ide). The CLI fires-and-forgets — failures here
-- don't block the user's install — so we keep the schema flat and avoid
-- transactions on the insert path.
--
-- Aggregations the API needs today:
--   * detail page: COUNT(*) WHERE package_id = $1 AND ts > now() - $2
--
-- Future queries (top packages, per-IDE breakdown) will all walk this
-- table, so we keep enough fk columns to support them without adding a
-- new wide table later.

CREATE TABLE IF NOT EXISTS install_events (
  id          bigserial PRIMARY KEY,
  ts          timestamptz NOT NULL DEFAULT now(),
  user_id     text REFERENCES users(id),
  package_id  text NOT NULL REFERENCES packages(id) ON DELETE CASCADE,
  version_id  text REFERENCES versions(id) ON DELETE SET NULL,
  kind        text NOT NULL CHECK (kind IN ('mcp','skill')),
  ide         text NOT NULL CHECK (ide IN ('cursor','codex','claude','copilot')),
  scope       text NOT NULL CHECK (scope IN ('project','user')),
  source      text NOT NULL CHECK (source IN ('install','sync'))
);

-- (package_id, ts DESC) covers the detail-page COUNT-in-window query.
-- Partial indexes on "ts > now() - 30d" would shrink the index size
-- substantially, but Postgres requires the predicate to be immutable,
-- and now() isn't. Full index is fine until the table gets very large.
CREATE INDEX IF NOT EXISTS install_events_pkg_ts_idx
  ON install_events (package_id, ts DESC);
