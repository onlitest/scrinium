-- name: CreateSchoolYear :exec
INSERT INTO school_year (id, school_id, label, starts_on, ends_on, status,
    recovery_public_key, recovery_check_hash, recovery_verified,
    wrapped_year_key_recovery, wrapped_registry_key_recovery, created_at)
VALUES (?, ?, ?, ?, ?, 'open', ?, ?, FALSE, ?, ?, ?);

-- name: GetSchoolYear :one
SELECT * FROM school_year WHERE id = ? AND school_id = ?;

-- name: ListSchoolYears :many
SELECT * FROM school_year WHERE school_id = ? ORDER BY starts_on DESC;

-- name: ListOpenSchoolYears :many
SELECT * FROM school_year WHERE school_id = ? AND status = 'open' ORDER BY starts_on DESC;

-- name: CountSchoolYearLabel :one
SELECT COUNT(*) FROM school_year WHERE school_id = ? AND label = ?;

-- name: SetRecoveryVerified :exec
UPDATE school_year SET recovery_verified = TRUE WHERE id = ?;

-- name: CreateUserYearKey :exec
INSERT INTO user_year_key (school_year_id, user_id, school_id, wrapped_key) VALUES (?, ?, ?, ?);

-- name: ListUserYearKeys :many
SELECT k.school_year_id, k.wrapped_key
FROM user_year_key k
JOIN school_year y ON y.id = k.school_year_id
WHERE k.user_id = ?
ORDER BY y.starts_on;

-- name: CountSchoolRegistryKeys :one
SELECT COUNT(*) FROM user_registry_key WHERE school_id = ?;

-- name: CreateUserRegistryKey :exec
INSERT INTO user_registry_key (user_id, school_id, wrapped_key) VALUES (?, ?, ?);

-- name: GetUserRegistryKey :one
SELECT wrapped_key FROM user_registry_key WHERE user_id = ?;

-- name: PutUserYearKey :exec
INSERT INTO user_year_key (school_year_id, user_id, school_id, wrapped_key) VALUES (?, ?, ?, ?)
ON CONFLICT (school_year_id, user_id) DO UPDATE SET wrapped_key = excluded.wrapped_key;

-- name: PutUserRegistryKey :exec
INSERT INTO user_registry_key (user_id, school_id, wrapped_key) VALUES (?, ?, ?)
ON CONFLICT (user_id) DO UPDATE SET wrapped_key = excluded.wrapped_key;

-- name: CountUserYearKey :one
SELECT COUNT(*) FROM user_year_key WHERE school_year_id = ? AND user_id = ?;

-- name: ListRegistryKeyHolders :many
SELECT user_id FROM user_registry_key WHERE school_id = ?;

-- name: ListYearKeyHolders :many
SELECT k.user_id, k.school_year_id
FROM user_year_key k
JOIN school_year y ON y.id = k.school_year_id
WHERE k.school_id = ?
ORDER BY y.starts_on, y.id;

-- name: DeleteUserYearKeys :exec
DELETE FROM user_year_key WHERE user_id = ?;

-- name: DeleteUserRegistryKey :exec
DELETE FROM user_registry_key WHERE user_id = ?;

-- name: CountSoleRegistryKey :one
-- 1 when the user holds the registry key and no other active or locked
-- principal of the school does (a teacher cannot hand keys to anyone).
SELECT COUNT(*) FROM user_registry_key k
WHERE k.user_id = ? AND NOT EXISTS (
    SELECT 1 FROM user_registry_key o JOIN app_user u ON u.id = o.user_id
    WHERE o.school_id = k.school_id AND o.user_id <> k.user_id AND u.role = 'principal'
      AND u.status IN ('active', 'locked')
);

-- name: CountSoleYearKeys :one
-- Open years whose key no other active or locked principal holds.
SELECT COUNT(*) FROM user_year_key k
JOIN school_year y ON y.id = k.school_year_id
WHERE k.user_id = ? AND y.status = 'open' AND NOT EXISTS (
    SELECT 1 FROM user_year_key o JOIN app_user u ON u.id = o.user_id
    WHERE o.school_year_id = k.school_year_id AND o.user_id <> k.user_id AND u.role = 'principal'
      AND u.status IN ('active', 'locked')
);
