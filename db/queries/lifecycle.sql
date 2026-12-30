-- name: ListClosingInitiatives :many
-- Every initiative of a year with the number of its credentials, whatever
-- their status. to_withdraw: exported, ended and in no withdrawal file;
-- exported_live: exported and still active or suspended.
SELECT i.id, i.name, i.status, i.expires_on, i.template_id,
    (SELECT COUNT(*) FROM credential c WHERE c.initiative_id = i.id) AS credentials,
    (SELECT COUNT(*) FROM credential c WHERE c.initiative_id = i.id AND c.status IN ('revoked', 'expired')
        AND c.exported_at IS NOT NULL AND c.withdrawn_at IS NULL) AS to_withdraw,
    (SELECT COUNT(*) FROM credential c WHERE c.initiative_id = i.id AND c.status IN ('active', 'suspended')
        AND c.exported_at IS NOT NULL) AS exported_live
FROM initiative i
WHERE i.school_year_id = ?
ORDER BY i.created_at, i.id;

-- name: ListRenewableCredentials :many
-- The credentials that pass to the renewed initiative.
SELECT id, student_id, ai_id_enc, initial_password_enc, status, printed_at, export_pending, exported_at FROM credential
WHERE initiative_id = ? AND status IN ('active', 'suspended')
ORDER BY id;

-- name: ListRenewalHolders :many
-- Users who can use an account and hold a grant on the initiative, and
-- whether they have the key of the year it moves to.
SELECT u.id, u.first_name, u.last_name, u.role, u.public_key, u.key_attestation,
    g.wrapped_key, g.starts_on, g.ends_on, g.authorized_by, g.last_reviewed_on,
    EXISTS (
        SELECT 1 FROM user_year_key k
        WHERE k.user_id = u.id AND k.school_year_id = sqlc.arg(target_year_id)
    ) AS has_year_key
FROM initiative_grant g JOIN app_user u ON u.id = g.user_id
WHERE g.initiative_id = sqlc.arg(initiative_id) AND u.status IN ('active', 'locked')
    AND length(g.wrapped_key) > 0
ORDER BY u.last_name, u.first_name, u.id;

-- name: CountInitiativeKeyID :one
SELECT COUNT(*) FROM initiative WHERE key_id = ?;

-- name: RenewInitiative :exec
-- Copies an initiative into another year, with a new key. The data of the
-- authorization report stay empty: they must be redone for the new year.
INSERT INTO initiative (id, school_id, school_year_id, name, ai_system, ai_partner, purpose, cohorts,
    description, student_instructions, requires_initial_password, id_format, id_prefix, id_suffix, activated_on, expires_on,
    expiry_override_reason, status, key_id, wrapped_key_recovery, expiry_acknowledged,
    created_by, created_at, updated_at, renewed_from, template_id, template_params)
SELECT CAST(sqlc.arg(id) AS TEXT), s.school_id, CAST(sqlc.arg(school_year_id) AS TEXT), s.name, s.ai_system,
    s.ai_partner, s.purpose, s.cohorts, s.description, s.student_instructions, s.requires_initial_password, s.id_format, s.id_prefix,
    s.id_suffix,
    CAST(sqlc.arg(activated_on) AS TEXT), s.expires_on, sqlc.narg(expiry_override_reason), s.status,
    CAST(sqlc.arg(key_id) AS BLOB), CAST(sqlc.arg(wrapped_key_recovery) AS BLOB), FALSE,
    CAST(sqlc.arg(created_by) AS TEXT), CAST(sqlc.arg(created_at) AS INTEGER), CAST(sqlc.arg(created_at) AS INTEGER),
    s.id, s.template_id, s.template_params
FROM initiative s WHERE s.id = sqlc.arg(source_id);

