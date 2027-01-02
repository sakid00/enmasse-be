-- +goose Up
CREATE TABLE issue_tickets (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id UUID NOT NULL REFERENCES event_list (id),
    artist_id     UUID NOT NULL REFERENCES artists (id),
    subject       TEXT NOT NULL,
    body          TEXT NOT NULL,
    status        TEXT NOT NULL CHECK (status IN ('in_progress', 'fixed')),
    owner_role    TEXT NOT NULL CHECK (owner_role IN ('artist_manager', 'leader')),
    report        TEXT NOT NULL DEFAULT '',
    created_by    UUID NOT NULL REFERENCES users (id),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_issue_tickets_event_live
    ON issue_tickets (event_list_id, created_at DESC) WHERE NOT deleted;

CREATE INDEX idx_issue_tickets_artist_live
    ON issue_tickets (artist_id, event_list_id, created_at DESC) WHERE NOT deleted;

-- +goose Down
DROP INDEX IF EXISTS idx_issue_tickets_artist_live;
DROP INDEX IF EXISTS idx_issue_tickets_event_live;
DROP TABLE IF EXISTS issue_tickets;
