-- +goose Up
-- School: root of every table (one school per installation). Every table carries school_id.
-- Times are Unix milliseconds (BIGINT); UUIDs are TEXT.
CREATE TABLE school (
    id         TEXT PRIMARY KEY,
    code       TEXT NOT NULL UNIQUE, -- ministry school code (codice meccanografico)
    name       TEXT NOT NULL,
    created_at BIGINT NOT NULL
);

-- +goose Down
DROP TABLE school;
