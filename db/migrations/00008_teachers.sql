-- +goose Up
-- Teachers, access keys, temporary locks and lookups (docs/specs/fetta-3.md
-- §3; US-04 … US-08, US-26 … US-28).
ALTER TABLE app_user ADD COLUMN locked_until BIGINT;     -- NULL unless locked
ALTER TABLE app_user ADD COLUMN revoked_at BIGINT;       -- NULL unless revoked (new status: revoked)
ALTER TABLE app_user ADD COLUMN key_attestation BLOB;    -- 32 bytes, NULL until the principal checked the fingerprint
-- Accounts locked before temporary locks existed unlock at the next login.
UPDATE app_user SET locked_until = 0 WHERE status = 'locked';

CREATE TABLE account_lock (
    id           TEXT PRIMARY KEY,
    school_id    TEXT NOT NULL REFERENCES school (id),
    user_id      TEXT NOT NULL REFERENCES app_user (id),
    cause        TEXT NOT NULL,                           -- login_failures | denied_attempts
    locked_at    BIGINT NOT NULL,
    locked_until BIGINT NOT NULL,
    acknowledged BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE INDEX account_lock_user ON account_lock (user_id, locked_at);

-- consultation: initiative_id and reason become optional and denial_cause is
-- added. SQLite cannot drop NOT NULL, so parent and child are copied into new
-- tables; renaming the parent also updates the child's foreign key.
CREATE TABLE consultation_new (
    id               TEXT PRIMARY KEY,
    school_id        TEXT NOT NULL REFERENCES school (id),
    school_year_id   TEXT NOT NULL REFERENCES school_year (id),
    initiative_id    TEXT REFERENCES initiative (id),
    user_id          TEXT NOT NULL REFERENCES app_user (id),
    operation        TEXT NOT NULL,                       -- export | print | read | reidentify
    reason           TEXT,
    note_enc         BLOB,                                -- envelope with the year's audit key
    outcome          TEXT NOT NULL,                       -- allowed | denied | not_found
    credential_count INTEGER NOT NULL,
    occurred_at      BIGINT NOT NULL,
    denial_cause     TEXT,                                -- missing_reason | not_authorized | step_up_expired
    CHECK (outcome <> 'allowed' OR (initiative_id IS NOT NULL AND reason IS NOT NULL)),
    CHECK ((outcome = 'denied') = (denial_cause IS NOT NULL))
);
INSERT INTO consultation_new (id, school_id, school_year_id, initiative_id, user_id, operation, reason,
    note_enc, outcome, credential_count, occurred_at)
SELECT id, school_id, school_year_id, initiative_id, user_id, operation, reason,
    note_enc, outcome, credential_count, occurred_at
FROM consultation;

CREATE TABLE consultation_credential_new (
    consultation_id TEXT NOT NULL REFERENCES consultation_new (id),
    credential_hmac BLOB NOT NULL,                        -- HMAC(audit key, credential id)
    PRIMARY KEY (consultation_id, credential_hmac)
);
INSERT INTO consultation_credential_new (consultation_id, credential_hmac)
SELECT consultation_id, credential_hmac FROM consultation_credential;

DROP TABLE consultation_credential;
DROP TABLE consultation;
ALTER TABLE consultation_new RENAME TO consultation;
ALTER TABLE consultation_credential_new RENAME TO consultation_credential;
CREATE INDEX consultation_initiative ON consultation (initiative_id, occurred_at);
CREATE INDEX consultation_user ON consultation (user_id, outcome, occurred_at);

-- +goose Down
-- Slice 2 has no place for denied and not_found rows: they are dropped.
CREATE TABLE consultation_old (
    id               TEXT PRIMARY KEY,
    school_id        TEXT NOT NULL REFERENCES school (id),
    school_year_id   TEXT NOT NULL REFERENCES school_year (id),
    initiative_id    TEXT NOT NULL REFERENCES initiative (id),
    user_id          TEXT NOT NULL REFERENCES app_user (id),
    operation        TEXT NOT NULL,                       -- export | print | read
    reason           TEXT NOT NULL,
    note_enc         BLOB,                                -- envelope with the year's audit key
    outcome          TEXT NOT NULL,                       -- allowed | denied
    credential_count INTEGER NOT NULL,
    occurred_at      BIGINT NOT NULL
);
INSERT INTO consultation_old (id, school_id, school_year_id, initiative_id, user_id, operation, reason,
    note_enc, outcome, credential_count, occurred_at)
SELECT id, school_id, school_year_id, initiative_id, user_id, operation, reason,
    note_enc, outcome, credential_count, occurred_at
FROM consultation WHERE outcome = 'allowed';

CREATE TABLE consultation_credential_old (
    consultation_id TEXT NOT NULL REFERENCES consultation_old (id),
    credential_hmac BLOB NOT NULL,                        -- HMAC(audit key, credential id)
    PRIMARY KEY (consultation_id, credential_hmac)
);
INSERT INTO consultation_credential_old (consultation_id, credential_hmac)
SELECT consultation_id, credential_hmac FROM consultation_credential
WHERE consultation_id IN (SELECT id FROM consultation_old);

DROP TABLE consultation_credential;
DROP TABLE consultation;
ALTER TABLE consultation_old RENAME TO consultation;
ALTER TABLE consultation_credential_old RENAME TO consultation_credential;
CREATE INDEX consultation_initiative ON consultation (initiative_id, occurred_at);

DROP TABLE account_lock;
ALTER TABLE app_user DROP COLUMN key_attestation;
ALTER TABLE app_user DROP COLUMN revoked_at;
ALTER TABLE app_user DROP COLUMN locked_until;
