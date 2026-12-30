-- name: CreateConsultation :exec
INSERT INTO consultation (id, school_id, school_year_id, initiative_id, user_id, operation, reason,
    note_enc, outcome, credential_count, occurred_at, denial_cause, device)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: CountDeniedSince :one
SELECT COUNT(*) FROM consultation WHERE user_id = ? AND outcome = 'denied' AND occurred_at >= ?;

-- name: CreateConsultationCredential :exec
INSERT INTO consultation_credential (consultation_id, credential_hmac) VALUES (?, ?);
