-- name: InsertActivityLog :one
INSERT INTO activity_logs (
    user_id, action, object_type, object_id, reason, before_json, after_json, request_id, ip
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: ListActivityLogs :many
SELECT
    a.id,
    a.user_id,
    a.action,
    a.object_type,
    a.object_id,
    a.reason,
    a.before_json,
    a.after_json,
    a.request_id,
    a.ip,
    a.created_at,
    u.email AS actor_email,
    u.role AS account_kind
FROM activity_logs a
LEFT JOIN users u ON u.id = a.user_id
WHERE (sqlc.narg('actor_email')::text IS NULL OR u.email::text ILIKE sqlc.narg('actor_email') ESCAPE '\')
  AND (sqlc.narg('object_type')::text IS NULL OR a.object_type = sqlc.narg('object_type'))
  AND (sqlc.narg('object_id')::uuid IS NULL OR a.object_id = sqlc.narg('object_id'))
  AND (sqlc.narg('account_kind')::text IS NULL OR u.role = sqlc.narg('account_kind'))
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR a.created_at >= sqlc.narg('from_time'))
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR a.created_at <= sqlc.narg('to_time'))
ORDER BY a.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountActivityLogs :one
SELECT count(*)::bigint
FROM activity_logs a
LEFT JOIN users u ON u.id = a.user_id
WHERE (sqlc.narg('actor_email')::text IS NULL OR u.email::text ILIKE sqlc.narg('actor_email') ESCAPE '\')
  AND (sqlc.narg('object_type')::text IS NULL OR a.object_type = sqlc.narg('object_type'))
  AND (sqlc.narg('object_id')::uuid IS NULL OR a.object_id = sqlc.narg('object_id'))
  AND (sqlc.narg('account_kind')::text IS NULL OR u.role = sqlc.narg('account_kind'))
  AND (sqlc.narg('from_time')::timestamptz IS NULL OR a.created_at >= sqlc.narg('from_time'))
  AND (sqlc.narg('to_time')::timestamptz IS NULL OR a.created_at <= sqlc.narg('to_time'));
