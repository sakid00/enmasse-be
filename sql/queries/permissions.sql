-- name: CreatePermission :one
INSERT INTO permissions (slug, object, action, description)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetPermissionByID :one
SELECT * FROM permissions
WHERE id = $1 AND NOT deleted;

-- name: GetPermissionBySlug :one
SELECT * FROM permissions
WHERE slug = $1 AND NOT deleted;

-- name: ListPermissions :many
SELECT * FROM permissions
WHERE NOT deleted
ORDER BY object, action, slug
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountPermissions :one
SELECT count(*)::bigint FROM permissions
WHERE NOT deleted;

-- name: UpdatePermission :one
UPDATE permissions
SET description = $2, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeletePermission :one
UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;
