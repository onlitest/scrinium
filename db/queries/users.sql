-- name: CreateUser :exec
INSERT INTO app_user (id, school_id, role, status, first_name, last_name, created_at)
VALUES (?, ?, ?, 'invited', ?, ?, ?);

-- name: GetUser :one
SELECT * FROM app_user WHERE id = ?;

-- name: GetUserByUsername :one
SELECT * FROM app_user WHERE username = ?;

-- name: GetUserByOIDC :one
SELECT * FROM app_user WHERE oidc_issuer = ? AND oidc_subject = ?;

-- name: CountUsername :one
SELECT COUNT(*) FROM app_user WHERE username = ?;

-- name: ActivateUser :execrows
UPDATE app_user SET
    status = 'active',
    username = ?,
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
    oidc_issuer = ?,
    oidc_subject = ?,
    activated_at = COALESCE(activated_at, sqlc.arg(activated_at))
WHERE id = sqlc.arg(id) AND status = 'invited';

-- name: StartReactivation :execrows
-- Back to invited: name, username, OIDC identity and first activation stay.
UPDATE app_user SET
    status = 'invited', locked_until = NULL,
    auth_secret_hash = NULL, auth_secret_salt = NULL,
    argon2_salt = NULL, argon2_memory_kib = NULL, argon2_iterations = NULL, argon2_parallelism = NULL,
    totp_secret_enc = NULL, totp_last_step = 0,
    public_key = NULL, encrypted_private_key = NULL, key_attestation = NULL
WHERE id = ? AND status IN ('active', 'locked');

-- name: ChangePassword :execrows
-- The first factor and what it encrypts; the key pair stays the same.
UPDATE app_user SET
    auth_secret_hash = ?, auth_secret_salt = ?,
    argon2_salt = ?, argon2_memory_kib = ?, argon2_iterations = ?, argon2_parallelism = ?,
    encrypted_private_key = ?
WHERE id = ? AND status = 'active';

-- name: UseTOTPStep :execrows
UPDATE app_user SET totp_last_step = ? WHERE id = ? AND totp_last_step < ?;

-- name: LockUser :execrows
UPDATE app_user SET status = 'locked', locked_until = ? WHERE id = ? AND status IN ('active', 'locked');

-- name: UnlockUser :execrows
UPDATE app_user SET status = 'active', locked_until = NULL WHERE id = ? AND status = 'locked';

-- name: RevokeUser :execrows
UPDATE app_user SET status = 'revoked', revoked_at = ?, locked_until = NULL
WHERE id = ? AND status <> 'revoked';

-- name: SetKeyAttestation :exec
UPDATE app_user SET key_attestation = ? WHERE id = ?;

-- name: GetSchoolUser :one
SELECT * FROM app_user WHERE id = ? AND school_id = ?;

-- name: ListUsers :many
SELECT * FROM app_user WHERE school_id = ? ORDER BY created_at, id;

-- name: CreateAccountLock :exec
INSERT INTO account_lock (id, school_id, user_id, cause, locked_at, locked_until, acknowledged)
VALUES (?, ?, ?, ?, ?, ?, FALSE);

-- name: GetLastAccountLock :one
SELECT * FROM account_lock WHERE user_id = ? ORDER BY locked_at DESC, locked_until DESC LIMIT 1;

-- name: ListUnacknowledgedLocks :many
SELECT l.id, l.user_id, u.first_name, u.last_name, l.cause, l.locked_at, l.locked_until
FROM account_lock l
JOIN app_user u ON u.id = l.user_id
WHERE l.school_id = ? AND l.acknowledged = FALSE
ORDER BY l.locked_at DESC, l.id;

-- name: AcknowledgeLocks :exec
UPDATE account_lock SET acknowledged = TRUE WHERE school_id = ? AND acknowledged = FALSE;

-- name: CreateActivationCode :exec
INSERT INTO activation_code (id, school_id, user_id, code_hash, expires_at, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetActivationCodeByHash :one
SELECT * FROM activation_code WHERE code_hash = ?;

-- name: GetActivationCode :one
SELECT * FROM activation_code WHERE id = ?;

-- name: UseActivationCode :execrows
UPDATE activation_code SET used_at = ? WHERE id = ? AND used_at IS NULL;

-- name: CreateActivation :exec
INSERT INTO activation (id, school_id, user_id, activation_code_id, argon2_salt,
    argon2_memory_kib, argon2_iterations, argon2_parallelism, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: GetActivation :one
SELECT * FROM activation WHERE id = ?;

-- name: SetActivationTOTP :exec
UPDATE activation SET totp_secret_enc = ? WHERE id = ?;

-- name: AddLoginFailure :exec
INSERT INTO login_failure (id, school_id, user_id, occurred_at) VALUES (?, ?, ?, ?);

-- name: CountLoginFailuresSince :one
SELECT COUNT(*) FROM login_failure WHERE user_id = ? AND occurred_at > ?;

-- name: ClearLoginFailures :exec
DELETE FROM login_failure WHERE user_id = ?;

-- name: CreateSession :exec
INSERT INTO user_session (id, school_id, user_id, token_hash, auth_time, created_at, last_seen_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: GetSessionByTokenHash :one
SELECT * FROM user_session WHERE token_hash = ?;

-- name: TouchSession :exec
UPDATE user_session SET last_seen_at = ? WHERE id = ?;

-- name: DeleteSession :exec
DELETE FROM user_session WHERE id = ?;

-- name: ListUnusedActivationCodes :many
SELECT user_id, expires_at FROM activation_code
WHERE school_id = ? AND used_at IS NULL
ORDER BY created_at, expires_at;

-- name: InvalidateActivationCodes :exec
UPDATE activation_code SET used_at = ? WHERE user_id = ? AND used_at IS NULL;

-- name: DeleteUserActivations :exec
DELETE FROM activation WHERE user_id = ?;

-- name: DeleteUserActivationCodes :exec
DELETE FROM activation_code WHERE user_id = ?;

-- name: DeleteOtherUserSessions :exec
DELETE FROM user_session WHERE user_id = ? AND id <> ?;

-- name: DeleteUserSessions :exec
DELETE FROM user_session WHERE user_id = ?;
