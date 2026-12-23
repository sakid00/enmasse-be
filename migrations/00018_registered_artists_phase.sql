-- +goose Up
ALTER TABLE event_details DROP CONSTRAINT event_details_phase_check;
ALTER TABLE event_details ADD CONSTRAINT event_details_phase_check
    CHECK (phase IN (
        'draft',
        'open_call',
        'registered_artists',
        'internal_curation',
        'external_curation'
    ));

-- +goose Down
ALTER TABLE event_details DROP CONSTRAINT event_details_phase_check;
ALTER TABLE event_details ADD CONSTRAINT event_details_phase_check
    CHECK (phase IN ('draft', 'open_call', 'internal_curation', 'external_curation'));
