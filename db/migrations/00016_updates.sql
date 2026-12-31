-- New versions of Scrinium (docs/specs/aggiornamenti.md; US-43). Nothing here
-- comes from the school: feed is the file of the site, the same for everyone.

-- +goose Up
CREATE TABLE update_state (
    id            INTEGER PRIMARY KEY CHECK (id = 1),   -- a single row
    enabled       BOOLEAN NOT NULL DEFAULT TRUE,
    checked_at    BIGINT,                               -- last successful check
    last_error_at BIGINT,                               -- NULL after a successful check
    feed          TEXT                                  -- JSON, NULL before the first check
);
INSERT INTO update_state (id) VALUES (1);

-- +goose Down
DROP TABLE update_state;
