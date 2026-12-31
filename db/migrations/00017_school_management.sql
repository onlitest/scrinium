-- Who installs and manages Scrinium (docs/specs/fetta-8.md §2.8; US-40). No row
-- until the principal says so.

-- +goose Up
CREATE TABLE school_management (
    school_id              TEXT PRIMARY KEY REFERENCES school (id),
    managed_by             TEXT NOT NULL CHECK (managed_by IN ('school', 'partner')),
    -- The technology partner: empty when the school manages Scrinium itself.
    partner_name           TEXT NOT NULL DEFAULT '',
    partner_tax_code       TEXT NOT NULL DEFAULT '',
    partner_address        TEXT NOT NULL DEFAULT '',
    partner_representative TEXT NOT NULL DEFAULT '',
    partner_email          TEXT NOT NULL DEFAULT ''
);

-- +goose Down
DROP TABLE school_management;
