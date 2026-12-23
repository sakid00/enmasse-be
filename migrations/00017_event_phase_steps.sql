-- +goose Up
ALTER TABLE event_details
    DROP COLUMN IF EXISTS phase_starts_on,
    DROP COLUMN IF EXISTS phase_ends_on;

ALTER TABLE event_details
    ADD COLUMN phase_steps JSONB NOT NULL DEFAULT '[]';

ALTER TABLE event_details
    ADD CONSTRAINT event_details_phase_steps_check
        CHECK (jsonb_typeof(phase_steps) = 'array');

-- +goose Down
ALTER TABLE event_details DROP CONSTRAINT IF EXISTS event_details_phase_steps_check;
ALTER TABLE event_details DROP COLUMN IF EXISTS phase_steps;

ALTER TABLE event_details
    ADD COLUMN phase_starts_on DATE,
    ADD COLUMN phase_ends_on DATE;
