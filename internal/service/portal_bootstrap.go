package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) SeedGodAdmin(ctx context.Context, rawEmail string) (created bool, err error) {
	email, role, handle, skip, err := s.godAdminSeedTarget(ctx, rawEmail)
	if err != nil || skip {
		return false, err
	}
	return s.insertGodAdmin(ctx, email, role, handle)
}

func (s *PortalService) godAdminSeedTarget(ctx context.Context, rawEmail string) (email string, role store.Role, handle string, skip bool, err error) {
	if !domain.LooksLikeEmail(rawEmail) {
		return "", store.Role{}, "", false, domain.ErrInvalidEmail
	}
	if err := s.requireDB(); err != nil {
		return "", store.Role{}, "", false, err
	}
	n, err := s.db.Queries.CountLiveGodAdminAssignments(ctx)
	if err != nil {
		return "", store.Role{}, "", false, fmt.Errorf("seed god_admin: count: %w", err)
	}
	if n > 0 {
		return "", store.Role{}, "", true, nil
	}
	email = domain.CanonicalEmail(rawEmail)
	if _, err := s.db.Queries.GetUserByEmail(ctx, email); err == nil {
		return "", store.Role{}, "", false, domain.ErrEmailTaken
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", store.Role{}, "", false, fmt.Errorf("seed god_admin: email: %w", err)
	}
	role, err = s.db.Queries.GetRoleBySlug(ctx, domain.RoleGodAdmin)
	if err != nil {
		return "", store.Role{}, "", false, fmt.Errorf("seed god_admin: role: %w", err)
	}
	handle, err = s.uniqueInternalHandle(ctx, domain.HandleFromEmail(email))
	if err != nil {
		return "", store.Role{}, "", false, err
	}
	return email, role, handle, false, nil
}

func (s *PortalService) insertGodAdmin(ctx context.Context, email string, role store.Role, handle string) (bool, error) {
	tx, q, err := s.begin(ctx, "seed god_admin")
	if err != nil {
		return false, err
	}
	defer rollback(ctx, tx)
	user, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:              email,
		PasswordHash:       nil,
		Role:               domain.AccountInternal,
		Handle:             handle,
		MustChangePassword: false,
	})
	if err != nil {
		return false, fmt.Errorf("seed god_admin: user: %w", err)
	}
	ui, err := q.CreateUserInternal(ctx, store.CreateUserInternalParams{
		UserID:         user.ID,
		FirstName:      "God",
		LastName:       "Admin",
		Address:        nil,
		Province:       nil,
		City:           nil,
		District:       nil,
		WhatsappNumber: nil,
		Active:         true,
	})
	if err != nil {
		return false, fmt.Errorf("seed god_admin: user_internal: %w", err)
	}
	if _, err := q.InsertUserRole(ctx, store.InsertUserRoleParams{
		UserInternalID: ui.ID,
		RoleID:         role.ID,
		AssignedBy:     nil,
	}); err != nil {
		return false, fmt.Errorf("seed god_admin: assign: %w", err)
	}
	if err := commit(ctx, tx, "seed god_admin"); err != nil {
		return false, err
	}
	return true, nil
}

func (s *PortalService) uniqueInternalHandle(ctx context.Context, base string) (string, error) {
	if !domain.ValidHandle(base) {
		base = "internal"
	}
	for i := 0; i < 1000; i++ {
		h := base
		if i > 0 {
			suffix := fmt.Sprintf("%d", i)
			if len(base)+len(suffix) > 32 {
				h = base[:32-len(suffix)] + suffix
			} else {
				h = base + suffix
			}
		}
		h = domain.CanonicalHandle(h)
		if _, err := s.db.Queries.GetUserByHandle(ctx, h); errors.Is(err, pgx.ErrNoRows) {
			return h, nil
		} else if err != nil {
			return "", fmt.Errorf("internal handle: %w", err)
		}
	}
	return "", fmt.Errorf("internal handle: no unique handle for %s", strings.TrimSpace(base))
}
