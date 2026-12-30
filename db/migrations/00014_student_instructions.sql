-- Instructions for the student printed on the delivery slips of an initiative
-- (docs/specs/fetta-2.md §4.3), one point per line; empty means the default
-- text of the client.

-- +goose Up
ALTER TABLE initiative ADD COLUMN student_instructions TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE initiative DROP COLUMN student_instructions;
