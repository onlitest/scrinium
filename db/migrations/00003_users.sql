-- +goose Up
-- Staff accounts, activation codes, activations, login failures and server
-- sessions (US-02, US-05, login with the embedded OpenID Provider).
CREATE TABLE app_user (
    id                    TEXT PRIMARY KEY,
    school_id             TEXT NOT NULL REFERENCES school (id),
    role                  TEXT NOT NULL,              -- principal | teacher
    status                TEXT NOT NULL,              -- invited | active | locked
    first_name            TEXT NOT NULL,
    last_name             TEXT NOT NULL,
    username              TEXT UNIQUE,
    auth_secret_hash      BLOB,                  -- SHA-256(auth_secret_salt ‖ auth_secret)
    auth_secret_salt      BLOB,
    argon2_salt           BLOB,
    argon2_memory_kib     INTEGER,
    argon2_iterations     INTEGER,
    argon2_parallelism    INTEGER,
    totp_secret_enc       BLOB,                  -- envelope, key in the keystore
    totp_last_step        BIGINT NOT NULL DEFAULT 0,  -- last TOTP step used successfully
    public_key            BLOB,
    encrypted_private_key BLOB,
    oidc_issuer           TEXT,
    oidc_subject          TEXT,
    created_at            BIGINT NOT NULL,
    activated_at          BIGINT,
    UNIQUE (oidc_issuer, oidc_subject)
);

CREATE TABLE activation_code (
    id         TEXT PRIMARY KEY,
    school_id  TEXT NOT NULL REFERENCES school (id),
    user_id    TEXT NOT NULL REFERENCES app_user (id),
    code_hash  BLOB NOT NULL UNIQUE,                  -- SHA-256 of the code; the code itself is never stored
    expires_at BIGINT NOT NULL,
    used_at    BIGINT,
    created_at BIGINT NOT NULL
);

CREATE TABLE activation (
    id                 TEXT PRIMARY KEY,
    school_id          TEXT NOT NULL REFERENCES school (id),
    user_id            TEXT NOT NULL REFERENCES app_user (id),
    activation_code_id TEXT NOT NULL REFERENCES activation_code (id),
    argon2_salt        BLOB NOT NULL,
    argon2_memory_kib  INTEGER NOT NULL,
    argon2_iterations  INTEGER NOT NULL,
    argon2_parallelism INTEGER NOT NULL,
    totp_secret_enc    BLOB,
    created_at         BIGINT NOT NULL
);

CREATE TABLE login_failure (
    id          TEXT PRIMARY KEY,
    school_id   TEXT NOT NULL REFERENCES school (id),
    user_id     TEXT NOT NULL REFERENCES app_user (id),
    occurred_at BIGINT NOT NULL
);
CREATE INDEX login_failure_user ON login_failure (user_id, occurred_at);

CREATE TABLE user_session (
    id           TEXT PRIMARY KEY,
    school_id    TEXT NOT NULL REFERENCES school (id),
    user_id      TEXT NOT NULL REFERENCES app_user (id),
    token_hash   BLOB NOT NULL UNIQUE,                -- SHA-256 of the cookie value
    auth_time    BIGINT NOT NULL,
    created_at   BIGINT NOT NULL,
    last_seen_at BIGINT NOT NULL
);

-- +goose Down
DROP TABLE user_session;
DROP TABLE login_failure;
DROP TABLE activation;
DROP TABLE activation_code;
DROP TABLE app_user;
