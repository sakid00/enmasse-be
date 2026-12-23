-- +goose Up
INSERT INTO event_list (id, name, status)
SELECT
    '27caf027-0000-4000-8000-000000000027',
    'jicaf27',
    'running'
WHERE NOT EXISTS (
    SELECT 1 FROM event_list
    WHERE id = '27caf027-0000-4000-8000-000000000027'
       OR (lower(name) = 'jicaf27' AND NOT deleted)
);

INSERT INTO event_details (
    id,
    event_list_id,
    starts_on,
    ends_on,
    primary_color,
    enmasse_percent,
    artist_percent,
    uses_open_call,
    phase,
    phase_steps
)
SELECT
    '27caf027-0000-4000-8000-000000000028',
    '27caf027-0000-4000-8000-000000000027',
    DATE '2026-11-01',
    DATE '2026-12-31',
    '#111111',
    30,
    70,
    TRUE,
    'open_call',
    '[{"phase":"open_call","mode":"range","startsAt":"2026-11-01T00:00:00+07:00","endsAt":"2026-12-31T23:59:59+07:00"}]'::jsonb
WHERE EXISTS (
    SELECT 1 FROM event_list
    WHERE id = '27caf027-0000-4000-8000-000000000027' AND NOT deleted
)
AND NOT EXISTS (
    SELECT 1 FROM event_details
    WHERE id = '27caf027-0000-4000-8000-000000000028'
       OR (event_list_id = '27caf027-0000-4000-8000-000000000027' AND NOT deleted)
);

-- +goose Down
DELETE FROM event_details
WHERE id = '27caf027-0000-4000-8000-000000000028';

DELETE FROM event_list
WHERE id = '27caf027-0000-4000-8000-000000000027';
