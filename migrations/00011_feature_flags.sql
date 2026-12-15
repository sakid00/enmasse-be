-- +goose Up
CREATE TABLE feature_flags (
    key             TEXT PRIMARY KEY,
    enabled         BOOLEAN NOT NULL,
    roll_percentage SMALLINT NOT NULL,
    description     TEXT NOT NULL DEFAULT '',
    version         TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT feature_flags_key_not_blank CHECK (key <> ''),
    CONSTRAINT feature_flags_roll_percentage_range CHECK (roll_percentage BETWEEN 0 AND 100)
);

-- +goose Down
DROP TABLE IF EXISTS feature_flags;
