-- name: ListFeatureFlags :many
SELECT key, enabled, roll_percentage, description, version, created_at, updated_at
FROM feature_flags
ORDER BY key;

-- name: GetFeatureFlag :one
SELECT key, enabled, roll_percentage, description, version, created_at, updated_at
FROM feature_flags
WHERE key = $1;
