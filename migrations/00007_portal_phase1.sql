-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('artist', 'vendor', 'internal'));

CREATE TABLE user_internal (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    first_name       TEXT NOT NULL,
    last_name        TEXT NOT NULL,
    address          TEXT,
    province         TEXT,
    city             TEXT,
    district         TEXT,
    whatsapp_number  TEXT,
    active           BOOLEAN NOT NULL DEFAULT TRUE,
    deleted          BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        CITEXT NOT NULL,
    name        TEXT NOT NULL,
    description TEXT,
    is_system   BOOLEAN NOT NULL DEFAULT FALSE,
    deleted     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_roles_slug_live ON roles (slug) WHERE NOT deleted;

CREATE TABLE permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        TEXT NOT NULL,
    object      TEXT NOT NULL,
    action      TEXT NOT NULL,
    description TEXT,
    deleted     BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_permissions_slug_live ON permissions (slug) WHERE NOT deleted;
CREATE UNIQUE INDEX idx_permissions_object_action_live
    ON permissions (object, action) WHERE NOT deleted;

CREATE TABLE role_permissions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    role_id       UUID NOT NULL REFERENCES roles (id),
    permission_id UUID NOT NULL REFERENCES permissions (id),
    deleted       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_role_permissions_live
    ON role_permissions (role_id, permission_id) WHERE NOT deleted;

CREATE TABLE user_roles (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_internal_id UUID NOT NULL REFERENCES user_internal (id),
    role_id          UUID NOT NULL REFERENCES roles (id),
    assigned_by      UUID REFERENCES users (id),
    assigned_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted          BOOLEAN NOT NULL DEFAULT FALSE
);

CREATE UNIQUE INDEX idx_user_roles_live
    ON user_roles (user_internal_id, role_id) WHERE NOT deleted;

CREATE TABLE activity_logs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID REFERENCES users (id),
    action      TEXT NOT NULL,
    object_type TEXT NOT NULL,
    object_id   UUID,
    reason      TEXT,
    before_json JSONB,
    after_json  JSONB,
    request_id  TEXT,
    ip          TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_activity_logs_created ON activity_logs (created_at DESC);
CREATE INDEX idx_activity_logs_object ON activity_logs (object_type, object_id);

INSERT INTO roles (slug, name, description, is_system)
VALUES
    ('god_admin', 'God admin', 'Bypasses portal permission checks', TRUE),
    ('admin', 'Admin', 'Ordinary portal role; permissions assigned by god_admin', FALSE);

INSERT INTO permissions (slug, object, action, description)
VALUES
    ('user_internal.read', 'user_internal', 'read', 'List and get user internals'),
    ('user_internal.create', 'user_internal', 'create', 'Invite user internals'),
    ('user_internal.update', 'user_internal', 'update', 'Update user internals'),
    ('user_internal.delete', 'user_internal', 'delete', 'Soft-delete user internals'),
    ('roles.read', 'roles', 'read', 'List and get roles'),
    ('roles.create', 'roles', 'create', 'Create roles'),
    ('roles.update', 'roles', 'update', 'Update roles and permission mappings'),
    ('roles.delete', 'roles', 'delete', 'Soft-delete roles'),
    ('permissions.read', 'permissions', 'read', 'List and get permissions'),
    ('permissions.create', 'permissions', 'create', 'Create permissions'),
    ('permissions.update', 'permissions', 'update', 'Update permissions'),
    ('permissions.delete', 'permissions', 'delete', 'Soft-delete permissions'),
    ('roles.assign', 'user_roles', 'assign', 'Assign roles to user internals'),
    ('activity_logs.read', 'activity_logs', 'read', 'Read activity logs');

-- +goose Down
DROP INDEX IF EXISTS idx_activity_logs_object;
DROP INDEX IF EXISTS idx_activity_logs_created;
DROP TABLE IF EXISTS activity_logs;
DROP INDEX IF EXISTS idx_user_roles_live;
DROP TABLE IF EXISTS user_roles;
DROP INDEX IF EXISTS idx_role_permissions_live;
DROP TABLE IF EXISTS role_permissions;
DROP INDEX IF EXISTS idx_permissions_object_action_live;
DROP INDEX IF EXISTS idx_permissions_slug_live;
DROP TABLE IF EXISTS permissions;
DROP INDEX IF EXISTS idx_roles_slug_live;
DROP TABLE IF EXISTS roles;
DROP TABLE IF EXISTS user_internal;

ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD CONSTRAINT users_role_check
    CHECK (role IN ('artist', 'vendor'));
