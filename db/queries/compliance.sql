-- name: ListInitiativeTeacherGrants :many
-- Every authorisation of a teacher for an initiative, also expired or future; a
-- revoked one no longer exists.
SELECT u.first_name, u.last_name, g.starts_on, g.ends_on, g.last_reviewed_on,
    a.first_name AS authorizer_first_name, a.last_name AS authorizer_last_name
FROM initiative_grant g
JOIN app_user u ON u.id = g.user_id
JOIN app_user a ON a.id = g.authorized_by
WHERE g.school_id = ? AND g.initiative_id = ? AND u.role = 'teacher'
ORDER BY u.last_name, u.first_name, u.id;

-- name: CountActiveUsers :many
-- Accounts in use by role; a temporary lock does not take one away.
SELECT role, COUNT(*) AS users FROM app_user
WHERE school_id = ? AND status IN ('active', 'locked')
GROUP BY role;

-- name: CountDeletionReports :one
SELECT COUNT(*) FROM deletion_report WHERE school_id = ?;
