-- +goose Up
ALTER TABLE artists
    ADD COLUMN passport_number TEXT,
    ADD COLUMN passport_photo_url TEXT;

-- +goose Down
ALTER TABLE artists
    DROP COLUMN IF EXISTS passport_photo_url,
    DROP COLUMN IF EXISTS passport_number;
