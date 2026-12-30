-- name: CreateInitiative :exec
INSERT INTO initiative (id, school_id, school_year_id, name, ai_system, ai_partner, purpose, cohorts,
    description, student_instructions, requires_initial_password, id_format, id_prefix, id_suffix, activated_on, expires_on,
    expiry_override_reason, status, key_id, wrapped_key_recovery, expiry_acknowledged,
    created_by, created_at, updated_at, template_id, template_params)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'active', ?, ?, FALSE, ?, ?, ?, ?, ?);

-- name: GetInitiative :one
SELECT * FROM initiative WHERE id = ? AND school_id = ?;

-- name: ListYearInitiatives :many
SELECT * FROM initiative WHERE school_id = ? AND school_year_id = ? ORDER BY created_at, id;

-- name: UpdateInitiative :exec
UPDATE initiative
SET name = ?, ai_system = ?, ai_partner = ?, purpose = ?, cohorts = ?, description = ?,
    student_instructions = ?, template_params = ?,
    expires_on = ?, expiry_override_reason = ?, updated_at = ?
WHERE id = ?;

-- name: SetInitiativeStatus :exec
UPDATE initiative SET status = ?, updated_at = ? WHERE id = ?;

-- name: ListDueInitiatives :many
-- Initiatives past their expiry date (expires_on < today) still active or
-- suspended, in every school.
SELECT id, school_id, school_year_id, expires_on FROM initiative
WHERE status IN ('active', 'suspended') AND expires_on < ?
ORDER BY created_at, id;

-- name: ListUnacknowledgedExpired :many
SELECT id, name, expires_on FROM initiative
WHERE school_id = ? AND status = 'expired' AND expiry_acknowledged = FALSE
ORDER BY expires_on, created_at, id;

-- name: ListActiveExpiringBetween :many
SELECT id, name, expires_on FROM initiative
WHERE school_id = sqlc.arg(school_id) AND status = 'active'
  AND expires_on >= sqlc.arg(from_date) AND expires_on <= sqlc.arg(to_date)
ORDER BY expires_on, created_at, id;

-- name: AcknowledgeExpired :exec
UPDATE initiative SET expiry_acknowledged = TRUE
WHERE school_id = ? AND status = 'expired' AND expiry_acknowledged = FALSE;

-- name: CreateInitiativeGrant :exec
INSERT INTO initiative_grant (initiative_id, user_id, school_id, wrapped_key, starts_on, ends_on,
    authorized_by, last_reviewed_on)
VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ClampInitiativeGrants :exec
-- Shortens the grants that would outlast the initiative; never extends them.
UPDATE initiative_grant SET ends_on = sqlc.arg(expires_on)
WHERE initiative_id = sqlc.arg(initiative_id) AND ends_on > sqlc.arg(expires_on);

-- name: PutInitiativeGrant :exec
-- Replacing a grant keeps last_reviewed_on.
INSERT INTO initiative_grant (initiative_id, user_id, school_id, wrapped_key, starts_on, ends_on, authorized_by)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (initiative_id, user_id) DO UPDATE SET
    wrapped_key = excluded.wrapped_key, starts_on = excluded.starts_on, ends_on = excluded.ends_on,
    authorized_by = excluded.authorized_by;

-- name: GetInitiativeGrant :one
SELECT * FROM initiative_grant WHERE initiative_id = ? AND user_id = ?;

-- name: GetUsableGrant :one
-- The grant that counts for access: one left without a key by a reactivation
-- (docs/specs/fetta-6.md, 4.3) does not. Closed initiatives have no keys.
SELECT g.starts_on, g.ends_on FROM initiative_grant g
JOIN initiative i ON i.id = g.initiative_id
WHERE g.initiative_id = ? AND g.user_id = ? AND (length(g.wrapped_key) > 0 OR i.status = 'closed');

-- name: EmptyUserGrantKeys :exec
UPDATE initiative_grant SET wrapped_key = X'' WHERE user_id = ?;

-- name: PutMissingGrantKey :execrows
-- Gives the key back to a grant that has none, on a live initiative of the year.
UPDATE initiative_grant SET wrapped_key = sqlc.arg(wrapped_key)
WHERE initiative_id = sqlc.arg(initiative_id) AND user_id = sqlc.arg(user_id) AND length(wrapped_key) = 0
    AND EXISTS (
        SELECT 1 FROM initiative i
        WHERE i.id = sqlc.arg(initiative_id) AND i.school_year_id = sqlc.arg(school_year_id) AND i.status <> 'closed'
    );

