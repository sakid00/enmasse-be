-- name: WHLock :exec
SELECT pg_advisory_xact_lock(260028);

-- name: WHLockPlaces :many
SELECT id FROM warehouse_places
WHERE id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: WHLockProducts :many
SELECT id FROM warehouse_products
WHERE id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY id
FOR NO KEY UPDATE;

-- name: WHArtists :many
SELECT a.id,
       COALESCE(NULLIF(btrim(a.artist_name), ''), NULLIF(btrim(a.first_name || ' ' || a.last_name), ''), u.handle::text, 'Unnamed artist')::text AS name,
       u.email::text AS email
FROM artists a
JOIN users u ON u.id = a.user_id
WHERE (sqlc.narg('artist_id')::uuid IS NULL OR a.id = sqlc.narg('artist_id')::uuid)
ORDER BY 2, a.id;

-- name: WHEvents :many
SELECT e.id, e.name, d.starts_on, d.ends_on
FROM event_list e
LEFT JOIN event_details d ON d.event_list_id = e.id AND NOT d.deleted
WHERE NOT e.deleted
  AND (sqlc.narg('event_id')::uuid IS NULL OR e.id = sqlc.narg('event_id')::uuid)
ORDER BY d.starts_on DESC NULLS LAST, e.name, e.id;

-- name: WHPlaces :many
SELECT id, kind, name, event_list_id, starts_on, ends_on,
       (store_pct * 100)::integer AS store_pct,
       (enmasse_pct * 100)::integer AS enmasse_pct,
       split_mode, closed_at, deleted
FROM warehouse_places
ORDER BY starts_on DESC NULLS LAST, name, id;

-- name: WHProducts :many
SELECT p.id, p.artist_id,
       COALESCE(NULLIF(btrim(a.artist_name), ''), NULLIF(btrim(a.first_name || ' ' || a.last_name), ''), u.handle::text, 'Unnamed artist')::text AS artist_name,
       p.sku, p.name, p.list_price
FROM warehouse_products p
JOIN artists a ON a.id = p.artist_id
JOIN users u ON u.id = a.user_id
WHERE NOT p.deleted
  AND (sqlc.narg('artist_id')::uuid IS NULL OR p.artist_id = sqlc.narg('artist_id')::uuid)
  AND (sqlc.narg('product_id')::uuid IS NULL OR p.id = sqlc.narg('product_id')::uuid)
  AND (sqlc.narg('place_id')::uuid IS NULL OR EXISTS (
      SELECT 1 FROM warehouse_place_items l
      WHERE l.product_id = p.id AND l.place_id = sqlc.narg('place_id')::uuid))
ORDER BY lower(p.sku), p.name, p.id;

-- name: WHMoves :many
SELECT m.*
FROM warehouse_moves m
WHERE m.product_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY m.day DESC, m.created_at DESC, m.id;

-- name: WHGetMove :one
SELECT * FROM warehouse_moves WHERE id = $1;

-- name: WHLines :many
SELECT place_id, product_id, quantity, price_mode,
       COALESCE(markup_pct * 100, 0)::integer AS markup_pct,
       list_price, sell_price, manual_price, deleted
FROM warehouse_place_items
WHERE product_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY place_id, product_id;

-- name: WHSales :many
SELECT s.id, s.place_id, s.product_id, s.period, s.quantity, s.gross, s.discount,
       (s.store_pct * 100)::integer AS store_pct,
       (s.enmasse_pct * 100)::integer AS enmasse_pct,
       s.split_mode, s.store_fee, s.enmasse_fee
FROM warehouse_sales s
WHERE s.product_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY s.period DESC, s.place_id, s.product_id, s.id;

-- name: WHLedger :many
SELECT product_id, place_id, day, sum(delta)::bigint AS delta
FROM warehouse_ledger
WHERE product_id = ANY(sqlc.arg('ids')::uuid[])
GROUP BY product_id, place_id, day
ORDER BY product_id, place_id, day;

