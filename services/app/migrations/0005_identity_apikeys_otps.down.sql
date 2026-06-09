DROP TABLE IF EXISTS identity_otps;
DROP TABLE IF EXISTS identity_api_keys;
ALTER TABLE identity_users DROP COLUMN email_verified_at;
