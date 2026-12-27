package service

import (
	"context"
	"log/slog"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func (s *PortalService) SendPortalOTP(
	ctx context.Context,
	actor domain.PortalPrincipal,
	purpose string,
) (*OTPResendResult, error) {
	parsed, err := domain.ParseOTPPurpose(purpose)
	if err != nil {
		return nil, err
	}
	if err := allowSignedInOTP(actor, parsed); err != nil {
		return nil, err
	}
	if err := s.requireAuthDB(); err != nil {
		return nil, err
	}
	email, err := s.portalOTPEmail(ctx, actor)
	if err != nil {
		return nil, err
	}
	if err := s.auth.issueOTP(ctx, email, parsed); err != nil {
		return nil, err
	}
	return &OTPResendResult{OK: true}, nil
}

func allowSignedInOTP(actor domain.PortalPrincipal, purpose string) error {
	switch purpose {
	case domain.OTPPasswordChange:
		return nil
	case domain.OTPBanking:
		if actor.ArtistID == uuid.Nil {
			return domain.ErrForbidden
		}
		return nil
	default:
		return domain.ErrOTPPurpose
	}
}

func (s *PortalService) portalOTPEmail(ctx context.Context, actor domain.PortalPrincipal) (string, error) {
	if actor.CuratorID != uuid.Nil {
		row, err := s.db.Queries.GetExternalCuratorAuth(ctx, actor.CuratorID)
		if err != nil {
			return "", mapNoRowsAs(err, domain.ErrUnauthorized, "portal otp curator")
		}
		return domain.CanonicalEmail(deref(row.Email)), nil
	}
	if actor.UserID == uuid.Nil {
		return "", domain.ErrUnauthorized
	}
	user, err := s.db.Queries.GetUserByID(ctx, actor.UserID)
	if err != nil {
		return "", mapNoRowsAs(err, domain.ErrUnauthorized, "portal otp user")
	}
	return domain.CanonicalEmail(user.Email), nil
}

func (s *PortalService) consumeSignedInOTP(
	ctx context.Context,
	actor domain.PortalPrincipal,
	purpose, code string,
) error {
	if err := s.requireAuthDB(); err != nil {
		return err
	}
	email, err := s.portalOTPEmail(ctx, actor)
	if err != nil {
		return err
	}
	if err := s.auth.consumeOTP(ctx, email, purpose, code); err != nil {
		return mapSignedInOTP(err)
	}
	return nil
}

func mapSignedInOTP(err error) error {
	if err == domain.ErrInvalidOTP {
		return domain.ErrSignedInOTP
	}
	return err
}

func (s *PortalService) logPasswordChange(ctx context.Context, actor domain.PortalPrincipal) {
	var userID *uuid.UUID
	if actor.UserID != uuid.Nil {
		id := actor.UserID
		userID = &id
	}
	if err := WriteActivity(ctx, s.db.Queries, ActivityInput{
		UserID:     userID,
		Action:     "update",
		ObjectType: "auth",
		After:      []byte(`{"changed":"password"}`),
	}); err != nil {
		slog.Error("portal password change activity", "err", err)
	}
}
