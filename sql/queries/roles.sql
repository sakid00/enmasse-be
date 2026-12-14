-- name: CreateRole :one
INSERT INTO roles (slug, name, description, is_system)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetRoleByID :one
SELECT * FROM roles
WHERE id = $1 AND NOT deleted;

-- name: GetRoleBySlug :one
SELECT * FROM roles
WHERE slug = $1 AND NOT deleted;

-- name: ListRoles :many
SELECT * FROM roles
WHERE NOT deleted
ORDER BY slug
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountRoles :one
SELECT count(*)::bigint FROM roles
WHERE NOT deleted;

-- name: UpdateRole :one
UPDATE roles
SET name = $2, description = $3, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeleteRole :one
UPDATE roles
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted AND is_system = FALSE
RETURNING *;
