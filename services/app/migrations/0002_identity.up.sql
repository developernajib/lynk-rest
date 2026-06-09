-- Identity module: users, refresh sessions, and the module's own outbox.
CREATE TABLE identity_users (
    id            BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    email         VARCHAR(255) NOT NULL UNIQUE,
    -- argon2id in PHC format (bcrypt verifies for imported tables).
    password_hash VARCHAR(255) NOT NULL,
    full_name     VARCHAR(200) NOT NULL,
    role          VARCHAR(50)  NOT NULL DEFAULT 'user',
    status        VARCHAR(20)  NOT NULL DEFAULT 'active',
    version       BIGINT       NOT NULL DEFAULT 1,
    created_at    DATETIME(6)  NOT NULL,
    updated_at    DATETIME(6)  NOT NULL
) ENGINE = InnoDB;

CREATE TABLE identity_refresh_tokens (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT UNSIGNED NOT NULL,
    -- only the SHA-256 of the opaque token is stored.
    token_hash  CHAR(64)    NOT NULL UNIQUE,
    expires_at  DATETIME(6) NOT NULL,
    revoked_at  DATETIME(6) NULL,
    created_at  DATETIME(6) NOT NULL,
    INDEX identity_refresh_tokens_user_idx (user_id),
    CONSTRAINT fk_refresh_tokens_user FOREIGN KEY (user_id)
        REFERENCES identity_users (id) ON DELETE CASCADE
) ENGINE = InnoDB;

CREATE TABLE identity_outbox (
    id           BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    subject      VARCHAR(200) NOT NULL,
    payload      JSON         NOT NULL,
    occurred_at  DATETIME(6)  NOT NULL,
    published_at DATETIME(6)  NULL,
    INDEX identity_outbox_unpublished_idx (published_at, occurred_at)
) ENGINE = InnoDB;
