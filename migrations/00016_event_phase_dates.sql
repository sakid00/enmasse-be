-- +goose Up
ALTER TABLE event_details
    ADD COLUMN phase_starts_on DATE,
    ADD COLUMN phase_ends_on DATE;

-- +goose Down
ALTER TABLE event_details
    DROP COLUMN IF EXISTS phase_starts_on,
    DROP COLUMN IF EXISTS phase_ends_on;
