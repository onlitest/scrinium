-- +goose Up
-- Binding between the database and its keystore (spec §3.1 «Database legato
-- al keystore»). The keystore keys are valid only for the database they were
-- created with: the database records which keystore holds them and, for each
-- key, a fingerprint SHA-256("scrinium/keystore-check" || key), never the key.
CREATE TABLE keystore_binding (
    id         INTEGER PRIMARY KEY CHECK (id = 1),     -- a single row
    kind       TEXT NOT NULL,                          -- os | file | memory
    created_at BIGINT NOT NULL
);

CREATE TABLE keystore_key (
    name        TEXT PRIMARY KEY,                      -- users/totp, epoch/<id>, …
    fingerprint BLOB NOT NULL,
    created_at  BIGINT NOT NULL
);

-- +goose Down
DROP TABLE keystore_key;
DROP TABLE keystore_binding;
