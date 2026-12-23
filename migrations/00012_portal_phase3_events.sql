-- +goose Up
CREATE TABLE event_list (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name       TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'planned',
    deleted    BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT event_list_status_check
        CHECK (status IN ('planned', 'running', 'done'))
);

CREATE UNIQUE INDEX idx_event_list_name_live
    ON event_list (lower(name)) WHERE NOT deleted;

CREATE TABLE event_details (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_list_id    UUID NOT NULL REFERENCES event_list (id),
    starts_on        DATE NOT NULL,
    ends_on          DATE NOT NULL,
    address          TEXT,
    province         TEXT,
    province_code    TEXT,
    city             TEXT,
    city_code        TEXT,
    district         TEXT,
    district_code    TEXT,
    primary_color    TEXT NOT NULL,
    enmasse_percent  INTEGER NOT NULL,
    artist_percent   INTEGER NOT NULL,
    quorum           INTEGER NOT NULL,
    uses_open_call   BOOLEAN NOT NULL DEFAULT FALSE,
    phase            TEXT NOT NULL DEFAULT 'draft',
    deleted          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT event_details_dates_check CHECK (ends_on >= starts_on),
    CONSTRAINT event_details_color_check
        CHECK (primary_color ~ '^#[0-9A-Fa-f]{6}$'),
    CONSTRAINT event_details_enmasse_percent_check
        CHECK (enmasse_percent BETWEEN 0 AND 100),
    CONSTRAINT event_details_artist_percent_check
        CHECK (artist_percent BETWEEN 0 AND 100),
    CONSTRAINT event_details_percent_sum_check
        CHECK (enmasse_percent + artist_percent = 100),
    CONSTRAINT event_details_quorum_check CHECK (quorum >= 1),
    CONSTRAINT event_details_phase_check
        CHECK (phase IN ('draft', 'open_call', 'internal_curation', 'external_curation'))
);

CREATE UNIQUE INDEX idx_event_details_list_live
    ON event_details (event_list_id) WHERE NOT deleted;

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('event_list.view', 'event_list', 'view', 'List and get the event catalog'),
    ('event_list.create', 'event_list', 'create', 'Create an event catalog row'),
    ('event_list.update', 'event_list', 'update', 'Update an event catalog row'),
    ('event_list.delete', 'event_list', 'delete', 'Soft-delete an event catalog row'),
    ('event_details.view', 'event_details', 'view', 'View event configuration'),
    ('event_details.create', 'event_details', 'create', 'Create event configuration'),
    ('event_details.update', 'event_details', 'update', 'Update event configuration'),
    ('event_details.delete', 'event_details', 'delete', 'Soft-delete event configuration');

-- +goose Down
UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug IN (
    'event_list.view',
    'event_list.create',
    'event_list.update',
    'event_list.delete',
    'event_details.view',
    'event_details.create',
    'event_details.update',
    'event_details.delete'
) AND NOT deleted;

DROP INDEX IF EXISTS idx_event_details_list_live;
DROP TABLE IF EXISTS event_details;
DROP INDEX IF EXISTS idx_event_list_name_live;
DROP TABLE IF EXISTS event_list;
