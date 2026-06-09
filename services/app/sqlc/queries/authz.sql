-- Authorization module queries.

-- name: ListEnabledPolicies :many
SELECT id, name, effect, resource_type, action, expression, enabled, created_at, updated_at
FROM authz_policies
WHERE enabled = TRUE
ORDER BY name;

-- name: ListAllPolicies :many
SELECT id, name, effect, resource_type, action, expression, enabled, created_at, updated_at
FROM authz_policies
ORDER BY name;

-- name: UpsertPolicy :exec
INSERT INTO authz_policies (name, effect, resource_type, action, expression, enabled, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
    effect = VALUES(effect),
    resource_type = VALUES(resource_type),
    action = VALUES(action),
    expression = VALUES(expression),
    enabled = VALUES(enabled),
    updated_at = VALUES(updated_at);

-- name: DeletePolicy :execrows
DELETE FROM authz_policies WHERE name = ?;
