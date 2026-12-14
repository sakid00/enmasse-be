-- +goose Up
ALTER TABLE artists
    ADD COLUMN participated_events TEXT[] NOT NULL DEFAULT '{}';

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('artists.read', 'artists', 'read', 'List and get artists'),
    ('artists.update', 'artists', 'update', 'Update artist participated events'),
    ('vendors.read', 'vendors', 'read', 'List and get vendors'),
    ('vendors.publish', 'vendors', 'publish', 'Accept a vendor for Massmaker listing'),
    ('vendors.withdraw', 'vendors', 'withdraw', 'Reject a vendor Massmaker listing');

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r
JOIN permissions p ON p.slug = 'activity_logs.read' AND NOT p.deleted
WHERE r.slug = 'admin' AND NOT r.deleted;

-- +goose Down
DELETE FROM role_permissions rp
USING roles r, permissions p
WHERE rp.role_id = r.id
  AND rp.permission_id = p.id
  AND r.slug = 'admin'
  AND p.slug = 'activity_logs.read';

UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug IN (
    'artists.read',
    'artists.update',
    'vendors.read',
    'vendors.publish',
    'vendors.withdraw'
) AND NOT deleted;

ALTER TABLE artists
    DROP COLUMN IF EXISTS participated_events;
