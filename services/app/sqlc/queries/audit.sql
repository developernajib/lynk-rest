-- Audit module queries. The ledger is append-only: insert and read, nothing
-- else.

-- name: InsertAuditEntry :exec
INSERT INTO audit_entries (subject, payload, occurred_at, recorded_at)
VALUES (?, ?, ?, ?);

-- name: ListAuditEntries :many
SELECT id, subject, payload, occurred_at, recorded_at
FROM audit_entries
WHERE (sqlc.arg(subject_prefix) = '' OR subject LIKE CONCAT(sqlc.arg(subject_prefix), '%'))
ORDER BY recorded_at DESC
LIMIT ? OFFSET ?;
