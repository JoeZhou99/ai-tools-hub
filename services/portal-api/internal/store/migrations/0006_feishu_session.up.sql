-- Feishu OAuth session continuity + admin bootstrap support.
--
-- refresh_token_encrypted holds the Feishu user_access_token's refresh_token
-- (sealed with AES-GCM, key derived from SESSION_SECRET via HKDF). We store
-- the ciphertext in the same row as the user so a single SELECT during
-- refresh covers everything we need. NULL means "no refresh available";
-- the user has to sign in again.
--
-- feishu_user_id is the short tenant-scoped user_id Feishu returns alongside
-- open_id/union_id. Useful for admin tooling and ties to legacy approval
-- routing; not used for identity (open_id is).

ALTER TABLE users ADD COLUMN IF NOT EXISTS refresh_token_encrypted   bytea;
ALTER TABLE users ADD COLUMN IF NOT EXISTS refresh_token_expires_at  timestamptz;
ALTER TABLE users ADD COLUMN IF NOT EXISTS feishu_user_id            text;
ALTER TABLE users ADD COLUMN IF NOT EXISTS last_login_at             timestamptz;
