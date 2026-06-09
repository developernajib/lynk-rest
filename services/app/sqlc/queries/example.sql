-- Example module queries. MySQL placeholders; :execlastid returns the
-- AUTO_INCREMENT id where the caller needs it.

-- name: CreateNote :execlastid
INSERT INTO example_notes (owner_id, title, body, version, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?);

-- Reads are owner-scoped so one user can never address another's note by id.
-- name: GetNote :one
SELECT id, owner_id, title, body, version, created_at, updated_at
FROM example_notes
WHERE id = ? AND owner_id = ?;

-- UpdateNote is version-guarded: :execrows returns the affected-row count so
-- the repository can turn zero rows into a concurrency conflict.
-- name: UpdateNote :execrows
UPDATE example_notes
SET title = ?, body = ?, version = version + 1, updated_at = ?
WHERE id = ? AND owner_id = ? AND version = ?;

-- name: ListNotes :many
SELECT id, owner_id, title, body, version, created_at, updated_at
FROM example_notes
WHERE owner_id = ?
ORDER BY created_at DESC
LIMIT ? OFFSET ?;

-- name: InsertOutboxEvent :exec
INSERT INTO example_outbox (subject, payload, occurred_at)
VALUES (?, ?, ?);

-- The relay claims a batch with FOR UPDATE SKIP LOCKED so multiple worker
-- replicas never double-publish the same row.
-- name: ClaimUnpublishedOutboxEvents :many
SELECT id, subject, payload, occurred_at
FROM example_outbox
WHERE published_at IS NULL
ORDER BY occurred_at
LIMIT ?
FOR UPDATE SKIP LOCKED;

-- name: MarkOutboxEventPublished :exec
UPDATE example_outbox
SET published_at = ?
WHERE id = ?;
