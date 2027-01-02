-- +goose Up
CREATE TABLE event_staff (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id    UUID NOT NULL REFERENCES event_list (id),
    user_internal_id UUID NOT NULL REFERENCES user_internal (id),
    role             TEXT NOT NULL CHECK (role IN ('leader', 'artist_manager')),
    deleted          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_event_staff_live
    ON event_staff (event_list_id, user_internal_id, role) WHERE NOT deleted;

CREATE INDEX idx_event_staff_user_live
    ON event_staff (user_internal_id) WHERE NOT deleted;

CREATE TABLE event_artist_reviews (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    status        TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'sent_back')),
    note          TEXT NOT NULL DEFAULT '',
    reviewed_by   UUID REFERENCES user_internal (id),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_event_artist_reviews_live
    ON event_artist_reviews (event_list_id, artist_id) WHERE NOT deleted;

INSERT INTO event_artist_reviews (event_list_id, artist_id, status)
SELECT ea.event_list_id, ea.artist_id, 'accepted'
FROM event_artists ea
WHERE NOT ea.deleted
  AND NOT EXISTS (
      SELECT 1
      FROM event_artist_reviews r
      WHERE r.event_list_id = ea.event_list_id
        AND r.artist_id = ea.artist_id
        AND NOT r.deleted
  );

-- +goose Down
DROP INDEX IF EXISTS idx_event_artist_reviews_live;
DROP TABLE IF EXISTS event_artist_reviews;
DROP INDEX IF EXISTS idx_event_staff_user_live;
DROP INDEX IF EXISTS idx_event_staff_live;
DROP TABLE IF EXISTS event_staff;
