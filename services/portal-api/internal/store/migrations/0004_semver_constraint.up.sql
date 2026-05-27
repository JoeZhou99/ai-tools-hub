-- 0004: Enforce SemVer 2.0.0 on versions.semver.
--
-- Policy:
--   * MAJOR.MINOR.PATCH, no leading zeros (so "2025.03.27" is rejected;
--     CalVer that follows YYYY.M.D — what Anthropic actually ships — passes).
--   * Optional pre-release suffix "-foo.bar" (rc.1, beta, etc.).
--   * Build metadata "+sha.abcd" is FORBIDDEN: '+' is not URL-safe and
--     versions appear in /packages/.../versions/:semver.
--
-- The API performs a stricter SemVer pre-release identifier check (rejects
-- numeric identifiers with leading zeros). This DB regex is the structural
-- backstop so direct DB writes can't bypass the API.
--
-- Migrations must be idempotent (the runner has no version table), so the
-- ADD CONSTRAINT is wrapped in a guard that checks pg_constraint first.

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'versions_semver_format'
  ) THEN
    ALTER TABLE versions
      ADD CONSTRAINT versions_semver_format
      CHECK (
        semver ~ '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$'
      );
  END IF;
END $$;
