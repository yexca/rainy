-- Two-factor sign-in (docs/architecture/contract.md §5.1, §5.5): a user's TOTP secret, the
-- last time step a code was accepted for (so each code works once), and the app password
-- Subsonic clients use while two-factor sign-in is on (the account password is then refused
-- there). Both secrets are encrypted with secret.key like password_enc.
ALTER TABLE users ADD COLUMN totp_secret_enc  TEXT    NOT NULL DEFAULT '';  -- AES-256-GCM(base32 secret); '' = two-factor sign-in off
ALTER TABLE users ADD COLUMN totp_last_step   INTEGER NOT NULL DEFAULT 0;   -- unix time / 30 of the last accepted code
ALTER TABLE users ADD COLUMN app_password_enc TEXT    NOT NULL DEFAULT '';  -- AES-256-GCM(app password); '' = none
