-- +goose Up
-- AI initiatives, their key grants, credentials (the transcoding table) and
-- consultations (docs/specs/fetta-2.md §3; US-16 … US-25). The server never
-- sees a pseudonym or a password in clear: credentials hold envelopes sealed
-- with the initiative key (which only the clients hold) and an HMAC index.
CREATE TABLE initiative (
    id                        TEXT PRIMARY KEY,
    school_id                 TEXT NOT NULL REFERENCES school (id),
    school_year_id            TEXT NOT NULL REFERENCES school_year (id),
    name                      TEXT NOT NULL,
    ai_system                 TEXT NOT NULL,
    ai_partner                TEXT NOT NULL,
    purpose                   TEXT NOT NULL,
    cohorts                   TEXT NOT NULL,
    description               TEXT NOT NULL DEFAULT '',
    requires_initial_password BOOLEAN NOT NULL,
    id_format                 TEXT NOT NULL,              -- hex | base32
    id_prefix                 TEXT NOT NULL DEFAULT '',
    activated_on              TEXT NOT NULL,              -- YYYY-MM-DD
    expires_on                TEXT NOT NULL,              -- YYYY-MM-DD
    expiry_override_reason    TEXT,                       -- NULL without override
    status                    TEXT NOT NULL,              -- active | suspended | expired | closed
    key_id                    BLOB NOT NULL,              -- 16 bytes
    wrapped_key_recovery      BLOB NOT NULL,              -- seal(epoch_key, wrapped)
    expiry_acknowledged       BOOLEAN NOT NULL DEFAULT FALSE,
    created_by                TEXT NOT NULL REFERENCES app_user (id),
    created_at                BIGINT NOT NULL,
    updated_at                BIGINT NOT NULL
);
CREATE INDEX initiative_year ON initiative (school_id, school_year_id, created_at, id);
CREATE INDEX initiative_due ON initiative (status, expires_on);

-- Who may use the initiative key. In slice 2 only the creating principal.
CREATE TABLE initiative_grant (
    initiative_id    TEXT NOT NULL REFERENCES initiative (id),
    user_id          TEXT NOT NULL REFERENCES app_user (id),
    school_id        TEXT NOT NULL REFERENCES school (id),
    wrapped_key      BLOB NOT NULL,                       -- seal(epoch_key, wrapped)
    starts_on        TEXT NOT NULL,
    ends_on          TEXT NOT NULL,
    authorized_by    TEXT NOT NULL REFERENCES app_user (id),
    last_reviewed_on TEXT,
    PRIMARY KEY (initiative_id, user_id)
);
CREATE INDEX initiative_grant_user ON initiative_grant (user_id);

-- The transcoding table: student ↔ pseudonym, only as ciphertexts.
CREATE TABLE credential (
    id                   TEXT PRIMARY KEY,
    school_id            TEXT NOT NULL REFERENCES school (id),
    initiative_id        TEXT NOT NULL REFERENCES initiative (id),
    student_id           TEXT NOT NULL REFERENCES student (id),
    ai_id_enc            BLOB NOT NULL,                   -- envelope with the initiative key
    ai_id_index          BLOB NOT NULL UNIQUE,            -- HMAC, 32 bytes
    initial_password_enc BLOB,                            -- envelope or NULL
    status               TEXT NOT NULL,                   -- active | suspended | revoked | expired
    revocation_reason    TEXT,
    revoked_at           BIGINT,
    printed_at           BIGINT,
    created_by           TEXT NOT NULL REFERENCES app_user (id),
    created_at           BIGINT NOT NULL,
    updated_at           BIGINT NOT NULL
);
CREATE INDEX credential_initiative ON credential (initiative_id, created_at, id);
-- At most one live credential per student and initiative.
CREATE UNIQUE INDEX credential_live ON credential (initiative_id, student_id)
    WHERE status IN ('active', 'suspended');

-- Every operation that shows or exports pseudonyms (written before the data
-- is returned, in the same transaction as the audit row).
CREATE TABLE consultation (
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
CREATE INDEX consultation_initiative ON consultation (initiative_id, occurred_at);

CREATE TABLE consultation_credential (
    consultation_id TEXT NOT NULL REFERENCES consultation (id),
    credential_hmac BLOB NOT NULL,                        -- HMAC(audit key, credential id)
    PRIMARY KEY (consultation_id, credential_hmac)
);

-- +goose Down
DROP TABLE consultation_credential;
DROP TABLE consultation;
DROP TABLE credential;
DROP TABLE initiative_grant;
DROP TABLE initiative;
