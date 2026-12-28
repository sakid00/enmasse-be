-- +goose Up
ALTER TABLE event_stock_items
    ADD COLUMN photo_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN description TEXT NOT NULL DEFAULT '';

ALTER TABLE event_details
    ADD COLUMN trading_terms_key TEXT NOT NULL DEFAULT '',
    ADD COLUMN trading_terms_uploaded_at TIMESTAMPTZ;

CREATE TABLE event_trading_term_agreements (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    terms_key     TEXT NOT NULL,
    agreed_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_event_trading_term_agreements_live
    ON event_trading_term_agreements (event_list_id, artist_id) WHERE NOT deleted;

-- +goose Down
DROP INDEX IF EXISTS idx_event_trading_term_agreements_live;
DROP TABLE IF EXISTS event_trading_term_agreements;

ALTER TABLE event_details
    DROP COLUMN IF EXISTS trading_terms_uploaded_at,
    DROP COLUMN IF EXISTS trading_terms_key;

ALTER TABLE event_stock_items
    DROP COLUMN IF EXISTS description,
    DROP COLUMN IF EXISTS photo_url;
