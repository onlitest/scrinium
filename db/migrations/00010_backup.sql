-- +goose Up
-- Backups and proposals of key rotation (docs/specs/fetta-4.md §2; US-08,
-- US-11, US-32).
CREATE TABLE backup_state (
    id               INTEGER PRIMARY KEY CHECK (id = 1),   -- a single row
    folder           TEXT,                                 -- NULL until chosen; unused when the configuration sets it
    last_file_name   TEXT,                                 -- last successful backup
    last_created_at  BIGINT,
    last_size        BIGINT,
    last_error_code  TEXT,                                 -- NULL after a successful backup
    last_error_at    BIGINT
);
INSERT INTO backup_state (id) VALUES (1);

-- A user lost access to a key they had: rotating it is advisable.
CREATE TABLE rotation_notice (
    school_id     TEXT NOT NULL REFERENCES school (id),
    kind          TEXT NOT NULL,                           -- registry | initiative
    initiative_id TEXT NOT NULL DEFAULT '',                -- empty for the registry key
    user_id       TEXT NOT NULL REFERENCES app_user (id),
    created_at    BIGINT NOT NULL,
    PRIMARY KEY (kind, initiative_id, user_id)
);

-- +goose Down
DROP TABLE rotation_notice;
DROP TABLE backup_state;
