-- Pull-only publish approval flow.
--
-- Pre-0007, the approval row was created when publishVersion ran and the
-- version it gated was already in the versions table (status=pending).
-- The webhook-driven `ApproveByInstanceCode` flipped both rows. That assumed
-- a working inbound webhook from Feishu, which our internal network can't
-- reliably provide.
--
-- The new flow: portal-api pulls Feishu state on every publish attempt.
-- The approval row is created up-front (before any version exists), keyed
-- by requester_id + the form fields the user wrote into Feishu. When the
-- user retries publish and we observe APPROVED + matching form, we then
-- create the version and stamp the approval as used. This means a user
-- can hold exactly one active (pending or approved-but-not-yet-used)
-- approval at a time — enforced by the partial unique index below.
--
-- Legacy rows from the webhook era have NULL requester_id and are excluded
-- from the new index, so they don't interfere with the constraint.

ALTER TABLE approvals
  ADD COLUMN IF NOT EXISTS requester_id        text REFERENCES users(id),
  ADD COLUMN IF NOT EXISTS form_kind           text,
  ADD COLUMN IF NOT EXISTS form_namespace      text,
  ADD COLUMN IF NOT EXISTS form_name           text,
  ADD COLUMN IF NOT EXISTS form_version        text,
  ADD COLUMN IF NOT EXISTS used_at             timestamptz,
  ADD COLUMN IF NOT EXISTS used_for_version_id text REFERENCES versions(id),
  ADD COLUMN IF NOT EXISTS expires_at          timestamptz;

-- The pre-existing `versions(id)` FK on approvals.version_id is NOT NULL
-- (see 0001_init). Pull-flow rows don't have a version yet at create time,
-- so relax it to nullable. Old rows are unaffected.
ALTER TABLE approvals ALTER COLUMN version_id DROP NOT NULL;

-- One active approval per user. "Active" = pending, or approved-but-unused.
-- Terminal states (rejected, used) are excluded so the user can immediately
-- start a fresh approval after rejection or after publishing.
CREATE UNIQUE INDEX IF NOT EXISTS approvals_one_active_per_user_idx
  ON approvals (requester_id)
  WHERE requester_id IS NOT NULL
    AND (state = 'pending' OR (state = 'approved' AND used_at IS NULL));
