-- Platform template of an initiative and export state of its credentials
-- (docs/specs/modelli-iniziativa.md §8). An empty template_id means no
-- template; template_params is a JSON object checked by the template.
-- export_pending: the account is new, or has a new password, since the last
-- export. withdrawn_at: last file that suspends the account on the platform.

-- +goose Up
ALTER TABLE initiative ADD COLUMN template_id TEXT NOT NULL DEFAULT '';
ALTER TABLE initiative ADD COLUMN template_params TEXT NOT NULL DEFAULT '{}';
ALTER TABLE credential ADD COLUMN export_pending BOOLEAN NOT NULL DEFAULT TRUE;
ALTER TABLE credential ADD COLUMN exported_at BIGINT;
ALTER TABLE credential ADD COLUMN withdrawn_at BIGINT;

-- +goose Down
ALTER TABLE credential DROP COLUMN withdrawn_at;
ALTER TABLE credential DROP COLUMN exported_at;
ALTER TABLE credential DROP COLUMN export_pending;
ALTER TABLE initiative DROP COLUMN template_params;
ALTER TABLE initiative DROP COLUMN template_id;
