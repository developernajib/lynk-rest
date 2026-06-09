-- Example module. MySQL has no schemas-within-a-database, so module
-- isolation uses table prefixes: every example table starts with example_.
CREATE TABLE example_notes (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    owner_id    BIGINT UNSIGNED NOT NULL,
    title       VARCHAR(200)    NOT NULL,
    body        TEXT            NOT NULL,
    -- version implements optimistic locking: UPDATE ... WHERE id = ? AND
    -- version = ?; zero rows affected means a concurrent edit won.
    version     BIGINT          NOT NULL DEFAULT 1,
    created_at  DATETIME(6)     NOT NULL,
    updated_at  DATETIME(6)     NOT NULL,
    INDEX example_notes_owner_created_idx (owner_id, created_at DESC)
) ENGINE = InnoDB;

-- Transactional outbox: events insert in the SAME transaction as the state
-- change they describe; the worker relays them to the bus.
CREATE TABLE example_outbox (
    id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    subject      VARCHAR(200) NOT NULL,
    payload      JSON         NOT NULL,
    occurred_at  DATETIME(6)  NOT NULL,
    published_at DATETIME(6)  NULL,
    INDEX example_outbox_unpublished_idx (published_at, occurred_at)
) ENGINE = InnoDB;
