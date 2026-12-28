package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type InviteInternalInput struct {
	Reason         string
	Email          string
	FirstName      string
	LastName       string
	Address        string
	Province       string
	City           string
	District       string
	WhatsappNumber string
	RoleIDs        []uuid.UUID
}

type PatchUserInternalInput struct {
	Reason         string
	FirstName      *string
	LastName       *string
	Address        *string
	Province       *string
	City           *string
	District       *string
	WhatsappNumber *string
	Active         *bool
}

func (s *PortalService) ListUserInternal(ctx context.Context, page Page) ([]UserInternalView, int64, error) {
	return pageOf(s, ctx,
		(*store.Queries).CountUserInternal,
		func(q *store.Queries, ctx context.Context) ([]store.UserInternal, error) {
			return q.ListUserInternal(ctx, store.ListUserInternalParams{
				PageLimit:  page.Limit,
				PageOffset: page.Offset,
			})
		},
		"user_internal",
		s.userInternalViewByRow,
	)
}

func (s *PortalService) GetUserInternal(ctx context.Context, id uuid.UUID) (*UserInternalView, error) {
	return getBy(s, ctx, id, (*store.Queries).GetUserInternalByID, "get user_internal", s.userInternalViewByRow)
}

func (s *PortalService) InviteUserInternal(ctx context.Context, actor domain.PortalPrincipal, in InviteInternalInput, requestID, ip string) (*UserInternalView, error) {
	prep, err := s.prepareInvite(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	return s.insertInvitedUser(ctx, actor, in, prep, requestID, ip)
}

type preparedInvite struct {
	email, first, last, handle string
	wa                         *string
	roles                      []store.Role
}

func (s *PortalService) prepareInvite(ctx context.Context, actor domain.PortalPrincipal, in InviteInternalInput) (preparedInvite, error) {
	if err := s.requireReady(in.Reason); err != nil {
		return preparedInvite{}, err
	}
	email := domain.CanonicalEmail(in.Email)
	if !domain.LooksLikeEmail(email) || len(email) > portalEmailMax {
		return preparedInvite{}, domain.ErrInvalidEmail
	}
	first, last, err := cleanInviteNames(in)
	if err != nil {
		return preparedInvite{}, err
	}
	if err := s.ensureEmailFree(ctx, email); err != nil {
		return preparedInvite{}, err
	}
	roles, err := s.loadRolesByIDs(ctx, s.db.Queries, in.RoleIDs)
	if err != nil {
		return preparedInvite{}, err
	}
	if err := requireGodAdminToAssignGod(actor, roles); err != nil {
		return preparedInvite{}, err
	}
	wa, err := optionalWhatsApp(in.WhatsappNumber)
	if err != nil {
		return preparedInvite{}, err
	}
	handle, err := s.uniqueInternalHandle(ctx, domain.HandleFromEmail(email))
	if err != nil {
		return preparedInvite{}, err
	}
	return preparedInvite{email: email, first: first, last: last, handle: handle, wa: wa, roles: roles}, nil
}

func cleanInviteNames(in InviteInternalInput) (string, string, error) {
	first, err := cleanPortalText(in.FirstName, portalNameMax, true, "firstName and lastName are required")
	if err != nil {
		return "", "", err
	}
	last, err := cleanPortalText(in.LastName, portalNameMax, true, "firstName and lastName are required")
	if err != nil {
		return "", "", err
	}
	if err := cleanInvitePlace(in); err != nil {
		return "", "", err
	}
	return first, last, nil
}

func cleanInvitePlace(in InviteInternalInput) error {
	if _, err := cleanPortalText(in.Address, portalAddressMax, false, ""); err != nil {
		return err
	}
	if _, err := cleanPortalText(in.Province, portalPlaceMax, false, ""); err != nil {
		return err
	}
	if _, err := cleanPortalText(in.City, portalPlaceMax, false, ""); err != nil {
		return err
	}
	_, err := cleanPortalText(in.District, portalPlaceMax, false, "")
	return err
}

func (s *PortalService) ensureEmailFree(ctx context.Context, email string) error {
	_, err := s.db.Queries.GetUserByEmail(ctx, email)
	if err == nil {
		return domain.ErrEmailTaken
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("invite: email: %w", err)
	}
	return nil
}

func (s *PortalService) insertInvitedUser(ctx context.Context, actor domain.PortalPrincipal, in InviteInternalInput, prep preparedInvite, requestID, ip string) (*UserInternalView, error) {
	tx, q, err := s.begin(ctx, "invite")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	user, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:              prep.email,
		PasswordHash:       nil,
		Role:               domain.AccountInternal,
		Handle:             prep.handle,
		MustChangePassword: false,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, domain.ErrEmailTaken
		}
		return nil, fmt.Errorf("invite: user: %w", err)
	}
	row, err := q.CreateUserInternal(ctx, store.CreateUserInternalParams{
		UserID:         user.ID,
		FirstName:      prep.first,
		LastName:       prep.last,
		Address:        strPtr(strings.TrimSpace(in.Address)),
		Province:       strPtr(strings.TrimSpace(in.Province)),
		City:           strPtr(strings.TrimSpace(in.City)),
		District:       strPtr(strings.TrimSpace(in.District)),
		WhatsappNumber: prep.wa,
		Active:         true,
	})
	if err != nil {
		return nil, fmt.Errorf("invite: user_internal: %w", err)
	}
	slugs, err := assignRoles(ctx, q, row.ID, actor.UserID, prep.roles)
	if err != nil {
		return nil, err
	}
	view := userInternalView(row, user, slugs)
	if err := mutationLog(ctx, q, actor.UserID, "invite", "users", row.ID, in.Reason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "invite"); err != nil {
		return nil, err
	}
	return &view, nil
}

