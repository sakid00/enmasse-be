package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) StartPasswordChange(
	ctx context.Context,
	actor domain.PortalPrincipal,
	current, next string,
) error {
	if err := s.checkPasswordChange(ctx, actor, current, next); err != nil {
		return err
	}
	_, err := s.SendPortalOTP(ctx, actor, domain.OTPPasswordChange)
	return err
}

func (s *PortalService) ChangePassword(
	ctx context.Context,
	actor domain.PortalPrincipal,
	current, next, code string,
) error {
	if err := s.checkPasswordChange(ctx, actor, current, next); err != nil {
		return err
	}
	if err := s.consumeSignedInOTP(ctx, actor, domain.OTPPasswordChange, code); err != nil {
		return err
	}
	if err := s.writeChangedPassword(ctx, actor, next); err != nil {
		return err
	}
	s.logPasswordChange(ctx, actor)
	return nil
}

func (s *PortalService) checkPasswordChange(
	ctx context.Context,
	actor domain.PortalPrincipal,
	current, next string,
) error {
	if len(next) < portalPasswordMin {
		return domain.ErrWeakPortalPassword
	}
	if err := s.requireAuthDB(); err != nil {
		return err
	}
	ok, err := s.currentPasswordMatches(ctx, actor, current)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrCurrentPassword
	}
	return nil
}

func (s *PortalService) currentPasswordMatches(
	ctx context.Context,
	actor domain.PortalPrincipal,
	current string,
) (bool, error) {
	hash, err := s.portalPasswordHash(ctx, actor)
	if err != nil {
		return false, err
	}
	if hash == nil {
		return false, nil
	}
	return auth.Verify(*hash, current), nil
}

func (s *PortalService) portalPasswordHash(
	ctx context.Context,
	actor domain.PortalPrincipal,
) (*string, error) {
	if actor.CuratorID != uuid.Nil {
		row, err := s.db.Queries.GetExternalCuratorAuth(ctx, actor.CuratorID)
		if err != nil {
			return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal change password curator")
		}
		return row.PasswordHash, nil
	}
	if actor.UserID == uuid.Nil {
		return nil, domain.ErrUnauthorized
	}
	user, err := s.db.Queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal change password user")
	}
	return user.PasswordHash, nil
}

func (s *PortalService) writeChangedPassword(
	ctx context.Context,
	actor domain.PortalPrincipal,
	password string,
) error {
	hash, err := auth.Hash(password)
	if err != nil {
		return fmt.Errorf("portal change password: hash: %w", err)
	}
	if actor.CuratorID != uuid.Nil {
		return s.writeCuratorPassword(ctx, actor.CuratorID, hash)
	}
	return s.writeUserPassword(ctx, actor.UserID, hash)
}

func (s *PortalService) writeCuratorPassword(ctx context.Context, id uuid.UUID, hash string) error {
	if err := s.db.Queries.SetCuratorPassword(ctx, store.SetCuratorPasswordParams{
		ID:           id,
		PasswordHash: &hash,
	}); err != nil {
		return fmt.Errorf("portal change password curator: %w", err)
	}
	return nil
}

func (s *PortalService) writeUserPassword(ctx context.Context, id uuid.UUID, hash string) error {
	if id == uuid.Nil {
		return domain.ErrUnauthorized
	}
	if err := s.db.Queries.SetPassword(ctx, store.SetPasswordParams{
		ID:                 id,
		PasswordHash:       &hash,
		MustChangePassword: false,
	}); err != nil {
		return fmt.Errorf("portal change password: %w", err)
	}
	return nil
}
