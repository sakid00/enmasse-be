-- name: CreateEventArtistFeedback :one
INSERT INTO event_artist_feedback (event_list_id, artist_id, note, fields)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListArtistEventFeedback :many
SELECT * FROM event_artist_feedback
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted
ORDER BY created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountArtistEventFeedback :one
SELECT count(*)::bigint
FROM event_artist_feedback
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: GetArtistEventFeedback :one
SELECT * FROM event_artist_feedback
WHERE id = $1 AND NOT deleted;

-- name: ResolveArtistEventFeedback :one
UPDATE event_artist_feedback
SET resolved = TRUE, updated_at = NOW()
WHERE id = $1 AND event_list_id = $2 AND artist_id = $3 AND NOT deleted
RETURNING *;
