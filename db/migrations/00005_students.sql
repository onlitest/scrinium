-- +goose Up
-- Classes, students and enrollments (US-12, US-13, US-14). Student profiles
-- are envelopes encrypted with the registry key: the server never opens them.
CREATE TABLE class (
    id             TEXT PRIMARY KEY,
    school_id      TEXT NOT NULL REFERENCES school (id),
    school_year_id TEXT NOT NULL REFERENCES school_year (id),
    grade          INTEGER NOT NULL,
    section        TEXT NOT NULL,
    track          TEXT NOT NULL DEFAULT '',
    created_at     BIGINT NOT NULL,
    UNIQUE (school_year_id, grade, section, track)
);

CREATE TABLE student (
    id                TEXT PRIMARY KEY,
    school_id         TEXT NOT NULL REFERENCES school (id),
    encrypted_profile BLOB NOT NULL,
    lookup_hmac       BLOB,
    status            TEXT NOT NULL,                  -- active | not_enrolled
    created_at        BIGINT NOT NULL,
    updated_at        BIGINT NOT NULL,
    UNIQUE (school_id, lookup_hmac)
);
CREATE INDEX student_created ON student (school_id, created_at, id);

CREATE TABLE enrollment (
    student_id     TEXT NOT NULL REFERENCES student (id),
    class_id       TEXT NOT NULL REFERENCES class (id),
    school_id      TEXT NOT NULL REFERENCES school (id),
    school_year_id TEXT NOT NULL REFERENCES school_year (id),
    PRIMARY KEY (student_id, class_id)
);
CREATE INDEX enrollment_year ON enrollment (school_year_id, student_id);

-- +goose Down
DROP TABLE enrollment;
DROP TABLE student;
DROP TABLE class;