func assignRoles(ctx context.Context, q *store.Queries, userInternalID, assignedBy uuid.UUID, roles []store.Role) ([]string, error) {
	slugs := make([]string, 0, len(roles))
	for _, role := range roles {
		if _, err := q.InsertUserRole(ctx, store.InsertUserRoleParams{
			UserInternalID: userInternalID,
			RoleID:         role.ID,
			AssignedBy:     &assignedBy,
		}); err != nil {
			return nil, fmt.Errorf("invite: role: %w", err)
		}
		slugs = append(slugs, role.Slug)
	}
	return slugs, nil
}

func (s *PortalService) PatchUserInternal(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, in PatchUserInternalInput, requestID, ip string) (*UserInternalView, error) {
	if err := s.requireReady(in.Reason); err != nil {
		return nil, err
	}
	cur, user, err := s.loadUserInternalPair(ctx, id, "patch user_internal")
	if err != nil {
		return nil, err
	}
	if in.Active != nil && !*in.Active {
		if err := s.guardLastGodAdmin(ctx, id); err != nil {
			return nil, err
		}
	}
	fields, err := applyInternalPatch(cur, internalPatch{
		FirstName:      in.FirstName,
		LastName:       in.LastName,
		Address:        in.Address,
		Province:       in.Province,
		City:           in.City,
		District:       in.District,
		WhatsappNumber: in.WhatsappNumber,
		Active:         in.Active,
	})
	if err != nil {
		return nil, err
	}
	return s.saveUserInternal(ctx, actor, cur, user, fields, in.Reason, requestID, ip)
}

func (s *PortalService) loadUserInternalPair(ctx context.Context, id uuid.UUID, wrap string) (store.UserInternal, store.User, error) {
	cur, err := s.db.Queries.GetUserInternalByID(ctx, id)
	if err != nil {
		return store.UserInternal{}, store.User{}, mapNoRows(err, wrap+": load")
	}
	user, err := s.db.Queries.GetUserByID(ctx, cur.UserID)
	if err != nil {
		return store.UserInternal{}, store.User{}, fmt.Errorf("%s: user: %w", wrap, err)
	}
	return cur, user, nil
}