-- name: WHRequests :many
SELECT r.*
FROM warehouse_consent_requests r
WHERE (sqlc.narg('artist_id')::uuid IS NULL OR r.artist_id = sqlc.narg('artist_id')::uuid)
  AND (sqlc.narg('place_id')::uuid IS NULL OR r.place_id = sqlc.narg('place_id')::uuid)
  AND (sqlc.narg('request_id')::uuid IS NULL OR r.id = sqlc.narg('request_id')::uuid)
ORDER BY r.created_at DESC, r.id DESC;

-- name: WHOffers :many
SELECT o.request_id, o.product_id, o.quantity, o.list_price, o.sell_price, o.price_mode,
       COALESCE(o.markup_pct * 100, 0)::integer AS markup_pct,
       (o.store_pct * 100)::integer AS store_pct,
       (o.enmasse_pct * 100)::integer AS enmasse_pct,
       o.split_mode
FROM warehouse_consent_offers o
WHERE o.request_id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY o.request_id, o.product_id;

-- name: WHStatements :many
SELECT * FROM warehouse_statements
WHERE (sqlc.narg('artist_id')::uuid IS NULL OR artist_id = sqlc.narg('artist_id')::uuid)
  AND (sqlc.narg('statement_id')::uuid IS NULL OR id = sqlc.narg('statement_id')::uuid)
ORDER BY quarter DESC, published_at DESC, id;

-- name: WHCreateProduct :one
INSERT INTO warehouse_products (artist_id, sku, name, list_price)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: WHUpdateProductPrice :exec
UPDATE warehouse_products SET list_price = $2, updated_at = NOW() WHERE id = $1;

-- name: WHCreateMove :exec
INSERT INTO warehouse_moves (id, product_id, kind, place_id, destination_id, quantity, day, note, closing)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: WHCreatePlace :one
INSERT INTO warehouse_places (kind, name, event_list_id, starts_on, ends_on, store_pct, enmasse_pct, split_mode)
VALUES (
    sqlc.arg('kind'), sqlc.arg('name'), sqlc.narg('event_list_id'), sqlc.arg('starts_on'), sqlc.narg('ends_on'),
    sqlc.arg('store_pct')::integer / 100.0, sqlc.arg('enmasse_pct')::integer / 100.0, sqlc.arg('split_mode')
)
RETURNING id;

-- name: WHUpdatePlace :exec
UPDATE warehouse_places
SET name = sqlc.arg('name'),
    event_list_id = sqlc.narg('event_list_id'),
    starts_on = sqlc.arg('starts_on'),
    ends_on = sqlc.narg('ends_on'),
    store_pct = sqlc.arg('store_pct')::integer / 100.0,
    enmasse_pct = sqlc.arg('enmasse_pct')::integer / 100.0,
    split_mode = sqlc.arg('split_mode'),
    updated_at = NOW()
WHERE id = sqlc.arg('id');

-- name: WHDeletePlace :exec
UPDATE warehouse_places SET deleted = TRUE, updated_at = NOW() WHERE id = $1;

-- name: WHDeletePlaceLines :exec
UPDATE warehouse_place_items SET deleted = TRUE, updated_at = NOW() WHERE place_id = $1;

-- name: WHClosePlace :exec
UPDATE warehouse_places
SET closed_at = clock_timestamp(), closed_by = $2, updated_at = NOW()
WHERE id = $1;

-- name: WHSaveLine :exec
INSERT INTO warehouse_place_items (place_id, product_id, quantity, price_mode, markup_pct, list_price, sell_price, manual_price, deleted)
VALUES (
    sqlc.arg('place_id'), sqlc.arg('product_id'), sqlc.arg('quantity'), sqlc.arg('price_mode'),
    sqlc.narg('markup_pct')::integer / 100.0,
    sqlc.arg('list_price'), sqlc.arg('sell_price'), sqlc.arg('manual_price'), sqlc.arg('deleted')
)
ON CONFLICT (place_id, product_id) DO UPDATE
SET quantity = EXCLUDED.quantity,
    price_mode = EXCLUDED.price_mode,
    markup_pct = EXCLUDED.markup_pct,
    list_price = EXCLUDED.list_price,
    sell_price = EXCLUDED.sell_price,
    manual_price = EXCLUDED.manual_price,
    deleted = EXCLUDED.deleted,
    updated_at = NOW();

