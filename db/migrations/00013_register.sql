-- +goose Up
-- Register, integrity and anchoring of the audit log (docs/specs/fetta-7.md
-- 2; US-29, US-30, US-31).

-- Computer or browser of the request; NULL for the rows written before.
ALTER TABLE consultation ADD COLUMN device TEXT;
CREATE INDEX consultation_year ON consultation (school_year_id, occurred_at);

-- One anchor a day: the hash of the last audit row and its OpenTimestamps
-- proof.
CREATE TABLE audit_anchor (
    id           TEXT PRIMARY KEY,
    school_id    TEXT NOT NULL REFERENCES school (id),
    day          TEXT NOT NULL,                         -- YYYY-MM-DD, Europe/Rome
    seq          BIGINT NOT NULL,                       -- audit_log.seq
    row_hash     BLOB NOT NULL,                         -- audit_log.hash when it was anchored
    status       TEXT NOT NULL,                         -- queued | submitted | confirmed
    proof        BLOB,                                  -- .ots file
    created_at   BIGINT NOT NULL,
    submitted_at BIGINT,
    confirmed_at BIGINT,
    block_height BIGINT,
    UNIQUE (school_id, day)
);

-- +goose StatementBegin
CREATE TRIGGER audit_anchor_no_change BEFORE UPDATE ON audit_anchor
WHEN NEW.id <> OLD.id OR NEW.school_id <> OLD.school_id OR NEW.day <> OLD.day OR NEW.seq <> OLD.seq
    OR NEW.row_hash <> OLD.row_hash OR NEW.created_at <> OLD.created_at
BEGIN
    SELECT RAISE(ABORT, 'the anchored row cannot change');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER audit_anchor_no_delete BEFORE DELETE ON audit_anchor
BEGIN
    SELECT RAISE(ABORT, 'audit_anchor is append-only');
END;
-- +goose StatementEnd

CREATE TABLE anchoring_state (
    id            INTEGER PRIMARY KEY CHECK (id = 1),   -- a single row
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    last_error_at BIGINT                                -- NULL after a successful submission
);
INSERT INTO anchoring_state (id) VALUES (1);

-- Results of the verifications, signed with the application's key.
CREATE TABLE integrity_report (
    id          TEXT PRIMARY KEY,
    school_id   TEXT NOT NULL REFERENCES school (id),
    occurred_at BIGINT NOT NULL,
    actor_id    TEXT NOT NULL REFERENCES app_user (id),
    data        TEXT NOT NULL,                          -- JSON
    signature   BLOB NOT NULL                           -- Ed25519
);
CREATE INDEX integrity_report_school ON integrity_report (school_id, occurred_at);

-- +goose StatementBegin
CREATE TRIGGER integrity_report_no_update BEFORE UPDATE ON integrity_report
BEGIN
    SELECT RAISE(ABORT, 'integrity_report is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER integrity_report_no_delete BEFORE DELETE ON integrity_report
BEGIN
    SELECT RAISE(ABORT, 'integrity_report is append-only');
END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER integrity_report_no_delete;
DROP TRIGGER integrity_report_no_update;
DROP TABLE integrity_report;
DROP TABLE anchoring_state;
DROP TRIGGER audit_anchor_no_delete;
DROP TRIGGER audit_anchor_no_change;
DROP TABLE audit_anchor;
DROP INDEX consultation_year;
ALTER TABLE consultation DROP COLUMN device;
