-- 0002: Feishu approval support.
--
-- platform_settings: generic key-value store for platform-wide config
-- (e.g. feishu_approval_code created on first startup).
--
-- approvals.feishu_instance_code: correlates Feishu webhook callbacks
-- back to our approval row.

CREATE TABLE IF NOT EXISTS platform_settings (
  key        text PRIMARY KEY,
  value      text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE approvals ADD COLUMN IF NOT EXISTS feishu_instance_code text;

CREATE UNIQUE INDEX IF NOT EXISTS approvals_feishu_instance_idx
  ON approvals (feishu_instance_code)
  WHERE feishu_instance_code IS NOT NULL;
