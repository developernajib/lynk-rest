-- API keys and one-time codes for the identity module, plus email
-- verification state on users.
ALTER TABLE identity_users ADD COLUMN email_verified_at DATETIME(6) NULL;

CREATE TABLE identity_api_keys (
    id         BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id    BIGINT UNSIGNED NOT NULL,
    name       VARCHAR(100) NOT NULL,
    -- only the SHA-256 of the key is stored; the secret is shown once.
    key_hash   CHAR(64)    NOT NULL UNIQUE,
    -- prefix is a displayable hint ("lynk_AB12"), never enough to use.
    prefix     VARCHAR(20) NOT NULL,
    created_at DATETIME(6) NOT NULL,
    revoked_at DATETIME(6) NULL,
    INDEX identity_api_keys_user_idx (user_id),
    CONSTRAINT fk_api_keys_user FOREIGN KEY (user_id)
        REFERENCES identity_users (id) ON DELETE CASCADE
) ENGINE = InnoDB;

CREATE TABLE identity_otps (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    user_id     BIGINT UNSIGNED NOT NULL,
    -- purpose scopes a code to one flow: 'password_reset' or 'email_verify'.
    purpose     VARCHAR(30) NOT NULL,
    -- only the SHA-256 of the code is stored.
    code_hash   CHAR(64)    NOT NULL,
    expires_at  DATETIME(6) NOT NULL,
    consumed_at DATETIME(6) NULL,
    created_at  DATETIME(6) NOT NULL,
    INDEX identity_otps_user_purpose_idx (user_id, purpose, created_at DESC),
    CONSTRAINT fk_otps_user FOREIGN KEY (user_id)
        REFERENCES identity_users (id) ON DELETE CASCADE
) ENGINE = InnoDB;
