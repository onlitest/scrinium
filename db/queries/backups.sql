-- name: GetBackupState :one
SELECT * FROM backup_state WHERE id = 1;

-- name: SetBackupFolder :exec
UPDATE backup_state SET folder = ? WHERE id = 1;

-- name: SetBackupDone :exec
UPDATE backup_state SET last_file_name = ?, last_created_at = ?, last_size = ?,
    last_error_code = NULL, last_error_at = NULL
WHERE id = 1;

-- name: SetBackupError :exec
UPDATE backup_state SET last_error_code = ?, last_error_at = ? WHERE id = 1;

-- name: ResetBackupState :exec
UPDATE backup_state SET folder = NULL, last_file_name = NULL, last_created_at = NULL, last_size = NULL,
    last_error_code = NULL, last_error_at = NULL
WHERE id = 1;

-- name: GetOnlySchool :one
-- The school of this installation (one per installation in phase 1).
SELECT * FROM school ORDER BY created_at, id LIMIT 1;
