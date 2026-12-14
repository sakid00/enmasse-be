-- name: CreateUserInternal :one
INSERT INTO user_internal (
    user_id, first_name, last_name, address, province, city, district, whatsapp_number, active
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: GetUserInternalByID :one
SELECT * FROM user_internal
WHERE id = $1 AND NOT deleted;

-- name: GetUserInternalByUserID :one
SELECT * FROM user_internal
WHERE user_id = $1 AND NOT deleted;

-- name: ListUserInternal :many
SELECT * FROM user_internal
WHERE NOT deleted
ORDER BY created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountUserInternal :one
SELECT count(*)::bigint FROM user_internal
WHERE NOT deleted;

-- name: UpdateUserInternal :one
UPDATE user_internal
SET
    first_name = $2,
    last_name = $3,
    address = $4,
    province = $5,
    city = $6,
    district = $7,
    whatsapp_number = $8,
    active = $9,
    updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SetUserInternalActive :one
UPDATE user_internal
SET active = $2, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: SoftDeleteUserInternal :one
UPDATE user_internal
SET deleted = TRUE, active = FALSE, updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;
