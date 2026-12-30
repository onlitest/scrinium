-- +goose Up
-- Accounts of the embedded OpenID Provider are bound to a fixed issuer, not to
-- its URL, so the same database works from any address (docs/specs/fetta-1.md
-- §3.3). Their subject is the user id; accounts of an external provider keep
-- the provider's own issuer and subject.
UPDATE app_user SET oidc_issuer = 'scrinium:embedded' WHERE oidc_subject = id;

-- +goose Down
-- The previous URL is not recorded: nothing to restore.
SELECT 1;
