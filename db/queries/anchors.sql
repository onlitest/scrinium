-- name: GetAnchoringState :one
SELECT * FROM anchoring_state WHERE id = 1;

-- name: SetAnchoringEnabled :exec
UPDATE anchoring_state SET enabled = ? WHERE id = 1;

-- name: SetAnchoringError :exec
UPDATE anchoring_state SET last_error_at = ? WHERE id = 1;

-- name: LastAnchor :one
SELECT * FROM audit_anchor WHERE school_id = ? ORDER BY seq DESC, day DESC LIMIT 1;

-- name: CountAnchorsOfDay :one
SELECT COUNT(*) FROM audit_anchor WHERE school_id = ? AND day = ?;

-- name: CreateAnchor :exec
INSERT INTO audit_anchor (id, school_id, day, seq, row_hash, status, created_at)
VALUES (?, ?, ?, ?, ?, 'queued', ?);

-- name: ListAnchorsByStatus :many
SELECT * FROM audit_anchor WHERE school_id = ? AND status = ? ORDER BY day;

-- name: SubmitAnchor :exec
UPDATE audit_anchor SET status = 'submitted', proof = ?, submitted_at = ? WHERE id = ? AND status = 'queued';

-- name: ConfirmAnchor :exec
UPDATE audit_anchor SET status = 'confirmed', proof = ?, confirmed_at = ?, block_height = ? WHERE id = ? AND status = 'submitted';

-- name: CountAnchorsByStatus :many
SELECT status, COUNT(*) AS anchors FROM audit_anchor WHERE school_id = ? GROUP BY status;

-- name: CountAnchors :one
SELECT COUNT(*) FROM audit_anchor WHERE school_id = ?;

-- name: ListAnchors :many
SELECT * FROM audit_anchor WHERE school_id = ? ORDER BY day DESC LIMIT ? OFFSET ?;

-- name: ListAllAnchors :many
SELECT * FROM audit_anchor WHERE school_id = ? ORDER BY day DESC;

-- name: GetAnchor :one
SELECT * FROM audit_anchor WHERE id = ? AND school_id = ?;

-- name: FirstAnchorFrom :one
SELECT * FROM audit_anchor WHERE school_id = ? AND seq >= ? ORDER BY seq, day LIMIT 1;

-- name: GetAuditHash :one
SELECT hash FROM audit_log WHERE seq = ?;
