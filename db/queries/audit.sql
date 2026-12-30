-- name: LastAuditEntry :one
SELECT seq, hash FROM audit_log ORDER BY seq DESC LIMIT 1;

-- name: InsertAuditEntry :exec
INSERT INTO audit_log (
    seq, school_id, occurred_at, actor_id, actor_role, entity, action,
    school_year_id, record_hmac, before_data, after_data, prev_hash, hash, signature
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListAuditEntries :many
SELECT seq, school_id, occurred_at, actor_id, actor_role, entity, action,
       school_year_id, record_hmac, before_data, after_data, prev_hash, hash, signature
FROM audit_log
WHERE seq > ?
ORDER BY seq
LIMIT ?;

-- name: GetSchoolYearStatus :one
SELECT status FROM school_year WHERE id = ?;

-- name: CountClosedSchoolYears :one
SELECT COUNT(*) FROM school_year WHERE school_id = ? AND status <> 'open';

-- name: LatestOpenSchoolYearID :one
SELECT id FROM school_year
WHERE school_id = ? AND status = 'open'
ORDER BY starts_on DESC
LIMIT 1;
