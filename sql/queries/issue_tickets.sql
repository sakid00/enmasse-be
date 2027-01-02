-- name: CreateIssueTicket :one
INSERT INTO issue_tickets (
    event_list_id, artist_id, subject, body, status, owner_role, created_by
) VALUES ($1, $2, $3, $4, 'in_progress', 'artist_manager', $5)
RETURNING *;

-- name: GetIssueTicket :one
SELECT * FROM issue_tickets
WHERE id = $1 AND NOT deleted;

-- name: ListArtistIssueTickets :many
SELECT * FROM issue_tickets
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted
ORDER BY created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountArtistIssueTickets :one
SELECT count(*)::bigint
FROM issue_tickets
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted;

-- name: ListIssueTicketsAll :many
SELECT
    t.*,
    el.name AS event_name,
    a.artist_name,
    a.first_name,
    a.last_name,
    u.email
FROM issue_tickets t
JOIN event_list el ON el.id = t.event_list_id AND NOT el.deleted
JOIN artists a ON a.id = t.artist_id
JOIN users u ON u.id = a.user_id
WHERE NOT t.deleted
ORDER BY t.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountIssueTicketsAll :one
SELECT count(*)::bigint FROM issue_tickets WHERE NOT deleted;

-- name: ListIssueTicketsForStaff :many
SELECT
    t.*,
    el.name AS event_name,
    a.artist_name,
    a.first_name,
    a.last_name,
    u.email
FROM issue_tickets t
JOIN event_list el ON el.id = t.event_list_id AND NOT el.deleted
JOIN artists a ON a.id = t.artist_id
JOIN users u ON u.id = a.user_id
WHERE NOT t.deleted
  AND EXISTS (
      SELECT 1 FROM event_staff es
      WHERE es.event_list_id = t.event_list_id
        AND es.user_internal_id = sqlc.arg('user_internal_id')
        AND NOT es.deleted
        AND (
            es.role = 'artist_manager'
            OR (es.role = 'leader' AND t.owner_role = 'leader')
        )
  )
ORDER BY t.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountIssueTicketsForStaff :one
SELECT count(*)::bigint
FROM issue_tickets t
WHERE NOT t.deleted
  AND EXISTS (
      SELECT 1 FROM event_staff es
      WHERE es.event_list_id = t.event_list_id
        AND es.user_internal_id = sqlc.arg('user_internal_id')
        AND NOT es.deleted
        AND (
            es.role = 'artist_manager'
            OR (es.role = 'leader' AND t.owner_role = 'leader')
        )
  );

-- name: GetIssueTicketDetail :one
SELECT
    t.*,
    el.name AS event_name,
    a.artist_name,
    a.first_name,
    a.last_name,
    u.email
FROM issue_tickets t
JOIN event_list el ON el.id = t.event_list_id AND NOT el.deleted
JOIN artists a ON a.id = t.artist_id
JOIN users u ON u.id = a.user_id
WHERE t.id = $1 AND NOT t.deleted;

-- name: FixIssueTicket :one
UPDATE issue_tickets
SET status = 'fixed', report = $2, updated_at = NOW()
WHERE id = $1 AND NOT deleted AND status = 'in_progress'
RETURNING *;

-- name: EscalateIssueTicket :one
UPDATE issue_tickets
SET owner_role = 'leader', updated_at = NOW()
WHERE id = $1 AND NOT deleted AND status = 'in_progress' AND owner_role = 'artist_manager'
RETURNING *;
