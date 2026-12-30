-- +goose Up
-- School years and wrapped keys (US-09, US-10). Every wrapped key tied to a
-- year carries the server-side epoch layer; the epoch key lives only in the
-- keystore.
CREATE TABLE school_year (
    id                            TEXT PRIMARY KEY,
    school_id                     TEXT NOT NULL REFERENCES school (id),
    label                         TEXT NOT NULL,      -- YYYY/YYYY
    starts_on                     TEXT NOT NULL,      -- YYYY-MM-DD
    ends_on                       TEXT NOT NULL,
    status                        TEXT NOT NULL,      -- open | closed | shredded
    recovery_public_key           BLOB NOT NULL,
    recovery_check_hash           BLOB NOT NULL,
    recovery_verified             BOOLEAN NOT NULL DEFAULT FALSE,
    wrapped_year_key_recovery     BLOB NOT NULL,      -- seal(epoch_key, wrapped)
    wrapped_registry_key_recovery BLOB NOT NULL,      -- seal(epoch_key, wrapped)
    created_at                    BIGINT NOT NULL,
    UNIQUE (school_id, label)
);

CREATE TABLE user_year_key (
    school_year_id TEXT NOT NULL REFERENCES school_year (id),
    user_id        TEXT NOT NULL REFERENCES app_user (id),
    school_id      TEXT NOT NULL REFERENCES school (id),
    wrapped_key    BLOB NOT NULL,                     -- seal(epoch_key, wrapped)
    PRIMARY KEY (school_year_id, user_id)
);

-- The registry key is not tied to a year: no epoch layer for users.
CREATE TABLE user_registry_key (
    user_id     TEXT PRIMARY KEY REFERENCES app_user (id),
    school_id   TEXT NOT NULL REFERENCES school (id),
    wrapped_key BLOB NOT NULL
);

-- +goose Down
DROP TABLE user_registry_key;
DROP TABLE user_year_key;
DROP TABLE school_year;
