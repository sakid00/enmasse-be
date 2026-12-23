-- +goose Up
ALTER TABLE event_details
    ADD COLUMN icon_png BYTEA;

-- +goose Down
ALTER TABLE event_details DROP COLUMN IF EXISTS icon_png;
