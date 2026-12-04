-- name: InsertUserRole :one
INSERT INTO user_roles (user_internal_id, role_id, assigned_by)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ListLiveUserRoles :many
SELECT * FROM user_roles
WHERE user_internal_id = $1 AND NOT deleted
ORDER BY assigned_at;

-- name: ListLiveRoleSlugsForUserInternal :many
SELECT r.slug
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND NOT r.deleted
WHERE ur.user_internal_id = $1 AND NOT ur.deleted
ORDER BY r.slug;

-- name: ListLivePermissionSlugsForUserInternal :many
SELECT DISTINCT p.slug
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND NOT r.deleted
JOIN role_permissions rp ON rp.role_id = r.id AND NOT rp.deleted
JOIN permissions p ON p.id = rp.permission_id AND NOT p.deleted
WHERE ur.user_internal_id = $1 AND NOT ur.deleted
ORDER BY p.slug;

-- name: UserInternalHasLiveGodAdmin :one
SELECT EXISTS (
    SELECT 1
    FROM user_roles ur
    JOIN roles r ON r.id = ur.role_id
    WHERE ur.user_internal_id = $1
      AND NOT ur.deleted
      AND NOT r.deleted
      AND r.slug = 'god_admin'
)::bool AS has_god_admin;

-- name: CountLiveGodAdminAssignments :one
SELECT count(*)::bigint
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id
WHERE NOT ur.deleted
  AND NOT r.deleted
  AND r.slug = 'god_admin';

-- name: SoftDeleteUserRole :one
UPDATE user_roles
SET deleted = TRUE
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeleteUserRolesByRole :exec
UPDATE user_roles
SET deleted = TRUE
WHERE role_id = $1 AND NOT deleted;

-- name: GetLiveUserRole :one
SELECT * FROM user_roles
WHERE user_internal_id = $1 AND role_id = $2 AND NOT deleted;
