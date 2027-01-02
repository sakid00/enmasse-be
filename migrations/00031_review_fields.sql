-- +goose Up
ALTER TABLE event_artist_reviews
    ADD COLUMN fields TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE event_artist_reviews
    DROP COLUMN IF EXISTS fields;
