-- +goose Up
ALTER TABLE event_details DROP CONSTRAINT event_details_quorum_check;
ALTER TABLE event_details DROP COLUMN quorum;

ALTER TABLE curation_votes DROP COLUMN score;

CREATE TABLE curation_shortlist (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_detail_id UUID NOT NULL REFERENCES event_details (id),
    application_id  UUID NOT NULL,
    deleted         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_curation_shortlist_live
    ON curation_shortlist (event_detail_id, application_id) WHERE NOT deleted;

ALTER TABLE curators ADD COLUMN password_hash TEXT;

-- +goose Down
ALTER TABLE curators DROP COLUMN password_hash;

DROP INDEX IF EXISTS idx_curation_shortlist_live;
DROP TABLE IF EXISTS curation_shortlist;

ALTER TABLE curation_votes ADD COLUMN score INTEGER NOT NULL DEFAULT 1;
ALTER TABLE curation_votes ALTER COLUMN score DROP DEFAULT;

ALTER TABLE event_details ADD COLUMN quorum INTEGER NOT NULL DEFAULT 1;
ALTER TABLE event_details ADD CONSTRAINT event_details_quorum_check CHECK (quorum >= 1);
ALTER TABLE event_details ALTER COLUMN quorum DROP DEFAULT;
