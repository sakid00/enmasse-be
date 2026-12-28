-- name: ListEventStockItems :many
SELECT * FROM event_stock_items
WHERE event_list_id = $1 AND artist_id = $2 AND NOT deleted
ORDER BY created_at ASC;

-- name: ListLiveStockSKUs :many
SELECT artist_id, sku FROM event_stock_items
WHERE NOT deleted AND sku <> '';

-- name: EventStockOverview :one
SELECT
    count(*)::bigint AS product_count,
    coalesce(sum(quantity), 0)::bigint AS total_quantity,
    coalesce(sum(quantity::bigint * price::bigint), 0)::bigint AS declared_gmv,
    count(DISTINCT artist_id)::bigint AS artists_with_stock
FROM event_stock_items
WHERE event_list_id = $1 AND NOT deleted;

-- name: GetEventStockItem :one
SELECT * FROM event_stock_items
WHERE id = $1 AND NOT deleted;

-- name: CreateEventStockItem :one
INSERT INTO event_stock_items (
    event_list_id,
    artist_id,
    category,
    sub_category,
    item_name,
    variant,
    quantity,
    price,
    sku,
    photo_url,
    description
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: UpdateEventStockItem :one
UPDATE event_stock_items
SET
    category = $2,
    sub_category = $3,
    item_name = $4,
    variant = $5,
    quantity = $6,
    price = $7,
    sku = $8,
    description = $9,
    updated_at = NOW()
WHERE id = $1 AND NOT deleted
RETURNING *;

-- name: UpdateEventStockFamilyMedia :exec
UPDATE event_stock_items
SET
    photo_url = sqlc.arg('photo_url'),
    description = sqlc.arg('description'),
    updated_at = NOW()
WHERE event_list_id = sqlc.arg('event_list_id')
  AND artist_id = sqlc.arg('artist_id')
  AND lower(category) = lower(sqlc.arg('category')::text)
  AND lower(sub_category) = lower(sqlc.arg('sub_category')::text)
  AND lower(item_name) = lower(sqlc.arg('item_name')::text)
  AND NOT deleted;

-- name: SoftDeleteEventStockItem :exec
UPDATE event_stock_items
SET deleted = TRUE, updated_at = NOW()
WHERE id = $1 AND NOT deleted;
