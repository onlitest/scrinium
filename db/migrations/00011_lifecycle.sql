-- +goose Up
-- Closing of a school year, deletion reports and authorization reports
-- (docs/specs/fetta-5.md §2; US-15, US-17, US-35, US-36).

-- Optional texts shared by every authorization report of the school.
ALTER TABLE school ADD COLUMN dpo TEXT NOT NULL DEFAULT '';
ALTER TABLE school ADD COLUMN training_info TEXT NOT NULL DEFAULT '';

-- Optional data of the authorization report of an initiative.
ALTER TABLE initiative ADD COLUMN training_notes TEXT NOT NULL DEFAULT '';
ALTER TABLE initiative ADD COLUMN dpo_opinion TEXT NOT NULL DEFAULT '';
ALTER TABLE initiative ADD COLUMN review_on TEXT;                             -- YYYY-MM-DD or NULL
ALTER TABLE initiative ADD COLUMN renewed_from TEXT REFERENCES initiative (id); -- initiative of a closed year

-- closed: the data are deleted and the wrapped keys emptied; shredded: the
-- epoch key is destroyed too.
ALTER TABLE school_year ADD COLUMN closed_at BIGINT;
ALTER TABLE school_year ADD COLUMN shredded_at BIGINT;
ALTER TABLE school_year ADD COLUMN sheet_destroyed_at BIGINT;                 -- declared by the principal

-- Everything a deletion report needs. Never names, pseudonyms or ids of
-- students.
CREATE TABLE deletion_report (
    id             TEXT PRIMARY KEY,
    school_id      TEXT NOT NULL REFERENCES school (id),
    kind           TEXT NOT NULL,                       -- year_closing | student_cleanup
    school_year_id TEXT REFERENCES school_year (id),    -- NULL for a cleanup
    occurred_at    BIGINT NOT NULL,
    actor_id       TEXT NOT NULL REFERENCES app_user (id),
    data           TEXT NOT NULL,                       -- JSON
    audit_seq      BIGINT NOT NULL,                     -- last row of the audit log
    audit_hash     BLOB NOT NULL
);
CREATE INDEX deletion_report_school ON deletion_report (school_id, occurred_at);

-- +goose StatementBegin
CREATE TRIGGER deletion_report_no_update BEFORE UPDATE ON deletion_report
BEGIN
    SELECT RAISE(ABORT, 'deletion_report is append-only');
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER deletion_report_no_delete BEFORE DELETE ON deletion_report
BEGIN
    SELECT RAISE(ABORT, 'deletion_report is append-only');
END;
-- +goose StatementEnd

-- Deleting a student looks for their credentials.
CREATE INDEX credential_student ON credential (student_id);

-- +goose Down
DROP INDEX credential_student;
DROP TRIGGER deletion_report_no_delete;
DROP TRIGGER deletion_report_no_update;
DROP TABLE deletion_report;
ALTER TABLE school_year DROP COLUMN sheet_destroyed_at;
ALTER TABLE school_year DROP COLUMN shredded_at;
ALTER TABLE school_year DROP COLUMN closed_at;
ALTER TABLE initiative DROP COLUMN renewed_from;
ALTER TABLE initiative DROP COLUMN review_on;
ALTER TABLE initiative DROP COLUMN dpo_opinion;
ALTER TABLE initiative DROP COLUMN training_notes;
ALTER TABLE school DROP COLUMN training_info;
ALTER TABLE school DROP COLUMN dpo;
