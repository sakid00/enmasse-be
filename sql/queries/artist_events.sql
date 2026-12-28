-- name: ListArtistEventsByArtistIDs :many
SELECT ae.artist_id, el.id AS event_list_id, el.name
FROM artist_events ae
JOIN event_list el ON el.id = ae.event_list_id AND NOT el.deleted
WHERE NOT ae.deleted
  AND ae.artist_id = ANY(sqlc.arg('artist_ids')::uuid[])
ORDER BY el.name ASC;

-- name: SoftDeleteArtistEvents :exec
UPDATE artist_events
SET deleted = TRUE
WHERE artist_id = $1 AND NOT deleted;

-- name: CreateArtistEvent :one
INSERT INTO artist_events (artist_id, event_list_id)
VALUES ($1, $2)
RETURNING id, artist_id, event_list_id, deleted, created_at;

-- name: CountLiveEventListIDs :one
SELECT count(*)::bigint
FROM event_list
WHERE NOT deleted
  AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: GetLiveArtistEvent :one
SELECT * FROM artist_events
WHERE artist_id = $1 AND event_list_id = $2 AND NOT deleted;
