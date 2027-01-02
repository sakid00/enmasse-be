-- name: GetLiveEventArtistReview :one
SELECT * FROM event_artist_reviews
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: ListEventArtistReviews :many
SELECT * FROM event_artist_reviews
WHERE event_list_id = $1 AND NOT deleted;

-- name: ListArtistEventReviews :many
SELECT
    r.*,
    el.name AS event_name
FROM event_artist_reviews r
JOIN event_list el ON el.id = r.event_list_id AND NOT el.deleted
WHERE r.artist_id = $1 AND NOT r.deleted
ORDER BY el.name ASC;

-- name: CreateEventArtistReview :one
INSERT INTO event_artist_reviews (event_list_id, artist_id, status, note, reviewed_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateEventArtistReview :one
UPDATE event_artist_reviews
SET status = $3, note = $4, fields = $5, reviewed_by = $6, updated_at = NOW()
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted
RETURNING *;

-- name: ResetArtistEventReviews :exec
UPDATE event_artist_reviews
SET status = 'pending', note = '', fields = '{}', reviewed_by = NULL, updated_at = NOW()
WHERE artist_id = $1 AND NOT deleted;

-- name: SoftDeleteEventArtistReviews :exec
UPDATE event_artist_reviews
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted;
