-- name: GetKeystoreBinding :one
SELECT kind FROM keystore_binding WHERE id = 1;

-- name: CreateKeystoreBinding :exec
INSERT INTO keystore_binding (id, kind, created_at) VALUES (1, ?, ?);

-- name: ListKeystoreKeys :many
SELECT name, fingerprint FROM keystore_key ORDER BY name;

-- name: CreateKeystoreKey :exec
INSERT INTO keystore_key (name, fingerprint, created_at) VALUES (?, ?, ?);

-- name: ListAllOpenSchoolYearIDs :many
SELECT id FROM school_year WHERE status = 'open' ORDER BY id;

-- name: SetKeystoreKind :exec
UPDATE keystore_binding SET kind = ? WHERE id = 1;

-- name: DeleteKeystoreKey :exec
DELETE FROM keystore_key WHERE name = ?;
