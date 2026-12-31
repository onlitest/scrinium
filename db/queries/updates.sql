-- name: GetUpdateState :one
SELECT * FROM update_state WHERE id = 1;

-- name: SetUpdatesEnabled :exec
UPDATE update_state SET enabled = ?, checked_at = NULL, last_error_at = NULL, feed = NULL WHERE id = 1;

-- name: SaveUpdateFeed :exec
UPDATE update_state SET feed = ?, checked_at = ?, last_error_at = NULL WHERE id = 1 AND enabled = TRUE;

-- name: SetUpdateError :exec
UPDATE update_state SET last_error_at = ? WHERE id = 1 AND enabled = TRUE;
