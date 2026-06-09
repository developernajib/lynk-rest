-- Authorization module: ABAC policies as data. The expression column holds
-- a CEL expression compiled and cached in-process by the checker. (Named
-- expression because CONDITION is a reserved word in MySQL.)
CREATE TABLE authz_policies (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    name          VARCHAR(100) NOT NULL UNIQUE,
    effect        VARCHAR(10)  NOT NULL,
    resource_type VARCHAR(100) NOT NULL,
    action        VARCHAR(100) NOT NULL,
    expression    TEXT         NOT NULL,
    enabled       BOOLEAN      NOT NULL DEFAULT TRUE,
    created_at    DATETIME(6)  NOT NULL,
    updated_at    DATETIME(6)  NOT NULL,
    CONSTRAINT authz_policies_effect_chk CHECK (effect IN ('allow', 'deny'))
) ENGINE = InnoDB;

-- Seed defaults: admins can do everything; owners can act on their own
-- resources (modules pass owner_id in the resource attributes).
INSERT INTO authz_policies (name, effect, resource_type, action, expression, enabled, created_at, updated_at) VALUES
  ('admin-full-access', 'allow', '*', '*', 'subject["role"] == "admin"', TRUE, NOW(6), NOW(6)),
  ('resource-owner-access', 'allow', '*', '*', 'resource["owner_id"] == subject["id"]', TRUE, NOW(6), NOW(6));