func (s *PortalService) saveUserInternal(
	ctx context.Context,
	actor domain.PortalPrincipal,
	cur store.UserInternal,
	user store.User,
	fields store.UpdateUserInternalParams,
	reason, requestID, ip string,
) (*UserInternalView, error) {
	tx, q, err := s.begin(ctx, "patch user_internal")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdateUserInternal(ctx, fields)
	if err != nil {
		return nil, fmt.Errorf("patch user_internal: update: %w", err)
	}
	roles, err := liveRoleSlugs(ctx, q, updated.ID)
	if err != nil {
		return nil, fmt.Errorf("patch user_internal: roles: %w", err)
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "users", updated.ID, reason, requestID, ip, userInternalView(cur, user, roles), userInternalView(updated, user, roles)); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "patch user_internal"); err != nil {
		return nil, err
	}
	view := userInternalView(updated, user, roles)
	return &view, nil
}

func (s *PortalService) SoftDeleteUserInternal(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*UserInternalView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, user, err := s.loadUserInternalPair(ctx, id, "delete user_internal")
	if err != nil {
		return nil, err
	}
	if err := s.guardLastGodAdmin(ctx, id); err != nil {
		return nil, err
	}
	return s.removeUserInternal(ctx, actor, cur, user, reason, requestID, ip)
}

func (s *PortalService) removeUserInternal(ctx context.Context, actor domain.PortalPrincipal, cur store.UserInternal, user store.User, reason, requestID, ip string) (*UserInternalView, error) {
	tx, q, err := s.begin(ctx, "delete user_internal")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	deleted, err := q.SoftDeleteUserInternal(ctx, cur.ID)
	if err != nil {
		return nil, mapNoRows(err, "delete user_internal")
	}
	roles, err := liveRoleSlugs(ctx, q, deleted.ID)
	if err != nil {
		return nil, fmt.Errorf("delete user_internal: roles: %w", err)
	}
	if err := mutationLog(ctx, q, actor.UserID, "delete", "users", deleted.ID, reason, requestID, ip, userInternalView(cur, user, roles), userInternalView(deleted, user, roles)); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "delete user_internal"); err != nil {
		return nil, err
	}
	view := userInternalView(deleted, user, roles)
	return &view, nil
}

func liveRoleSlugs(ctx context.Context, q *store.Queries, id uuid.UUID) ([]string, error) {
	roles, err := q.ListLiveRoleSlugsForUserInternal(ctx, id)
	if err != nil {
		return nil, err
	}
	return nonempty(roles), nil
}

func (s *PortalService) ListUserInternalRoles(ctx context.Context, id uuid.UUID) ([]RoleView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if _, err := s.db.Queries.GetUserInternalByID(ctx, id); err != nil {
		return nil, mapNoRows(err, "list user roles")
	}
	assigned, err := s.db.Queries.ListLiveUserRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("list user roles: %w", err)
	}
	items := make([]RoleView, 0, len(assigned))
	for _, ur := range assigned {
		role, err := s.db.Queries.GetRoleByID(ctx, ur.RoleID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return nil, fmt.Errorf("list user roles: role: %w", err)
		}
		view, err := s.roleView(ctx, s.db.Queries, role)
		if err != nil {
			return nil, err
		}
		items = append(items, view)
	}
	return items, nil
}

func (s *PortalService) ReplaceUserInternalRoles(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason string, roleIDs []uuid.UUID, requestID, ip string) ([]RoleView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	desired, err := s.loadRolesByIDs(ctx, s.db.Queries, roleIDs)
	if err != nil {
		return nil, err
	}
	if err := s.guardRoleReplace(ctx, actor, id, desired); err != nil {
		return nil, err
	}
	return s.saveUserRoles(ctx, actor, id, desired, reason, requestID, ip)
}

func (s *PortalService) guardRoleReplace(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, desired []store.Role) error {
	if _, err := s.db.Queries.GetUserInternalByID(ctx, id); err != nil {
		return mapNoRows(err, "replace user roles: load")
	}
	if err := requireGodAdminToAssignGod(actor, desired); err != nil {
		return err
	}
	if hasRole(desired, domain.RoleGodAdmin) {
		return nil
	}
	hasGod, err := s.db.Queries.UserInternalHasLiveGodAdmin(ctx, id)
	if err != nil {
		return fmt.Errorf("replace user roles: god_admin: %w", err)
	}
	if hasGod {
		return s.guardLastGodAdmin(ctx, id)
	}
	return nil
}

