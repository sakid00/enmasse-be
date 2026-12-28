-- +goose Up
CREATE TABLE event_artists (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    source        TEXT NOT NULL CHECK (source IN ('registered', 'open_call')),
    open_call_id  UUID,
    confirmed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_event_artists_live
    ON event_artists (event_list_id, artist_id) WHERE NOT deleted;

CREATE TABLE artist_payouts (
    id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id                  UUID NOT NULL REFERENCES artists (id),
    bank_name                  TEXT NOT NULL DEFAULT '',
    currency                   TEXT NOT NULL DEFAULT '',
    bank_address_ciphertext    BYTEA,
    account_holder_ciphertext  BYTEA,
    account_number_ciphertext  BYTEA,
    swift_code_ciphertext      BYTEA,
    iban_ciphertext            BYTEA,
    routing_number_ciphertext  BYTEA,
    branch_code_ciphertext     BYTEA,
    account_last4              TEXT NOT NULL DEFAULT '',
    key_id                     TEXT NOT NULL DEFAULT '',
    deleted                    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_artist_payouts_live
    ON artist_payouts (artist_id) WHERE NOT deleted;

CREATE TABLE event_stock_items (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    category      TEXT NOT NULL DEFAULT '',
    sub_category  TEXT NOT NULL DEFAULT '',
    item_name     TEXT NOT NULL DEFAULT '',
    variant       TEXT NOT NULL DEFAULT '',
    quantity      INTEGER NOT NULL CHECK (quantity >= 1),
    price         INTEGER NOT NULL CHECK (price > 0),
    sku           TEXT NOT NULL DEFAULT '',
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_event_stock_items_live
    ON event_stock_items (event_list_id, artist_id) WHERE NOT deleted;

-- +goose Down
DROP INDEX IF EXISTS idx_event_stock_items_live;
DROP TABLE IF EXISTS event_stock_items;

DROP INDEX IF EXISTS idx_artist_payouts_live;
DROP TABLE IF EXISTS artist_payouts;

DROP INDEX IF EXISTS idx_event_artists_live;
DROP TABLE IF EXISTS event_artists;
