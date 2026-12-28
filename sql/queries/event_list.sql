-- name: ListEventList :many
SELECT
    l.id,
    l.name,
    l.status,
    l.created_at,
    l.updated_at,
    d.id AS detail_id,
    d.phase,
    d.phase_steps
FROM event_list l
LEFT JOIN event_details d ON d.event_list_id = l.id AND NOT d.deleted
WHERE NOT l.deleted
ORDER BY l.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountEventList :one
SELECT count(*)::bigint FROM event_list WHERE NOT deleted;

-- name: GetEventList :one
SELECT id, name, status, created_at, updated_at
FROM event_list
WHERE id = $1 AND NOT deleted;

-- name: ListEventGroups :many
SELECT
    l.id,
    l.name,
    d.uses_open_call,
    d.phase,
    d.icon_png,
    d.phase_steps,
    d.primary_color,
    EXISTS (
        SELECT 1 FROM event_artists ea
        WHERE ea.event_list_id = l.id AND NOT ea.deleted
    ) AS has_artists
FROM event_list l
JOIN event_details d ON d.event_list_id = l.id AND NOT d.deleted
WHERE NOT l.deleted
ORDER BY l.name ASC;

-- name: CreateEventList :one
INSERT INTO event_list (name, status)
VALUES ($1, $2)
RETURNING id, name, status, created_at, updated_at;

-- name: UpdateEventList :one
UPDATE event_list
SET name = $2, status = $3, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING id, name, status, created_at, updated_at;

-- name: SoftDeleteEventList :exec
UPDATE event_list
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted;

-- name: GetEventDetailsByListID :one
SELECT *
FROM event_details
WHERE event_list_id = $1 AND NOT deleted;

-- name: GetEventDetailsByID :one
SELECT * FROM event_details WHERE id = $1 AND NOT deleted;

-- name: CreateEventDetails :one
INSERT INTO event_details (
    event_list_id,
    starts_on,
    ends_on,
    address,
    province,
    province_code,
    city,
    city_code,
    district,
    district_code,
    primary_color,
    enmasse_percent,
    artist_percent,
    uses_open_call,
    phase,
    icon_png,
    phase_steps
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
)
RETURNING *;

-- name: UpdateEventDetails :one
UPDATE event_details
SET
    starts_on = $2,
    ends_on = $3,
    address = $4,
    province = $5,
    province_code = $6,
    city = $7,
    city_code = $8,
    district = $9,
    district_code = $10,
    primary_color = $11,
    enmasse_percent = $12,
    artist_percent = $13,
    uses_open_call = $14,
    phase = $15,
    icon_png = $16,
    phase_steps = $17,
    updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeleteEventDetailsByListID :exec
UPDATE event_details
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted;
