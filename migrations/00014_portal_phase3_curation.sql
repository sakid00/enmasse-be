-- +goose Up
CREATE TABLE curators (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind                TEXT NOT NULL,
    user_internal_id    UUID REFERENCES user_internal (id),
    email               TEXT,
    first_name          TEXT,
    last_name           TEXT,
    participated_events TEXT[] NOT NULL DEFAULT '{}',
    invited_at          TIMESTAMPTZ,
    deleted             BOOLEAN NOT NULL DEFAULT FALSE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT curators_kind_check CHECK (kind IN ('internal', 'external')),
    CONSTRAINT curators_shape_check CHECK (
        (
            kind = 'internal'
            AND user_internal_id IS NOT NULL
            AND email IS NULL
            AND invited_at IS NULL
        ) OR (
            kind = 'external'
            AND user_internal_id IS NULL
            AND email IS NOT NULL
            AND invited_at IS NOT NULL
        )
    )
);

CREATE UNIQUE INDEX idx_curators_internal_live
    ON curators (user_internal_id) WHERE kind = 'internal' AND NOT deleted;

CREATE UNIQUE INDEX idx_curators_email_live
    ON curators (lower(email)) WHERE kind = 'external' AND NOT deleted AND email IS NOT NULL;

CREATE TABLE event_curators (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_detail_id UUID NOT NULL REFERENCES event_details (id),
    curator_id      UUID NOT NULL REFERENCES curators (id),
    deleted         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_event_curators_live
    ON event_curators (event_detail_id, curator_id) WHERE NOT deleted;

CREATE TABLE curation_votes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_detail_id UUID NOT NULL REFERENCES event_details (id),
    curator_id      UUID NOT NULL REFERENCES curators (id),
    application_id  UUID NOT NULL,
    score           INTEGER NOT NULL,
    deleted         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_curation_votes_live
    ON curation_votes (event_detail_id, curator_id, application_id) WHERE NOT deleted;

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('curators.view', 'curators', 'view', 'List and get curators'),
    ('curators.create', 'curators', 'create', 'Create a curator'),
    ('curators.update', 'curators', 'update', 'Update a curator and event assignment'),
    ('curators.delete', 'curators', 'delete', 'Soft-delete a curator'),
    ('curation_votes.view', 'curation_votes', 'view', 'View curation ballots'),
    ('curation_votes.create', 'curation_votes', 'create', 'Score an open-call proposal'),
    ('curation_votes.update', 'curation_votes', 'update', 'Change a curation score');

-- +goose Down
UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug IN (
    'curators.view',
    'curators.create',
    'curators.update',
    'curators.delete',
    'curation_votes.view',
    'curation_votes.create',
    'curation_votes.update'
) AND NOT deleted;

DROP INDEX IF EXISTS idx_curation_votes_live;
DROP TABLE IF EXISTS curation_votes;
DROP INDEX IF EXISTS idx_event_curators_live;
DROP TABLE IF EXISTS event_curators;
DROP INDEX IF EXISTS idx_curators_email_live;
DROP INDEX IF EXISTS idx_curators_internal_live;
DROP TABLE IF EXISTS curators;
