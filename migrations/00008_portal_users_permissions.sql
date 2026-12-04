-- +goose Up
UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug LIKE 'user_internal.%' AND NOT deleted;

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('users.read', 'users', 'read', 'List and get portal users'),
    ('users.create', 'users', 'create', 'Invite portal users'),
    ('users.update', 'users', 'update', 'Update portal users'),
    ('users.delete', 'users', 'delete', 'Soft-delete portal users');

UPDATE activity_logs
SET object_type = 'users'
WHERE object_type = 'user_internal';

-- +goose Down
UPDATE activity_logs
SET object_type = 'user_internal'
WHERE object_type = 'users';

UPDATE permissions
SET deleted = TRUE, updated_at = NOW()
WHERE slug LIKE 'users.%' AND object = 'users' AND NOT deleted;

UPDATE permissions
SET deleted = FALSE, updated_at = NOW()
WHERE slug LIKE 'user_internal.%';
