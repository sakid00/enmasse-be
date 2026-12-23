-- +goose Up
-- participated_events stays until catalog names exist for a later backfill.
-- This statement only links names that already match a live event_list row.
CREATE TABLE artist_events (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_artist_events_live
    ON artist_events (artist_id, event_list_id) WHERE NOT deleted;

INSERT INTO artist_events (artist_id, event_list_id)
SELECT a.id, l.id
FROM artists a
CROSS JOIN LATERAL unnest(a.participated_events) AS event_name(name)
JOIN event_list l
    ON lower(l.name) = lower(btrim(event_name.name))
   AND NOT l.deleted
WHERE NOT EXISTS (
    SELECT 1
    FROM artist_events ae
    WHERE ae.artist_id = a.id
      AND ae.event_list_id = l.id
      AND NOT ae.deleted
);

-- +goose Down
DROP INDEX IF EXISTS idx_artist_events_live;
DROP TABLE IF EXISTS artist_events;
