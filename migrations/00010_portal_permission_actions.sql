-- +goose Up
UPDATE permissions
SET
    slug = regexp_replace(slug, '\.read$', '.view'),
    action = 'view',
    updated_at = NOW()
WHERE action = 'read';

INSERT INTO permissions (slug, object, action, description)
SELECT 'vendors.update', 'vendors', 'update', 'Accept or reject a vendor Massmaker listing'
WHERE NOT EXISTS (
    SELECT 1 FROM permissions WHERE slug = 'vendors.update' AND NOT deleted
);

INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, next.id
FROM role_permissions rp
JOIN permissions oldp ON oldp.id = rp.permission_id
    AND oldp.slug IN ('vendors.publish', 'vendors.withdraw')
    AND NOT oldp.deleted
JOIN permissions next ON next.slug = 'vendors.update' AND NOT next.deleted
WHERE NOT rp.deleted
  AND NOT EXISTS (
      SELECT 1
      FROM role_permissions live
      WHERE live.role_id = rp.role_id
        AND live.permission_id = next.id
        AND NOT live.deleted
  );

INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, next.id
FROM role_permissions rp
JOIN permissions oldp ON oldp.id = rp.permission_id
    AND oldp.slug = 'roles.assign'
    AND NOT oldp.deleted
JOIN permissions next ON next.slug = 'users.update' AND NOT next.deleted
WHERE NOT rp.deleted
  AND NOT EXISTS (
      SELECT 1
      FROM role_permissions live
      WHERE live.role_id = rp.role_id
        AND live.permission_id = next.id
        AND NOT live.deleted
  );

UPDATE role_permissions rp
SET deleted = TRUE
FROM permissions p
WHERE rp.permission_id = p.id
  AND p.slug IN ('roles.assign', 'vendors.publish', 'vendors.withdraw')
  AND NOT rp.deleted;

UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug IN ('roles.assign', 'vendors.publish', 'vendors.withdraw')
  AND NOT deleted;

UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE action IN ('assign', 'publish', 'withdraw')
  AND NOT deleted;

-- +goose Down
UPDATE permissions
SET deleted = FALSE, updated_at = NOW()
WHERE slug IN ('roles.assign', 'vendors.publish', 'vendors.withdraw')
  AND deleted;

UPDATE permissions
SET
    slug = regexp_replace(slug, '\.view$', '.read'),
    action = 'read',
    updated_at = NOW()
WHERE action = 'view';
