-- Identity module queries.

-- name: CreateUser :execlastid
INSERT INTO identity_users (email, password_hash, full_name, role, status, version, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetUserByEmail :one
SELECT id, email, password_hash, full_name, role, status, version, created_at, updated_at, email_verified_at
FROM identity_users
WHERE email = ?;

-- name: GetUserByID :one
SELECT id, email, password_hash, full_name, role, status, version, created_at, updated_at, email_verified_at
FROM identity_users
WHERE id = ?;

-- Version-guarded update: zero affected rows = concurrent change.
-- name: UpdateUser :execrows
UPDATE identity_users
SET password_hash = ?, full_name = ?, role = ?, status = ?,
    version = version + 1, updated_at = ?
WHERE id = ? AND version = ?;

-- Used by the seeder for idempotent admin promotion.
-- name: SetUserRoleByEmail :execrows
UPDATE identity_users
SET role = ?, version = version + 1, updated_at = ?
WHERE email = ?;

-- name: SetEmailVerified :exec
UPDATE identity_users
SET email_verified_at = ?, version = version + 1, updated_at = ?
WHERE id = ? AND email_verified_at IS NULL;

-- name: CreateRefreshToken :exec
INSERT INTO identity_refresh_tokens (user_id, token_hash, expires_at, created_at)
VALUES (?, ?, ?, ?);

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, token_hash, expires_at, revoked_at, created_at
FROM identity_refresh_tokens
WHERE token_hash = ?;

-- name: RevokeRefreshToken :exec
UPDATE identity_refresh_tokens
SET revoked_at = ?
WHERE id = ? AND revoked_at IS NULL;

-- ChangePassword and security events revoke every live session at once.
-- name: RevokeAllRefreshTokensForUser :exec
UPDATE identity_refresh_tokens
SET revoked_at = ?
WHERE user_id = ? AND revoked_at IS NULL;

-- name: CreateAPIKey :execlastid
INSERT INTO identity_api_keys (user_id, name, key_hash, prefix, created_at)
VALUES (?, ?, ?, ?, ?);

-- name: ListAPIKeysForUser :many
SELECT id, user_id, name, key_hash, prefix, created_at, revoked_at
FROM identity_api_keys
WHERE user_id = ?
ORDER BY created_at DESC;

-- name: GetAPIKeyByHash :one
SELECT id, user_id, name, key_hash, prefix, created_at, revoked_at
FROM identity_api_keys
WHERE key_hash = ?;

-- Owner-scoped so one user can never revoke another's key by id.
-- name: RevokeAPIKey :execrows
UPDATE identity_api_keys
SET revoked_at = ?
WHERE id = ? AND user_id = ? AND revoked_at IS NULL;

-- name: CreateOTP :exec
INSERT INTO identity_otps (user_id, purpose, code_hash, expires_at, created_at)
VALUES (?, ?, ?, ?, ?);

-- The newest live code wins; issuing a new code supersedes older ones.
-- name: GetActiveOTP :one
SELECT id, user_id, purpose, code_hash, expires_at, consumed_at, created_at
FROM identity_otps
WHERE user_id = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?
ORDER BY created_at DESC
LIMIT 1;

-- name: ConsumeOTP :execrows
UPDATE identity_otps
SET consumed_at = ?
WHERE id = ? AND consumed_at IS NULL;

-- name: InsertIdentityOutboxEvent :exec
INSERT INTO identity_outbox (subject, payload, occurred_at)
VALUES (?, ?, ?);

-- name: ClaimUnpublishedIdentityOutboxEvents :many
SELECT id, subject, payload, occurred_at
FROM identity_outbox
WHERE published_at IS NULL
ORDER BY occurred_at
LIMIT ?
FOR UPDATE SKIP LOCKED;

-- name: MarkIdentityOutboxEventPublished :exec
UPDATE identity_outbox
SET published_at = ?
WHERE id = ?;
