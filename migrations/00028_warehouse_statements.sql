-- +goose Up
CREATE TABLE warehouse_statements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    artist_id       UUID NOT NULL REFERENCES artists (id),
    quarter         DATE NOT NULL CHECK (EXTRACT(DAY FROM quarter) = 1 AND EXTRACT(MONTH FROM quarter) IN (1, 4, 7, 10)),
    total           BIGINT NOT NULL CHECK (total >= 0),
    lines           JSONB NOT NULL,
    published_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    published_by    UUID NOT NULL REFERENCES users (id),
    acknowledged_at TIMESTAMPTZ,
    acknowledged_by UUID REFERENCES users (id),
    paid_at         TIMESTAMPTZ,
    reference       TEXT CHECK (char_length(reference) BETWEEN 1 AND 200),
    UNIQUE (artist_id, quarter),
    CHECK ((paid_at IS NULL) = (reference IS NULL)),
    CHECK (paid_at IS NULL OR acknowledged_at IS NOT NULL)
);

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('consignment_finance.view', 'consignment_finance', 'view', 'View consignment statements and banking'),
    ('consignment_finance.update', 'consignment_finance', 'update', 'Publish consignment statements and record payments');

-- +goose Down
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE object = 'consignment_finance');
DELETE FROM permissions WHERE object = 'consignment_finance';
DROP TABLE warehouse_statements;
