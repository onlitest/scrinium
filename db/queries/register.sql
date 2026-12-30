-- Lists of the register (docs/specs/fetta-7.md, 3.2). Every filter is
-- optional; the upper bound of the period is excluded.

-- A new password was once recorded as a read: only its reason, never used by a
-- lookup, tells it apart. Stored rows are not changed (docs/04-modello-dati.md).

-- name: ListConsultations :many
SELECT c.id, c.occurred_at,
       CAST(CASE WHEN c.operation = 'read' AND c.reason = 'credential_delivery' THEN 'password' ELSE c.operation END AS TEXT) AS operation,
       c.reason, c.outcome, c.denial_cause, c.credential_count, c.device, c.note_enc,
       u.id AS user_id, u.first_name, u.last_name, u.role,
       c.initiative_id, i.name AS initiative_name
FROM consultation c
JOIN app_user u ON u.id = c.user_id
LEFT JOIN initiative i ON i.id = c.initiative_id
WHERE c.school_id = sqlc.arg('school_id') AND c.school_year_id = sqlc.arg('school_year_id')
  AND (sqlc.narg('user_id') IS NULL OR c.user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('initiative_id') IS NULL OR c.initiative_id = sqlc.narg('initiative_id'))
  AND (sqlc.narg('operation') IS NULL OR CASE WHEN c.operation = 'read' AND c.reason = 'credential_delivery' THEN 'password' ELSE c.operation END = sqlc.narg('operation'))
  AND (sqlc.narg('outcome') IS NULL OR c.outcome = sqlc.narg('outcome'))
  AND (sqlc.narg('reason') IS NULL OR c.reason = sqlc.narg('reason'))
  AND (sqlc.narg('since') IS NULL OR c.occurred_at >= sqlc.narg('since'))
  AND (sqlc.narg('before') IS NULL OR c.occurred_at < sqlc.narg('before'))
ORDER BY c.occurred_at DESC, c.rowid DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountConsultations :one
SELECT COUNT(*) FROM consultation c
WHERE c.school_id = sqlc.arg('school_id') AND c.school_year_id = sqlc.arg('school_year_id')
  AND (sqlc.narg('user_id') IS NULL OR c.user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('initiative_id') IS NULL OR c.initiative_id = sqlc.narg('initiative_id'))
  AND (sqlc.narg('operation') IS NULL OR CASE WHEN c.operation = 'read' AND c.reason = 'credential_delivery' THEN 'password' ELSE c.operation END = sqlc.narg('operation'))
  AND (sqlc.narg('outcome') IS NULL OR c.outcome = sqlc.narg('outcome'))
  AND (sqlc.narg('reason') IS NULL OR c.reason = sqlc.narg('reason'))
  AND (sqlc.narg('since') IS NULL OR c.occurred_at >= sqlc.narg('since'))
  AND (sqlc.narg('before') IS NULL OR c.occurred_at < sqlc.narg('before'));

-- name: ListAuditRegister :many
SELECT a.seq, a.occurred_at, a.actor_id, a.actor_role, a.entity, a.action, a.school_year_id, a.before_data, a.after_data,
       u.first_name, u.last_name, y.status AS year_status
FROM audit_log a
LEFT JOIN app_user u ON u.id = a.actor_id
LEFT JOIN school_year y ON y.id = a.school_year_id
WHERE (a.school_id = sqlc.arg('school_id') OR a.school_id IS NULL)
  AND (sqlc.narg('school_year_id') IS NULL OR a.school_year_id = sqlc.narg('school_year_id'))
  AND (sqlc.narg('user_id') IS NULL OR a.actor_id = sqlc.narg('user_id'))
  AND (sqlc.narg('entity') IS NULL OR a.entity = sqlc.narg('entity'))
  AND (sqlc.narg('since') IS NULL OR a.occurred_at >= sqlc.narg('since'))
  AND (sqlc.narg('before') IS NULL OR a.occurred_at < sqlc.narg('before'))
ORDER BY a.seq DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAuditRegister :one
SELECT COUNT(*) FROM audit_log a
WHERE (a.school_id = sqlc.arg('school_id') OR a.school_id IS NULL)
  AND (sqlc.narg('school_year_id') IS NULL OR a.school_year_id = sqlc.narg('school_year_id'))
  AND (sqlc.narg('user_id') IS NULL OR a.actor_id = sqlc.narg('user_id'))
  AND (sqlc.narg('entity') IS NULL OR a.entity = sqlc.narg('entity'))
  AND (sqlc.narg('since') IS NULL OR a.occurred_at >= sqlc.narg('since'))
  AND (sqlc.narg('before') IS NULL OR a.occurred_at < sqlc.narg('before'));
