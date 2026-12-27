package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type RoleView struct {
	ID            string    `json:"id"`
	Slug          string    `json:"slug"`
	Name          string    `json:"name"`
	Description   string    `json:"description"`
	IsSystem      bool      `json:"isSystem"`
	Deleted       bool      `json:"deleted"`
	PermissionIDs []string  `json:"permissionIds"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

type PermissionView struct {
	ID          string    `json:"id"`
	Slug        string    `json:"slug"`
	Object      string    `json:"object"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	Deleted     bool      `json:"deleted"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (s *PortalService) ListRoles(ctx context.Context, page Page) ([]RoleView, int64, error) {
	return pageOf(s, ctx,
		(*store.Queries).CountRoles,
		func(q *store.Queries, ctx context.Context) ([]store.Role, error) {
			return q.ListRoles(ctx, store.ListRolesParams{
				PageLimit:  page.Limit,
				PageOffset: page.Offset,
			})
		},
		"roles",
		s.roleView,
	)
}

func (s *PortalService) GetRole(ctx context.Context, id uuid.UUID) (*RoleView, error) {
	return getBy(s, ctx, id, (*store.Queries).GetRoleByID, "get role", s.roleView)
}

func (s *PortalService) CreateRole(ctx context.Context, actor domain.PortalPrincipal, reason, slug, name, description, requestID, ip string) (*RoleView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	name, err := cleanPortalText(name, portalRoleNameMax, true, "slug and name are required")
	if err != nil {
		return nil, err
	}
	if slug == "" {
		return nil, domain.NewAppError(400, "validation", "slug and name are required")
	}
	description, err = cleanPortalText(description, portalDescMax, false, "")
	if err != nil {
		return nil, err
	}
	return s.insertRole(ctx, actor, reason, slug, name, description, requestID, ip)
}

func (s *PortalService) insertRole(ctx context.Context, actor domain.PortalPrincipal, reason, slug, name, description, requestID, ip string) (*RoleView, error) {
	tx, q, err := s.begin(ctx, "create role")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreateRole(ctx, store.CreateRoleParams{
		Slug:        slug,
		Name:        name,
		Description: strPtr(strings.TrimSpace(description)),
		IsSystem:    false,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("create role: %w", err)
	}
	view, err := s.roleView(ctx, q, row)
	if err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "create", "roles", row.ID, reason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "create role"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) PatchRole(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason string, name, description *string, requestID, ip string) (*RoleView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.roleByID(ctx, id, "patch role: load")
	if err != nil {
		return nil, err
	}
	nextName, nextDesc, err := nextRoleFields(cur, name, description)
	if err != nil {
		return nil, err
	}
	return s.updateRole(ctx, actor, cur, nextName, nextDesc, reason, requestID, ip)
}

func nextRoleFields(cur store.Role, name, description *string) (string, *string, error) {
	nextName := cur.Name
	if name != nil {
		clean, err := cleanPortalText(*name, portalRoleNameMax, true, "name is required")
		if err != nil {
			return "", nil, err
		}
		nextName = clean
	}
	nextDesc := cur.Description
	if description != nil {
		clean, err := cleanPortalText(*description, portalDescMax, false, "")
		if err != nil {
			return "", nil, err
		}
		nextDesc = strPtr(clean)
	}
	return nextName, nextDesc, nil
}

func (s *PortalService) updateRole(ctx context.Context, actor domain.PortalPrincipal, cur store.Role, name string, description *string, reason, requestID, ip string) (*RoleView, error) {
	tx, q, err := s.begin(ctx, "patch role")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdateRole(ctx, store.UpdateRoleParams{ID: cur.ID, Name: name, Description: description})
	if err != nil {
		return nil, fmt.Errorf("patch role: %w", err)
	}
	before, err := s.roleView(ctx, q, cur)
	if err != nil {
		return nil, err
	}
	view, err := s.roleView(ctx, q, updated)
	if err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "roles", updated.ID, reason, requestID, ip, before, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "patch role"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) SoftDeleteRole(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*RoleView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.roleByID(ctx, id, "delete role: load")
	if err != nil {
		return nil, err
	}
	if cur.IsSystem {
		return nil, domain.ErrConflict
	}
	return s.removeRole(ctx, actor, cur, reason, requestID, ip)
}

func (s *PortalService) removeRole(ctx context.Context, actor domain.PortalPrincipal, cur store.Role, reason, requestID, ip string) (*RoleView, error) {
	tx, q, err := s.begin(ctx, "delete role")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteRolePermissionsByRole(ctx, cur.ID); err != nil {
		return nil, fmt.Errorf("delete role: permissions: %w", err)
	}
	if err := q.SoftDeleteUserRolesByRole(ctx, cur.ID); err != nil {
		return nil, fmt.Errorf("delete role: user_roles: %w", err)
	}
	deleted, err := q.SoftDeleteRole(ctx, cur.ID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrConflict, "delete role")
	}
	before, err := s.roleView(ctx, q, cur)
	if err != nil {
		return nil, err
	}
	view := roleViewFrom(deleted, before.PermissionIDs)
	if err := mutationLog(ctx, q, actor.UserID, "delete", "roles", deleted.ID, reason, requestID, ip, before, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "delete role"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) ReplaceRolePermissions(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason string, permissionIDs []uuid.UUID, requestID, ip string) (*RoleView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	role, err := s.roleByID(ctx, id, "replace role permissions: load")
	if err != nil {
		return nil, err
	}
	desired, err := loadByIDs(ctx, permissionIDs, s.db.Queries.GetPermissionByID, "replace role permissions: permission")
	if err != nil {
		return nil, err
	}
	return s.saveRolePermissions(ctx, actor, role, desired, reason, requestID, ip)
}

func (s *PortalService) saveRolePermissions(ctx context.Context, actor domain.PortalPrincipal, role store.Role, desired []store.Permission, reason, requestID, ip string) (*RoleView, error) {
	tx, q, err := s.begin(ctx, "replace role permissions")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := syncRolePermissions(ctx, q, role.ID, desired); err != nil {
		return nil, err
	}
	updated, err := q.GetRoleByID(ctx, role.ID)
	if err != nil {
		return nil, fmt.Errorf("replace role permissions: reload: %w", err)
	}
	view, err := s.roleView(ctx, q, updated)
	if err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "roles", role.ID, reason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "replace role permissions"); err != nil {
		return nil, err
	}
	return &view, nil
}

func syncRolePermissions(ctx context.Context, q *store.Queries, roleID uuid.UUID, desired []store.Permission) error {
	live, err := q.ListLiveRolePermissions(ctx, roleID)
	if err != nil {
		return fmt.Errorf("replace role permissions: list: %w", err)
	}
	desiredSet := map[uuid.UUID]struct{}{}
	for _, p := range desired {
		desiredSet[p.ID] = struct{}{}
	}
	liveSet := map[uuid.UUID]store.RolePermission{}
	for _, rp := range live {
		liveSet[rp.PermissionID] = rp
		if _, ok := desiredSet[rp.PermissionID]; ok {
			continue
		}
		if _, err := q.SoftDeleteRolePermission(ctx, rp.ID); err != nil {
			return fmt.Errorf("replace role permissions: soft-delete: %w", err)
		}
	}
	for _, p := range desired {
		if _, ok := liveSet[p.ID]; ok {
			continue
		}
		if _, err := q.InsertRolePermission(ctx, store.InsertRolePermissionParams{RoleID: roleID, PermissionID: p.ID}); err != nil {
			return fmt.Errorf("replace role permissions: insert: %w", err)
		}
	}
	return nil
}

func (s *PortalService) roleByID(ctx context.Context, id uuid.UUID, wrap string) (store.Role, error) {
	row, err := s.db.Queries.GetRoleByID(ctx, id)
	if err != nil {
		return store.Role{}, mapNoRows(err, wrap)
	}
	return row, nil
}

func (s *PortalService) ListPermissions(ctx context.Context, page Page) ([]PermissionView, int64, error) {
	return pageOf(s, ctx,
		(*store.Queries).CountPermissions,
		func(q *store.Queries, ctx context.Context) ([]store.Permission, error) {
			return q.ListPermissions(ctx, store.ListPermissionsParams{
				PageLimit:  page.Limit,
				PageOffset: page.Offset,
			})
		},
		"permissions",
		func(_ context.Context, _ *store.Queries, row store.Permission) (PermissionView, error) {
			return permissionView(row), nil
		},
	)
}

func (s *PortalService) GetPermission(ctx context.Context, id uuid.UUID) (*PermissionView, error) {
	row, err := s.permissionByID(ctx, id, "get permission")
	if err != nil {
		return nil, err
	}
	view := permissionView(row)
	return &view, nil
}

func (s *PortalService) CreatePermission(ctx context.Context, actor domain.PortalPrincipal, reason, slug, object, action, description, requestID, ip string) (*PermissionView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	slug = strings.TrimSpace(slug)
	object, err := cleanPortalText(object, portalRoleNameMax, true, "slug, object, and action are required")
	if err != nil {
		return nil, err
	}
	action = strings.ToLower(strings.TrimSpace(action))
	if slug == "" || action == "" {
		return nil, domain.NewAppError(400, "validation", "slug, object, and action are required")
	}
	description, err = cleanPortalText(description, portalDescMax, false, "")
	if err != nil {
		return nil, err
	}
	if !domain.ValidPermissionAction(action) {
		return nil, domain.NewAppError(400, "validation", "action must be create, view, update, or delete")
	}
	return s.insertPermission(ctx, actor, reason, slug, object, action, description, requestID, ip)
}

func (s *PortalService) insertPermission(ctx context.Context, actor domain.PortalPrincipal, reason, slug, object, action, description, requestID, ip string) (*PermissionView, error) {
	tx, q, err := s.begin(ctx, "create permission")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreatePermission(ctx, store.CreatePermissionParams{
		Slug:        slug,
		Object:      object,
		Action:      action,
		Description: strPtr(strings.TrimSpace(description)),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrConflict
		}
		return nil, fmt.Errorf("create permission: %w", err)
	}
	view := permissionView(row)
	if err := mutationLog(ctx, q, actor.UserID, "create", "permissions", row.ID, reason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "create permission"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) PatchPermission(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason string, description *string, requestID, ip string) (*PermissionView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.permissionByID(ctx, id, "patch permission: load")
	if err != nil {
		return nil, err
	}
	desc := cur.Description
	if description != nil {
		clean, err := cleanPortalText(*description, portalDescMax, false, "")
		if err != nil {
			return nil, err
		}
		desc = strPtr(clean)
	}
	return s.updatePermission(ctx, actor, cur, desc, reason, requestID, ip)
}

func (s *PortalService) updatePermission(ctx context.Context, actor domain.PortalPrincipal, cur store.Permission, desc *string, reason, requestID, ip string) (*PermissionView, error) {
	tx, q, err := s.begin(ctx, "patch permission")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdatePermission(ctx, store.UpdatePermissionParams{ID: cur.ID, Description: desc})
	if err != nil {
		return nil, fmt.Errorf("patch permission: %w", err)
	}
	view := permissionView(updated)
	if err := mutationLog(ctx, q, actor.UserID, "update", "permissions", updated.ID, reason, requestID, ip, permissionView(cur), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "patch permission"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) SoftDeletePermission(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*PermissionView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.permissionByID(ctx, id, "delete permission: load")
	if err != nil {
		return nil, err
	}
	return s.removePermission(ctx, actor, cur, reason, requestID, ip)
}

func (s *PortalService) removePermission(ctx context.Context, actor domain.PortalPrincipal, cur store.Permission, reason, requestID, ip string) (*PermissionView, error) {
	tx, q, err := s.begin(ctx, "delete permission")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteRolePermissionsByPermission(ctx, cur.ID); err != nil {
		return nil, fmt.Errorf("delete permission: mappings: %w", err)
	}
	deleted, err := q.SoftDeletePermission(ctx, cur.ID)
	if err != nil {
		return nil, mapNoRows(err, "delete permission")
	}
	view := permissionView(deleted)
	if err := mutationLog(ctx, q, actor.UserID, "delete", "permissions", deleted.ID, reason, requestID, ip, permissionView(cur), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "delete permission"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) permissionByID(ctx context.Context, id uuid.UUID, wrap string) (store.Permission, error) {
	if err := s.requireDB(); err != nil {
		return store.Permission{}, err
	}
	row, err := s.db.Queries.GetPermissionByID(ctx, id)
	if err != nil {
		return store.Permission{}, mapNoRows(err, wrap)
	}
	return row, nil
}

func (s *PortalService) roleView(ctx context.Context, q *store.Queries, role store.Role) (RoleView, error) {
	maps, err := q.ListLiveRolePermissions(ctx, role.ID)
	if err != nil {
		return RoleView{}, fmt.Errorf("role permissions: %w", err)
	}
	ids := make([]string, 0, len(maps))
	for _, m := range maps {
		ids = append(ids, m.PermissionID.String())
	}
	return roleViewFrom(role, ids), nil
}

func roleViewFrom(role store.Role, permissionIDs []string) RoleView {
	if permissionIDs == nil {
		permissionIDs = []string{}
	}
	return RoleView{
		ID:            role.ID.String(),
		Slug:          role.Slug,
		Name:          role.Name,
		Description:   deref(role.Description),
		IsSystem:      role.IsSystem,
		Deleted:       role.Deleted,
		PermissionIDs: permissionIDs,
		CreatedAt:     role.CreatedAt,
		UpdatedAt:     role.UpdatedAt,
	}
}

func permissionView(p store.Permission) PermissionView {
	return PermissionView{
		ID:          p.ID.String(),
		Slug:        p.Slug,
		Object:      p.Object,
		Action:      p.Action,
		Description: deref(p.Description),
		Deleted:     p.Deleted,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}
