-- name: ListConsultationsToVerify :many
SELECT c.id, c.school_year_id, c.user_id, c.operation, c.reason, c.outcome, c.denial_cause, c.credential_count, c.device,
       y.status AS year_status
FROM consultation c
JOIN school_year y ON y.id = c.school_year_id
WHERE c.school_id = ?;

-- name: ListConsultationAudits :many
SELECT a.seq, a.school_year_id, a.actor_id, a.action, a.record_hmac, a.after_data
FROM audit_log a
WHERE a.entity = 'consultation' AND a.school_id = ?;

-- name: CreateIntegrityReport :exec
INSERT INTO integrity_report (id, school_id, occurred_at, actor_id, data, signature) VALUES (?, ?, ?, ?, ?, ?);

-- name: ListIntegrityReports :many
SELECT * FROM integrity_report WHERE school_id = ? ORDER BY occurred_at DESC, rowid DESC;

-- name: GetIntegrityReport :one
SELECT * FROM integrity_report WHERE id = ? AND school_id = ?;
