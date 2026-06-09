-- Audit module: an append-only ledger written by a durable consumer over
-- every core event subject. No UPDATE or DELETE path exists by design.
CREATE TABLE audit_entries (
    id          BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY,
    subject     VARCHAR(200) NOT NULL,
    payload     JSON         NOT NULL,
    occurred_at DATETIME(6)  NOT NULL,
    recorded_at DATETIME(6)  NOT NULL,
    INDEX audit_entries_recorded_idx (recorded_at DESC),
    INDEX audit_entries_subject_idx (subject)
) ENGINE = InnoDB;