-- name: RenewCredential :exec
INSERT INTO credential (id, school_id, initiative_id, student_id, ai_id_enc, ai_id_index,
    initial_password_enc, status, printed_at, export_pending, exported_at, created_by, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: DeleteYearCredentials :execrows
DELETE FROM credential WHERE initiative_id IN (SELECT id FROM initiative WHERE school_year_id = ?);

-- name: CloseYearInitiatives :execrows
-- Closes every initiative of a year and empties its recovery key.
UPDATE initiative SET status = 'closed', wrapped_key_recovery = X'', updated_at = ? WHERE school_year_id = ?;

-- name: EmptyYearGrantKeys :exec
-- The list of the authorized staff stays, their keys do not.
UPDATE initiative_grant SET wrapped_key = X''
WHERE initiative_id IN (SELECT id FROM initiative WHERE school_year_id = ?);

-- name: DeleteYearUserKeys :exec
DELETE FROM user_year_key WHERE school_year_id = ?;

-- name: ClearYearRotationNotices :exec
DELETE FROM rotation_notice
WHERE kind = 'initiative' AND initiative_id IN (SELECT id FROM initiative WHERE school_year_id = ?);

-- name: CloseSchoolYear :exec
UPDATE school_year SET status = 'closed', closed_at = ?, wrapped_year_key_recovery = X'',
    wrapped_registry_key_recovery = X''
WHERE id = ?;

-- name: ListClosedSchoolYearIDs :many
-- Closed years whose epoch key is still to be destroyed.
SELECT id FROM school_year WHERE status = 'closed' ORDER BY id;

-- name: ShredSchoolYear :exec
UPDATE school_year SET status = 'shredded', shredded_at = ? WHERE id = ? AND status = 'closed';

-- name: SetSheetDestroyed :exec
UPDATE school_year SET sheet_destroyed_at = ? WHERE id = ?;

-- name: CreateDeletionReport :exec
INSERT INTO deletion_report (id, school_id, kind, school_year_id, occurred_at, actor_id, data, audit_seq, audit_hash)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListDeletionReports :many
SELECT * FROM deletion_report WHERE school_id = ? ORDER BY occurred_at DESC, audit_seq DESC;

-- name: GetDeletionReport :one
SELECT * FROM deletion_report WHERE id = ? AND school_id = ?;

-- name: ListCleanupStudents :many
-- Students without any credential, whatever its status, in an initiative in
-- progress; enrolled: they are in a class of an open year.
SELECT s.id, EXISTS (
    SELECT 1 FROM enrollment e JOIN school_year y ON y.id = e.school_year_id
    WHERE e.student_id = s.id AND y.status = 'open'
) AS enrolled
FROM student s
WHERE s.school_id = ? AND NOT EXISTS (
    SELECT 1 FROM credential c
    JOIN initiative i ON i.id = c.initiative_id
    JOIN school_year y ON y.id = i.school_year_id
    WHERE c.student_id = s.id AND i.status IN ('active', 'suspended') AND y.status = 'open'
)
ORDER BY s.id;

-- name: ListCleanupWithdrawals :many
-- Initiatives with a template and the accounts to suspend that a cleanup would
-- delete: exported, ended, in no withdrawal file, of the students of
-- ListCleanupStudents.
SELECT w.id, w.name, w.template_id, COUNT(*) AS credentials
FROM credential x JOIN initiative w ON w.id = x.initiative_id
WHERE w.school_id = ? AND w.template_id <> '' AND x.status IN ('revoked', 'expired')
    AND x.exported_at IS NOT NULL AND x.withdrawn_at IS NULL
    AND NOT EXISTS (
        SELECT 1 FROM credential c
        JOIN initiative i ON i.id = c.initiative_id
        JOIN school_year y ON y.id = i.school_year_id
        WHERE c.student_id = x.student_id AND i.status IN ('active', 'suspended') AND y.status = 'open'
    )
GROUP BY w.id, w.name, w.template_id, w.created_at
ORDER BY w.created_at, w.id;

-- name: CountStudents :one
SELECT COUNT(*) FROM student WHERE school_id = ?;

-- name: DeleteStudentEnrollments :exec
DELETE FROM enrollment WHERE student_id = ?;

-- name: DeleteStudentCredentials :execrows
DELETE FROM credential WHERE student_id = ?;

-- name: DeleteStudent :exec
DELETE FROM student WHERE id = ? AND school_id = ?;
