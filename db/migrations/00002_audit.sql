-- +goose Up
-- Append-only audit log with hash chain and Ed25519 signatures
-- (docs/specs/fetta-1.md §3.7, docs/05-audit-e-log.md). Column names and
-- types are a contract with the API tests.
CREATE TABLE audit_log (
    seq            INTEGER PRIMARY KEY,
    school_id      TEXT,
    occurred_at    TEXT NOT NULL,
    actor_id       TEXT,
    actor_role     TEXT,
    entity         TEXT NOT NULL,
    action         TEXT NOT NULL,
    school_year_id TEXT,
    record_hmac    BLOB,
    before_data    BLOB,
    after_data     BLOB,
    prev_hash      BLOB NOT NULL,
    hash           BLOB NOT NULL,
    signature      BLOB NOT NULL
);

-- +goose StatementBegin
CREATE TRIGGER audit_log_no_update BEFORE UPDATE ON audit_log
BEGIN
    SELECT RAISE(ABORT, 'audit_log is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER audit_log_no_delete BEFORE DELETE ON audit_log
BEGIN
    SELECT RAISE(ABORT, 'audit_log is append-only');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER audit_log_no_delete;
DROP TRIGGER audit_log_no_update;
DROP TABLE audit_log;
