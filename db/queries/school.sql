-- name: CountSchools :one
SELECT COUNT(*) FROM school;

-- name: CreateSchool :exec
INSERT INTO school (id, code, name, created_at) VALUES (?, ?, ?, ?);

-- name: GetSchool :one
SELECT * FROM school WHERE id = ?;

-- name: UpdateSchoolProfile :exec
UPDATE school SET dpo = ?, training_info = ? WHERE id = ?;

-- name: CountActivePrincipals :one
SELECT COUNT(*) FROM app_user WHERE role = 'principal' AND status IN ('active', 'locked');

-- name: CountOpenSchoolYears :one
SELECT COUNT(*) FROM school_year WHERE status = 'open';

-- name: CountSchoolYears :one
SELECT COUNT(*) FROM school_year;
