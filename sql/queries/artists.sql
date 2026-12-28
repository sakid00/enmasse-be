-- name: CreateArtist :one
INSERT INTO artists (
    user_id,
    first_name,
    last_name,
    artist_name,
    photo_url,
    address,
    website_url,
    instagram_handle,
    twitter_handle,
    whatsapp,
    imported_artist_id,
    imported_portal_user_id,
    bio,
    nationality
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14
)
RETURNING *;

-- name: GetArtistByUserID :one
SELECT * FROM artists WHERE user_id = $1;

-- name: GetArtistByID :one
SELECT * FROM artists WHERE id = $1;

-- name: ListArtistsWithUsers :many
SELECT
    a.*,
    u.email,
    u.handle
FROM artists a
JOIN users u ON u.id = a.user_id
ORDER BY a.created_at DESC
LIMIT sqlc.arg('page_limit') OFFSET sqlc.arg('page_offset');

-- name: CountArtists :one
SELECT count(*)::bigint
FROM artists a
JOIN users u ON u.id = a.user_id;

-- name: CountArtistsByIDs :one
SELECT count(*)::bigint
FROM artists
WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: ListArtistsByIDs :many
SELECT
    a.id,
    a.first_name,
    a.last_name,
    a.artist_name,
    a.city,
    a.nationality,
    a.photo_url,
    u.email
FROM artists a
JOIN users u ON u.id = a.user_id
WHERE a.id = ANY(sqlc.arg('ids')::uuid[]);

-- name: GetArtistWithUser :one
SELECT
    a.*,
    u.email,
    u.handle
FROM artists a
JOIN users u ON u.id = a.user_id
WHERE a.id = $1;

-- name: UpdateArtistParticipatedEvents :one
UPDATE artists
SET participated_events = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateArtistProfile :one
UPDATE artists
SET
    first_name = $2,
    last_name = $3,
    artist_name = $4,
    photo_url = $5,
    address = $6,
    website_url = $7,
    instagram_handle = $8,
    twitter_handle = $9,
    whatsapp = $10,
    bio = $11,
    province = $12,
    province_code = $13,
    city = $14,
    city_code = $15,
    district = $16,
    district_code = $17,
    updated_at = NOW()
WHERE user_id = $1
RETURNING *;

-- name: UpdateArtistOnboardingProfile :one
UPDATE artists
SET
    first_name = $2,
    last_name = $3,
    artist_name = $4,
    address = $5,
    website_url = $6,
    instagram_handle = $7,
    twitter_handle = $8,
    whatsapp = $9,
    bio = $10,
    nationality = $11,
    province = $12,
    province_code = $13,
    city = $14,
    city_code = $15,
    district = $16,
    district_code = $17,
    passport_number = $18,
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateArtistPhotoURL :one
UPDATE artists
SET photo_url = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: UpdateArtistPassportPhotoURL :one
UPDATE artists
SET passport_photo_url = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;