func hasRole(roles []store.Role, slug string) bool {
	for _, role := range roles {
		if role.Slug == slug {
			return true
		}
	}
	return false
}

func (s *PortalService) saveUserRoles(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, desired []store.Role, reason, requestID, ip string) ([]RoleView, error) {
	tx, q, err := s.begin(ctx, "replace user roles")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := syncUserRoles(ctx, q, id, actor.UserID, desired); err != nil {
		return nil, err
	}
	items := make([]RoleView, 0, len(desired))
	for _, role := range desired {
		view, err := s.roleView(ctx, q, role)
		if err != nil {
			return nil, err
		}
		items = append(items, view)
	}
	if err := mutationLog(ctx, q, actor.UserID, "assign_role", "users", id, reason, requestID, ip, nil, items); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "replace user roles"); err != nil {
		return nil, err
	}
	return items, nil
}

func syncUserRoles(ctx context.Context, q *store.Queries, id, assignedBy uuid.UUID, desired []store.Role) error {
	live, err := q.ListLiveUserRoles(ctx, id)
	if err != nil {
		return fmt.Errorf("replace user roles: list: %w", err)
	}
	desiredSet := map[uuid.UUID]store.Role{}
	for _, role := range desired {
		desiredSet[role.ID] = role
	}
	liveSet := map[uuid.UUID]store.UserRole{}
	for _, ur := range live {
		liveSet[ur.RoleID] = ur
		if _, ok := desiredSet[ur.RoleID]; ok {
			continue
		}
		if _, err := q.SoftDeleteUserRole(ctx, ur.ID); err != nil {
			return fmt.Errorf("replace user roles: soft-delete: %w", err)
		}
	}
	for _, role := range desired {
		if _, ok := liveSet[role.ID]; ok {
			continue
		}
		if _, err := q.InsertUserRole(ctx, store.InsertUserRoleParams{
			UserInternalID: id,
			RoleID:         role.ID,
			AssignedBy:     &assignedBy,
		}); err != nil {
			return fmt.Errorf("replace user roles: insert: %w", err)
		}
	}
	return nil
}

func (s *PortalService) userInternalViewByRow(ctx context.Context, q *store.Queries, row store.UserInternal) (UserInternalView, error) {
	user, err := q.GetUserByID(ctx, row.UserID)
	if err != nil {
		return UserInternalView{}, fmt.Errorf("user_internal view: user: %w", err)
	}
	roles, err := liveRoleSlugs(ctx, q, row.ID)
	if err != nil {
		return UserInternalView{}, fmt.Errorf("user_internal view: roles: %w", err)
	}
	return userInternalView(row, user, roles), nil
}

func (s *PortalService) loadRolesByIDs(ctx context.Context, q *store.Queries, ids []uuid.UUID) ([]store.Role, error) {
	return loadByIDs(ctx, ids, q.GetRoleByID, "load role")
}

func (s *PortalService) guardLastGodAdmin(ctx context.Context, userInternalID uuid.UUID) error {
	has, err := s.db.Queries.UserInternalHasLiveGodAdmin(ctx, userInternalID)
	if err != nil {
		return fmt.Errorf("last god_admin: %w", err)
	}
	if !has {
		return nil
	}
	n, err := s.db.Queries.CountLiveGodAdminAssignments(ctx)
	if err != nil {
		return fmt.Errorf("last god_admin: count: %w", err)
	}
	if n <= 1 {
		return domain.ErrLastGodAdmin
	}
	return nil
}

func requireGodAdminToAssignGod(actor domain.PortalPrincipal, roles []store.Role) error {
	if actor.Bypass {
		return nil
	}
	if hasRole(roles, domain.RoleGodAdmin) {
		return domain.ErrForbidden
	}
	return nil
}

func optionalWhatsApp(raw string) (*string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	norm, err := domain.NormalizeWhatsApp(raw)
	if err != nil {
		return nil, err
	}
	return &norm, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
