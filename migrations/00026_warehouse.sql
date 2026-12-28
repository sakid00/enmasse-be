-- +goose Up
CREATE TABLE warehouse_places (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind          TEXT NOT NULL CHECK (kind IN ('warehouse', 'event', 'store')),
    name          TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    event_list_id UUID REFERENCES event_list (id),
    starts_on     DATE,
    ends_on       DATE,
    store_pct     NUMERIC(5,2) NOT NULL CHECK (store_pct BETWEEN 0 AND 100),
    enmasse_pct   NUMERIC(5,2) NOT NULL CHECK (enmasse_pct BETWEEN 0 AND 100),
    split_mode    TEXT NOT NULL CHECK (split_mode IN ('after_store', 'three_way')),
    closed_at     TIMESTAMPTZ,
    closed_by     UUID REFERENCES users (id),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (split_mode <> 'three_way' OR store_pct + enmasse_pct <= 100),
    CHECK ((kind = 'warehouse') = (starts_on IS NULL)),
    CHECK ((kind = 'event') = (ends_on IS NOT NULL)),
    CHECK (ends_on >= starts_on),
    CHECK (event_list_id IS NULL OR kind = 'event')
);
CREATE UNIQUE INDEX idx_warehouse_places_name ON warehouse_places (lower(name)) WHERE NOT deleted;
CREATE UNIQUE INDEX idx_warehouse_places_single ON warehouse_places (kind) WHERE kind = 'warehouse';

INSERT INTO warehouse_places (id, kind, name, store_pct, enmasse_pct, split_mode)
VALUES ('00000000-0000-4000-8000-000000000026', 'warehouse', 'Warehouse', 0, 0, 'after_store');

CREATE TABLE warehouse_products (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id  UUID NOT NULL REFERENCES artists (id),
    sku        TEXT NOT NULL CHECK (char_length(sku) BETWEEN 1 AND 80),
    name       TEXT NOT NULL CHECK (char_length(name) BETWEEN 1 AND 160),
    list_price BIGINT NOT NULL CHECK (list_price BETWEEN 0 AND 999999999999),
    deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX idx_warehouse_products_sku ON warehouse_products (artist_id, lower(sku)) WHERE NOT deleted;

CREATE TABLE warehouse_moves (
    id             UUID PRIMARY KEY,
    product_id     UUID NOT NULL REFERENCES warehouse_products (id),
    kind           TEXT NOT NULL CHECK (kind IN ('intake', 'transfer', 'return', 'damage')),
    place_id       UUID NOT NULL REFERENCES warehouse_places (id),
    destination_id UUID REFERENCES warehouse_places (id),
    quantity       INTEGER NOT NULL CHECK (quantity > 0),
    day            DATE NOT NULL,
    note           TEXT NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    closing        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((kind = 'transfer') = (destination_id IS NOT NULL)),
    CHECK (destination_id IS NULL OR destination_id <> place_id)
);
CREATE INDEX idx_warehouse_moves_product ON warehouse_moves (product_id, day);
CREATE INDEX idx_warehouse_moves_place ON warehouse_moves (place_id);
CREATE INDEX idx_warehouse_moves_destination ON warehouse_moves (destination_id);

CREATE TABLE warehouse_place_items (
    place_id     UUID NOT NULL REFERENCES warehouse_places (id),
    product_id   UUID NOT NULL REFERENCES warehouse_products (id),
    quantity     INTEGER NOT NULL CHECK (quantity >= 0),
    price_mode   TEXT NOT NULL CHECK (price_mode IN ('list', 'gross_up', 'markup')),
    markup_pct   NUMERIC(6,2) CHECK (markup_pct > 0 AND markup_pct <= 1000),
    list_price   BIGINT NOT NULL,
    sell_price   BIGINT NOT NULL CHECK (sell_price BETWEEN 0 AND 999999999999),
    manual_price BOOLEAN NOT NULL DEFAULT FALSE,
    deleted      BOOLEAN NOT NULL DEFAULT FALSE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (place_id, product_id),
    CHECK ((price_mode = 'markup') = (markup_pct IS NOT NULL))
);
CREATE INDEX idx_warehouse_place_items_product ON warehouse_place_items (product_id);

CREATE TABLE warehouse_sales (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    place_id    UUID NOT NULL REFERENCES warehouse_places (id),
    product_id  UUID NOT NULL REFERENCES warehouse_products (id),
    period      DATE NOT NULL,
    quantity    INTEGER NOT NULL CHECK (quantity >= 0),
    gross       BIGINT NOT NULL CHECK (gross BETWEEN 0 AND 999999999999),
    discount    BIGINT NOT NULL CHECK (discount BETWEEN 0 AND gross),
    store_pct   NUMERIC(5,2) NOT NULL,
    enmasse_pct NUMERIC(5,2) NOT NULL,
    split_mode  TEXT NOT NULL CHECK (split_mode IN ('after_store', 'three_way')),
    store_fee   BIGINT NOT NULL CHECK (store_fee >= 0),
    enmasse_fee BIGINT NOT NULL CHECK (enmasse_fee >= 0),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (place_id, product_id, period),
    CHECK (quantity > 0 OR gross = 0),
    CHECK (store_fee + enmasse_fee <= gross - discount)
);
CREATE INDEX idx_warehouse_sales_product ON warehouse_sales (product_id, period);

CREATE VIEW warehouse_ledger AS
SELECT m.product_id, m.place_id, m.day,
       (CASE WHEN m.kind = 'intake' THEN m.quantity ELSE -m.quantity END)::bigint AS delta
FROM warehouse_moves m
UNION ALL
SELECT m.product_id, m.destination_id, m.day, m.quantity::bigint
FROM warehouse_moves m
WHERE m.kind = 'transfer'
UNION ALL
SELECT s.product_id, s.place_id,
       CASE WHEN p.kind = 'event' THEN
           GREATEST(p.ends_on, (SELECT max(m.day) FROM warehouse_moves m
                                WHERE m.product_id = s.product_id AND m.kind = 'transfer'
                                  AND m.destination_id = s.place_id))
       ELSE
           LEAST((s.period + INTERVAL '1 month - 1 day')::date,
                 (p.closed_at AT TIME ZONE 'Asia/Jakarta')::date)
       END,
       (-s.quantity)::bigint
FROM warehouse_sales s
JOIN warehouse_places p ON p.id = s.place_id;

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('warehouse.view', 'warehouse', 'view', 'View warehouse products and consignment'),
    ('warehouse.create', 'warehouse', 'create', 'Create warehouse products, events, and stores'),
    ('warehouse.update', 'warehouse', 'update', 'Record warehouse stock, consignment, and sales'),
    ('warehouse.delete', 'warehouse', 'delete', 'Delete unused consignment events and stores');

INSERT INTO feature_flags (key, enabled, roll_percentage, description, version)
VALUES ('WAREHOUSE', FALSE, 0, 'Warehouse and consignment', '')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM feature_flags WHERE key = 'WAREHOUSE';
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE object = 'warehouse');
DELETE FROM permissions WHERE object = 'warehouse';
DROP VIEW warehouse_ledger;
DROP TABLE warehouse_sales;
DROP TABLE warehouse_place_items;
DROP TABLE warehouse_moves;
DROP TABLE warehouse_products;
DROP TABLE warehouse_places;
