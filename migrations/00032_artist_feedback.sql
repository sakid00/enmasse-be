-- +goose Up
CREATE TABLE event_artist_feedback (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    note          TEXT NOT NULL,
    fields        TEXT[] NOT NULL DEFAULT '{}',
    resolved      BOOLEAN NOT NULL DEFAULT FALSE,
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_event_artist_feedback_artist_event_live
    ON event_artist_feedback (artist_id, event_list_id, created_at DESC) WHERE NOT deleted;

INSERT INTO event_artist_feedback (event_list_id, artist_id, note, fields, resolved)
SELECT event_list_id, artist_id, note, fields, FALSE
FROM event_artist_reviews
WHERE NOT deleted
  AND status = 'sent_back'
  AND note <> '';

-- +goose Down
DROP INDEX IF EXISTS idx_event_artist_feedback_artist_event_live;
DROP TABLE IF EXISTS event_artist_feedback;
