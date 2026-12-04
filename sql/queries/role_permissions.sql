-- name: InsertRolePermission :one
INSERT INTO role_permissions (role_id, permission_id)
VALUES ($1, $2)
RETURNING *;

-- name: ListLiveRolePermissions :many
SELECT * FROM role_permissions
WHERE role_id = $1 AND NOT deleted
ORDER BY created_at;

-- name: SoftDeleteRolePermission :one
UPDATE role_permissions
SET deleted = TRUE
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeleteRolePermissionsByRole :exec
UPDATE role_permissions
SET deleted = TRUE
WHERE role_id = $1 AND NOT deleted;

-- name: SoftDeleteRolePermissionsByPermission :exec
UPDATE role_permissions
SET deleted = TRUE
WHERE permission_id = $1 AND NOT deleted;

-- name: GetLiveRolePermission :one
SELECT * FROM role_permissions
WHERE role_id = $1 AND permission_id = $2 AND NOT deleted;
