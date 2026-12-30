-- name: CreateCredential :exec
INSERT INTO credential (id, school_id, initiative_id, student_id, ai_id_enc, ai_id_index,
    initial_password_enc, status, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, ?);

-- name: GetCredential :one
SELECT * FROM credential WHERE id = ? AND school_id = ?;

-- name: ListInitiativeCredentials :many
-- The list never carries ciphertexts or the index (spec fetta-2 4.5).
SELECT id, student_id, status, created_at, revoked_at, revocation_reason, printed_at
FROM credential WHERE initiative_id = ?
ORDER BY created_at, id;

-- name: ListActiveCredentialSecrets :many
-- The active credentials: all of them, or only those with export_pending.
SELECT id, ai_id_enc, initial_password_enc FROM credential
WHERE initiative_id = sqlc.arg(initiative_id) AND status = 'active'
    AND (export_pending OR CAST(sqlc.arg(every) AS BOOLEAN))
ORDER BY created_at, id;

-- name: MarkCredentialsExported :exec
-- The credentials of ListActiveCredentialSecrets, in the same transaction.
UPDATE credential SET export_pending = FALSE, exported_at = CAST(sqlc.arg(now) AS INTEGER), updated_at = CAST(sqlc.arg(now) AS INTEGER)
WHERE initiative_id = sqlc.arg(initiative_id) AND status = 'active'
    AND (export_pending OR CAST(sqlc.arg(every) AS BOOLEAN));

-- name: ListWithdrawnCredentialSecrets :many
-- The exported credentials that ended: all of them, or only those in no
-- withdrawal file yet.
SELECT id, ai_id_enc FROM credential
WHERE initiative_id = sqlc.arg(initiative_id) AND status IN ('revoked', 'expired') AND exported_at IS NOT NULL
    AND (withdrawn_at IS NULL OR CAST(sqlc.arg(every) AS BOOLEAN))
ORDER BY created_at, id;

-- name: MarkCredentialsWithdrawn :exec
-- The credentials of ListWithdrawnCredentialSecrets, in the same transaction.
UPDATE credential SET withdrawn_at = CAST(sqlc.arg(now) AS INTEGER), updated_at = CAST(sqlc.arg(now) AS INTEGER)
WHERE initiative_id = sqlc.arg(initiative_id) AND status IN ('revoked', 'expired') AND exported_at IS NOT NULL
    AND (withdrawn_at IS NULL OR CAST(sqlc.arg(every) AS BOOLEAN));

-- name: CountLiveStudentCredentials :one
SELECT COUNT(*) FROM credential
WHERE initiative_id = ? AND student_id = ? AND status IN ('active', 'suspended');

-- name: CountCredentialIndex :one
SELECT COUNT(*) FROM credential WHERE ai_id_index = ?;

-- name: MoveInitiativeCredentials :execrows
-- Moves the credentials of an initiative from one status (the last
-- parameter) to another (the first).
UPDATE credential SET status = ?, updated_at = ?
WHERE initiative_id = ? AND status = ?;

-- name: ExpireInitiativeCredentials :execrows
UPDATE credential SET status = 'expired', updated_at = ?
WHERE initiative_id = ? AND status IN ('active', 'suspended');

-- name: RevokeCredential :exec
UPDATE credential SET status = 'revoked', revocation_reason = ?, revoked_at = ?, updated_at = ?
WHERE id = ?;

-- name: SetCredentialPassword :exec
UPDATE credential SET initial_password_enc = ?, export_pending = TRUE, updated_at = ? WHERE id = ?;

-- name: MarkCredentialPrinted :exec
UPDATE credential SET printed_at = ?, updated_at = ? WHERE id = ? AND printed_at IS NULL;

-- name: FindCredentialByIndex :one
SELECT * FROM credential WHERE school_id = ? AND initiative_id = ? AND ai_id_index = ?;

-- name: ListStudentCredentials :many
-- Credentials of a student in the initiatives of a year, by initiative; within
-- an initiative the first is the one FindStudentCredential returns.
SELECT i.id AS initiative_id, i.name, i.status AS initiative_status, c.status AS credential_status
FROM credential c
JOIN initiative i ON i.id = c.initiative_id
WHERE c.school_id = ? AND i.school_year_id = ? AND c.student_id = ?
ORDER BY i.name, i.id, CASE WHEN c.status = 'active' THEN 0 ELSE 1 END, c.created_at DESC, c.updated_at DESC, c.id;

-- name: FindStudentCredential :one
-- The active credential of the student, otherwise the most recent one.
SELECT * FROM credential
WHERE school_id = ? AND initiative_id = ? AND student_id = ?
ORDER BY CASE WHEN status = 'active' THEN 0 ELSE 1 END, created_at DESC, updated_at DESC, id
LIMIT 1;
