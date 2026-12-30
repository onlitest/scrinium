-- name: CreateClass :exec
INSERT INTO class (id, school_id, school_year_id, grade, section, track, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: FindClass :one
SELECT * FROM class WHERE school_year_id = ? AND grade = ? AND section = ? AND track = ?;

-- name: GetClass :one
SELECT * FROM class WHERE id = ? AND school_id = ?;

-- name: ListClasses :many
SELECT * FROM class WHERE school_year_id = ? ORDER BY grade, section, track;

-- name: CreateStudent :exec
INSERT INTO student (id, school_id, encrypted_profile, lookup_hmac, status, created_at, updated_at)
VALUES (?, ?, ?, ?, 'active', ?, ?);

-- name: GetStudent :one
SELECT * FROM student WHERE id = ? AND school_id = ?;

-- name: GetStudentByLookup :one
SELECT * FROM student WHERE school_id = ? AND lookup_hmac = ?;

-- name: UpdateStudent :exec
UPDATE student SET encrypted_profile = ?, lookup_hmac = ?, updated_at = ? WHERE id = ?;

-- name: DeleteYearEnrollments :exec
DELETE FROM enrollment WHERE student_id = ? AND school_year_id = ?;

-- name: CreateEnrollment :exec
INSERT INTO enrollment (student_id, class_id, school_id, school_year_id) VALUES (?, ?, ?, ?);

-- name: ListStudentEnrollments :many
SELECT c.* FROM enrollment e JOIN class c ON c.id = e.class_id
WHERE e.student_id = ? AND e.school_year_id = ?
ORDER BY c.grade, c.section, c.track;

-- name: ListYearEnrollments :many
SELECT e.student_id, c.id, c.school_year_id, c.grade, c.section, c.track
FROM enrollment e JOIN class c ON c.id = e.class_id
WHERE e.school_year_id = ?
ORDER BY c.grade, c.section, c.track;

-- name: ListStudents :many
-- Students of the school enrolled in a class of the year that matches every
-- given filter; with include_unassigned, also students without any class in
-- the year.
SELECT s.* FROM student s
WHERE s.school_id = sqlc.arg(school_id)
  AND (
    EXISTS (
        SELECT 1 FROM enrollment e JOIN class c ON c.id = e.class_id
        WHERE e.student_id = s.id
          AND e.school_year_id = sqlc.arg(school_year_id)
          AND (sqlc.narg(grade) IS NULL OR c.grade = sqlc.narg(grade))
          AND (sqlc.narg(section) IS NULL OR c.section = sqlc.narg(section))
          AND (sqlc.narg(track) IS NULL OR c.track = sqlc.narg(track))
          AND (sqlc.narg(class_id) IS NULL OR c.id = sqlc.narg(class_id))
    )
    OR (
        sqlc.arg(include_unassigned) = 1
        AND NOT EXISTS (
            SELECT 1 FROM enrollment e2
            WHERE e2.student_id = s.id AND e2.school_year_id = sqlc.arg(school_year_id)
        )
    )
  )
ORDER BY s.created_at, s.id;
