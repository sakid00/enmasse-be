-- name: ListEventStaff :many
SELECT
    es.*,
    ui.first_name,
    ui.last_name,
    u.email
FROM event_staff es
JOIN user_internal ui ON ui.id = es.user_internal_id AND NOT ui.deleted
JOIN users u ON u.id = ui.user_id
WHERE es.event_list_id = $1 AND NOT es.deleted
ORDER BY es.role ASC, ui.first_name ASC, ui.last_name ASC, u.email ASC;

-- name: ListEventStaffRoles :many
SELECT role
FROM event_staff
WHERE event_list_id = $1 AND user_internal_id = $2 AND NOT deleted;

-- name: CountEventStaffByUser :one
SELECT count(*)::bigint
FROM event_staff
WHERE user_internal_id = $1 AND NOT deleted;

-- name: CountEventStaffRole :one
SELECT count(*)::bigint
FROM event_staff
WHERE event_list_id = $1 AND role = $2 AND NOT deleted;

-- name: SoftDeleteEventStaff :exec
UPDATE event_staff
SET deleted = TRUE, updated_at = NOW()
WHERE event_list_id = $1 AND NOT deleted;

-- name: CreateEventStaff :one
INSERT INTO event_staff (event_list_id, user_internal_id, role)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListAssignedEventGroups :many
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
  AND EXISTS (
      SELECT 1 FROM event_staff es
      WHERE es.event_list_id = l.id
        AND es.user_internal_id = $1
        AND NOT es.deleted
  )
ORDER BY l.name ASC;

-- name: ListEventStaffRolesByUser :many
SELECT event_list_id, role
FROM event_staff
WHERE user_internal_id = $1 AND NOT deleted;
