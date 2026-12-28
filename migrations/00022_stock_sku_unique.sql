-- +goose Up
CREATE UNIQUE INDEX idx_event_stock_items_sku_live
    ON event_stock_items (sku) WHERE NOT deleted AND sku <> '';

-- +goose Down
DROP INDEX IF EXISTS idx_event_stock_items_sku_live;
