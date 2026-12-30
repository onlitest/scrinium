-- name: GetOpenYearByRecoveryKey :one
SELECT * FROM school_year WHERE recovery_public_key = ? AND status = 'open';

-- name: ListSchoolPrincipals :many
SELECT * FROM app_user
WHERE school_id = ? AND role = 'principal' AND status IN ('active', 'locked')
ORDER BY last_name, first_name, id;

-- name: ListLiveYearInitiatives :many
-- Initiatives of a year whose key is still in use.
SELECT * FROM initiative WHERE school_year_id = ? AND status <> 'closed' ORDER BY created_at, id;

-- name: ReplaceUserCredentials :execrows
UPDATE app_user SET
    status = 'active',
    locked_until = NULL,
    auth_secret_hash = ?,
    auth_secret_salt = ?,
    argon2_salt = ?,
    argon2_memory_kib = ?,
    argon2_iterations = ?,
    argon2_parallelism = ?,
    totp_secret_enc = ?,
    totp_last_step = ?,
    public_key = ?,
    encrypted_private_key = ?,
    key_attestation = NULL
WHERE id = ? AND status IN ('active', 'locked');

-- name: SetRecoverySheet :exec
UPDATE school_year SET recovery_public_key = ?, recovery_check_hash = ?, recovery_verified = FALSE,
    wrapped_year_key_recovery = ?, wrapped_registry_key_recovery = ?
WHERE id = ?;

-- name: SetYearRegistryRecovery :exec
UPDATE school_year SET wrapped_registry_key_recovery = ? WHERE id = ?;

-- name: SetInitiativeRecoveryKey :exec
UPDATE initiative SET wrapped_key_recovery = ? WHERE id = ?;

-- name: DeleteSchoolSessions :exec
-- Closes every session of the school except one ('' closes them all).
DELETE FROM user_session WHERE school_id = ? AND id <> ?;