-- name: WHSaveSale :exec
INSERT INTO warehouse_sales (place_id, product_id, period, quantity, gross, discount, store_pct, enmasse_pct, split_mode, store_fee, enmasse_fee)
VALUES (
    sqlc.arg('place_id'), sqlc.arg('product_id'), sqlc.arg('period'), sqlc.arg('quantity'),
    sqlc.arg('gross'), sqlc.arg('discount'),
    sqlc.arg('store_pct')::integer / 100.0, sqlc.arg('enmasse_pct')::integer / 100.0,
    sqlc.arg('split_mode'), sqlc.arg('store_fee'), sqlc.arg('enmasse_fee')
)
ON CONFLICT (place_id, product_id, period) DO UPDATE
SET quantity = EXCLUDED.quantity,
    gross = EXCLUDED.gross,
    discount = EXCLUDED.discount,
    store_pct = EXCLUDED.store_pct,
    enmasse_pct = EXCLUDED.enmasse_pct,
    split_mode = EXCLUDED.split_mode,
    store_fee = EXCLUDED.store_fee,
    enmasse_fee = EXCLUDED.enmasse_fee,
    updated_at = NOW();

-- name: WHMoveEventSales :exec
UPDATE warehouse_sales SET period = sqlc.arg('new_period'), updated_at = NOW()
WHERE place_id = sqlc.arg('place_id');

-- name: WHCreateRequest :one
INSERT INTO warehouse_consent_requests (place_id, artist_id)
VALUES ($1, $2)
RETURNING id;

-- name: WHCreateOffer :exec
INSERT INTO warehouse_consent_offers (request_id, product_id, quantity, list_price, sell_price, price_mode, markup_pct, store_pct, enmasse_pct, split_mode)
VALUES (
    sqlc.arg('request_id'), sqlc.arg('product_id'), sqlc.arg('quantity'), sqlc.arg('list_price'),
    sqlc.arg('sell_price'), sqlc.arg('price_mode'), sqlc.narg('markup_pct')::integer / 100.0,
    sqlc.arg('store_pct')::integer / 100.0, sqlc.arg('enmasse_pct')::integer / 100.0, sqlc.arg('split_mode')
);

-- name: WHDecideRequest :exec
UPDATE warehouse_consent_requests
SET decision = sqlc.arg('decision'), decided_at = clock_timestamp(), updated_at = NOW()
WHERE id = sqlc.arg('id');

-- name: WHSupersedePlaceRequests :exec
UPDATE warehouse_consent_requests
SET decision = 'superseded', decided_at = clock_timestamp(), updated_at = NOW()
WHERE place_id = $1 AND decision IS NULL
  AND (sent_at IS NULL OR sent_at + INTERVAL '168 hours' > clock_timestamp());

-- name: WHReserveDelivery :exec
UPDATE warehouse_consent_requests
SET reserved_at = clock_timestamp(), delivery_token = $2, updated_at = NOW()
WHERE id = $1;

-- name: WHFinishDelivery :exec
UPDATE warehouse_consent_requests
SET reserved_at = NULL,
    delivery_token = NULL,
    sent_at = CASE WHEN sqlc.arg('success')::boolean THEN clock_timestamp() ELSE sent_at END,
    updated_at = NOW()
WHERE id = sqlc.arg('id') AND delivery_token = sqlc.arg('token')::uuid;

-- name: WHCreateStatement :one
INSERT INTO warehouse_statements (artist_id, quarter, total, lines, published_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING id;

-- name: WHAcknowledgeStatement :exec
UPDATE warehouse_statements
SET acknowledged_at = clock_timestamp(), acknowledged_by = $2
WHERE id = $1;

-- name: WHPayStatement :exec
UPDATE warehouse_statements
SET paid_at = clock_timestamp(), reference = $2
WHERE id = $1;
