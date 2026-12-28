-- +goose Up
CREATE TABLE warehouse_consent_requests (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    place_id    UUID NOT NULL REFERENCES warehouse_places (id),
    artist_id   UUID NOT NULL REFERENCES artists (id),
    decision    TEXT CHECK (decision IN ('approved', 'declined', 'superseded')),
    decided_at  TIMESTAMPTZ,
    sent_at     TIMESTAMPTZ,
    reserved_at TIMESTAMPTZ,
    delivery_token UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_warehouse_consent_place ON warehouse_consent_requests (place_id, artist_id);
CREATE INDEX idx_warehouse_consent_artist ON warehouse_consent_requests (artist_id);

CREATE TABLE warehouse_consent_offers (
    request_id  UUID NOT NULL REFERENCES warehouse_consent_requests (id),
    product_id  UUID NOT NULL REFERENCES warehouse_products (id),
    quantity    INTEGER NOT NULL,
    list_price  BIGINT NOT NULL,
    sell_price  BIGINT NOT NULL,
    price_mode  TEXT NOT NULL,
    markup_pct  NUMERIC(6,2),
    store_pct   NUMERIC(5,2) NOT NULL,
    enmasse_pct NUMERIC(5,2) NOT NULL,
    split_mode  TEXT NOT NULL CHECK (split_mode IN ('after_store', 'three_way')),
    PRIMARY KEY (request_id, product_id)
);
CREATE INDEX idx_warehouse_consent_offers_product ON warehouse_consent_offers (product_id);

-- +goose Down
DROP TABLE warehouse_consent_offers;
DROP TABLE warehouse_consent_requests;
