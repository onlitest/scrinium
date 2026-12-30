-- name: NoteRegistryKeyLoss :exec
-- Before revoking a user: a notice if they hold the registry key.
INSERT INTO rotation_notice (school_id, kind, initiative_id, user_id, created_at)
SELECT k.school_id, 'registry', '', k.user_id, CAST(sqlc.arg(created_at) AS INTEGER)
FROM user_registry_key k WHERE k.user_id = sqlc.arg(user_id)
ON CONFLICT (kind, initiative_id, user_id) DO UPDATE SET created_at = excluded.created_at;

-- name: NoteUserGrantsLoss :exec
-- Before revoking a user: a notice for every initiative key they hold.
INSERT INTO rotation_notice (school_id, kind, initiative_id, user_id, created_at)
SELECT g.school_id, 'initiative', g.initiative_id, g.user_id, CAST(sqlc.arg(created_at) AS INTEGER)
FROM initiative_grant g JOIN initiative i ON i.id = g.initiative_id
WHERE g.user_id = sqlc.arg(user_id) AND i.status <> 'closed'
ON CONFLICT (kind, initiative_id, user_id) DO UPDATE SET created_at = excluded.created_at;

-- name: NoteGrantLoss :exec
-- Before revoking a single grant.
INSERT INTO rotation_notice (school_id, kind, initiative_id, user_id, created_at)
SELECT g.school_id, 'initiative', g.initiative_id, g.user_id, CAST(sqlc.arg(created_at) AS INTEGER)
FROM initiative_grant g JOIN initiative i ON i.id = g.initiative_id
WHERE g.user_id = sqlc.arg(user_id) AND g.initiative_id = sqlc.arg(initiative_id) AND i.status <> 'closed'
ON CONFLICT (kind, initiative_id, user_id) DO UPDATE SET created_at = excluded.created_at;

-- name: ListRotationNotices :many
SELECT n.kind, n.initiative_id, u.first_name, u.last_name, n.created_at
FROM rotation_notice n JOIN app_user u ON u.id = n.user_id
WHERE n.school_id = ?
ORDER BY n.created_at, u.last_name, u.first_name, u.id;

-- name: ClearRotationNotices :exec
DELETE FROM rotation_notice WHERE school_id = ? AND kind = ? AND initiative_id = ?;

-- name: ListKeyInitiatives :many
-- Initiatives whose key can be rotated, and whether the user holds it.
SELECT i.id, i.name, EXISTS (
    SELECT 1 FROM initiative_grant g WHERE g.initiative_id = i.id AND g.user_id = sqlc.arg(user_id)
) AS held
FROM initiative i JOIN school_year y ON y.id = i.school_year_id
WHERE i.school_id = sqlc.arg(school_id) AND i.status <> 'closed' AND y.status = 'open'
ORDER BY i.name, i.id;

-- name: ListAllStudents :many
SELECT id, encrypted_profile FROM student WHERE school_id = ? ORDER BY id;

-- name: ListRegistryHolders :many
SELECT u.id, u.first_name, u.last_name, u.role, u.public_key, u.key_attestation, k.wrapped_key
FROM user_registry_key k JOIN app_user u ON u.id = k.user_id
WHERE k.school_id = ? ORDER BY u.last_name, u.first_name, u.id;

-- name: ListInitiativeHolders :many
-- Without the grants that have no key (docs/specs/fetta-6.md, 4.3).
SELECT u.id, u.first_name, u.last_name, u.role, u.public_key, u.key_attestation, g.wrapped_key
FROM initiative_grant g JOIN app_user u ON u.id = g.user_id
WHERE g.initiative_id = ? AND length(g.wrapped_key) > 0 ORDER BY u.last_name, u.first_name, u.id;

-- name: ListCredentialCiphertexts :many
-- Every credential, whatever its status: all of them change key.
SELECT id, ai_id_enc, initial_password_enc FROM credential WHERE initiative_id = ? ORDER BY id;

-- name: ReencryptStudent :exec
UPDATE student SET encrypted_profile = ?, lookup_hmac = ? WHERE id = ? AND school_id = ?;

-- name: ReencryptCredential :exec
UPDATE credential SET ai_id_enc = ?, ai_id_index = ?, initial_password_enc = ?
WHERE id = ? AND initiative_id = ?;

-- name: SetGrantKey :exec
UPDATE initiative_grant SET wrapped_key = ? WHERE initiative_id = ? AND user_id = ?;

-- name: SetInitiativeKey :exec
UPDATE initiative SET key_id = ?, wrapped_key_recovery = ? WHERE id = ?;