-- name: ListInitiativeGrants :many
SELECT g.initiative_id, g.user_id, u.first_name, u.last_name, u.role, g.starts_on, g.ends_on,
    g.authorized_by, g.last_reviewed_on,
    CAST(length(g.wrapped_key) = 0 AND i.status <> 'closed' AS BOOLEAN) AS key_missing
FROM initiative_grant g
JOIN app_user u ON u.id = g.user_id
JOIN initiative i ON i.id = g.initiative_id
WHERE g.initiative_id = ?
ORDER BY u.last_name, u.first_name, g.user_id;

-- name: ListUserYearGrants :many
SELECT g.initiative_id, g.user_id, u.first_name, u.last_name, u.role, g.starts_on, g.ends_on,
    g.authorized_by, g.last_reviewed_on, i.name AS initiative_name, i.status AS initiative_status,
    CAST(length(g.wrapped_key) = 0 AND i.status <> 'closed' AS BOOLEAN) AS key_missing
FROM initiative_grant g
JOIN app_user u ON u.id = g.user_id
JOIN initiative i ON i.id = g.initiative_id
WHERE g.user_id = ? AND i.school_year_id = ?
ORDER BY i.name, i.id;

-- name: DeleteInitiativeGrant :execrows
DELETE FROM initiative_grant WHERE initiative_id = ? AND user_id = ?;

-- name: DeleteUserGrants :exec
DELETE FROM initiative_grant WHERE user_id = ?;

-- name: ReviewTeacherGrants :execrows
UPDATE initiative_grant SET last_reviewed_on = ?
WHERE initiative_id = ? AND user_id IN (SELECT id FROM app_user WHERE role = 'teacher');

-- name: ListTeacherGrants :many
-- Grants of teachers in the active initiatives of a school (review notices).
SELECT i.id, i.name, g.starts_on, g.ends_on, g.last_reviewed_on
FROM initiative_grant g
JOIN initiative i ON i.id = g.initiative_id
JOIN app_user u ON u.id = g.user_id
WHERE i.school_id = ? AND i.status = 'active' AND u.role = 'teacher'
ORDER BY i.created_at, i.id;

-- name: ListUserInitiativeGrants :many
-- Every usable grant of a user (see GetUsableGrant); internal/grants decides
-- which ones are active.
SELECT g.initiative_id, g.wrapped_key, g.starts_on, g.ends_on, i.school_year_id, i.status
FROM initiative_grant g
JOIN initiative i ON i.id = g.initiative_id
WHERE g.user_id = ? AND (length(g.wrapped_key) > 0 OR i.status = 'closed')
ORDER BY i.created_at, i.id;

-- name: CountInitiativeCredentials :many
-- exported and withdrawn also count the older exports of an account.
SELECT status, COUNT(*) AS n, COUNT(CASE WHEN export_pending THEN 1 END) AS pending,
    COUNT(exported_at) AS exported, COUNT(withdrawn_at) AS withdrawn
FROM credential WHERE initiative_id = ? GROUP BY status;

-- name: CountYearCredentials :many
SELECT c.initiative_id, c.status, COUNT(*) AS n, COUNT(CASE WHEN c.export_pending THEN 1 END) AS pending,
    COUNT(c.exported_at) AS exported, COUNT(c.withdrawn_at) AS withdrawn
FROM credential c
JOIN initiative i ON i.id = c.initiative_id
WHERE i.school_id = ? AND i.school_year_id = ?
GROUP BY c.initiative_id, c.status;

-- name: ListSoleGrants :many
-- Active or suspended initiatives granted to the user and to no other active
-- or locked principal.
SELECT g.initiative_id FROM initiative_grant g
JOIN initiative i ON i.id = g.initiative_id
WHERE g.user_id = ? AND i.status IN ('active', 'suspended') AND NOT EXISTS (
    SELECT 1 FROM initiative_grant o JOIN app_user u ON u.id = o.user_id
    WHERE o.initiative_id = g.initiative_id AND o.user_id <> g.user_id AND u.role = 'principal'
      AND u.status IN ('active', 'locked')
);

-- name: SetAuthorizationData :exec
UPDATE initiative SET training_notes = ?, dpo_opinion = ?, review_on = ?, updated_at = ? WHERE id = ?;
