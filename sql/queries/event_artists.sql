-- name: CreateEventArtist :one
INSERT INTO event_artists (event_list_id, artist_id, source, open_call_id, confirmed_at)
VALUES ($1, $2, $3, $4, NOW())
RETURNING *;

-- name: ListEventArtists :many
SELECT
    ea.*,
    a.first_name,
    a.last_name,
    a.artist_name,
    a.city,
    a.nationality,
    u.email
FROM event_artists ea
JOIN artists a ON a.id = ea.artist_id
JOIN users u ON u.id = a.user_id
WHERE ea.event_list_id = $1 AND NOT ea.deleted
ORDER BY a.artist_name ASC, a.first_name ASC, u.email ASC;

-- name: GetLiveEventArtist :one
SELECT * FROM event_artists
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: CountLiveEventArtistsByArtist :one
SELECT count(*)::bigint
FROM event_artists
WHERE artist_id = $1 AND NOT deleted;

-- name: CountLiveEventArtistsByEvent :one
SELECT count(*)::bigint
FROM event_artists
WHERE event_list_id = $1 AND NOT deleted;

-- name: ListLiveEventArtistsByArtist :many
SELECT
    ea.*,
    el.name,
    el.status,
    COALESCE(d.primary_color, '') AS primary_color
FROM event_artists ea
JOIN event_list el ON el.id = ea.event_list_id AND NOT el.deleted
LEFT JOIN event_details d ON d.event_list_id = el.id AND NOT d.deleted
WHERE ea.artist_id = $1 AND NOT ea.deleted
ORDER BY el.name ASC;

-- name: SoftDeleteEventArtists :exec
UPDATE event_artists
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted;
