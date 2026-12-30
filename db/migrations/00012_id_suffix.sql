-- Optional suffix of the pseudonyms of an initiative (docs/specs/fetta-2.md §3),
-- e.g. an email domain for the platforms that want one as user name.

-- +goose Up
ALTER TABLE initiative ADD COLUMN id_suffix TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE initiative DROP COLUMN id_suffix;
