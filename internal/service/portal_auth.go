package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/passwrap"
	"github.com/sakid00/enmasse-be/internal/store"
)

type PortalSession struct {
	AccessToken string   `json:"accessToken"`
	ExpiresIn   int      `json:"expiresIn"`
	User        UserView `json:"user"`
}

func (s *PortalService) PasswordPublicJWK() (passwrap.PublicJWK, error) {
	if s == nil || s.auth == nil {
		return passwrap.PublicJWK{}, domain.ErrUnavailable
	}
	return s.auth.PasswordPublicJWK()
}

func (s *PortalService) UnwrapPassword(plain, cipher string) (string, error) {
	if s == nil || s.auth == nil {
		return "", domain.ErrUnavailable
	}
	return s.auth.UnwrapPassword(plain, cipher)
}

func ClassifyPortalEmail(found, hasPassword bool) string {
	if !found {
		return EmailAvailable
	}
	if !hasPassword {
		return EmailUnclaimed
	}
	return EmailRegistered
}

func (s *PortalService) EmailStatus(ctx context.Context, raw string) (*EmailStatus, error) {
	if !domain.LooksLikeEmail(raw) {
		return nil, domain.ErrInvalidEmail
	}
	if s == nil || s.db == nil {
		return nil, domain.ErrUnavailable
	}
	email := domain.CanonicalEmail(raw)
	user, err := s.db.Queries.GetUserByEmail(ctx, email)
	if err == nil {
		return s.userEmailStatus(ctx, user)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("portal email status: %w", err)
	}
	return s.curatorEmailStatus(ctx, email)
}

func (s *PortalService) curatorEmailStatus(ctx context.Context, email string) (*EmailStatus, error) {
	row, err := s.db.Queries.GetExternalCuratorByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return &EmailStatus{Status: EmailAvailable}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("portal curator email status: %w", err)
	}
	return &EmailStatus{Status: ClassifyPortalEmail(true, row.PasswordHash != nil)}, nil
}

func (s *PortalService) Login(ctx context.Context, email, password, turnstileToken, remoteIP, requestID string) (*PortalSession, error) {
	if s == nil || s.auth == nil {
		return nil, domain.ErrUnavailable
	}
	if err := s.auth.turnstile.Verify(ctx, turnstileToken, remoteIP); err != nil {
		return nil, err
	}
	user, err := s.authenticatePortal(ctx, email, password)
	if err == nil {
		return s.finishLogin(ctx, user, email, remoteIP, requestID)
	}
	if err != domain.ErrUnauthorized {
		return nil, err
	}
	return s.loginCurator(ctx, email, password, remoteIP, requestID)
}

func (s *PortalService) finishLogin(ctx context.Context, user store.User, email, remoteIP, requestID string) (*PortalSession, error) {
	sess, err := s.portalSession(user)
	if err != nil {
		return nil, err
	}
	s.logLogin(ctx, &user.ID, "login_success", domain.CanonicalEmail(email), remoteIP, requestID)
	return sess, nil
}

func (s *PortalService) loginCurator(ctx context.Context, email, password, remoteIP, requestID string) (*PortalSession, error) {
	sess, err := s.curatorLogin(ctx, email, password)
	if err == nil {
		s.logLogin(ctx, nil, "login_success", domain.CanonicalEmail(email), remoteIP, requestID)
		return sess, nil
	}
	if err == domain.ErrUnauthorized {
		s.logLogin(ctx, nil, "login_fail", email, remoteIP, requestID)
	}
	return nil, err
}

func (s *PortalService) curatorLogin(ctx context.Context, email, password string) (*PortalSession, error) {
	if !domain.LooksLikeEmail(email) || s.db == nil || s.cfg == nil {
		return nil, domain.ErrUnauthorized
	}
	row, err := s.db.Queries.GetExternalCuratorByEmail(ctx, domain.CanonicalEmail(email))
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrUnauthorized, "portal curator login")
	}
	if row.PasswordHash == nil || !auth.Verify(*row.PasswordHash, password) {
		return nil, domain.ErrUnauthorized
	}
	return s.curatorSession(row.ID, deref(row.Email))
}

func (s *PortalService) curatorSession(id uuid.UUID, email string) (*PortalSession, error) {
	ttl := s.cfg.JWTPortalExpiry
	if ttl <= 0 {
		ttl = time.Hour
	}
	tok, err := auth.MintCuratorAccess(s.cfg.JWTAccessSecret, s.cfg.JWTIssuer, id.String(), ttl)
	if err != nil {
		return nil, fmt.Errorf("mint curator access: %w", err)
	}
	return &PortalSession{
		AccessToken: tok,
		ExpiresIn:   int(ttl.Seconds()),
		User: UserView{
			ID:            id.String(),
			Email:         email,
			Role:          domain.RoleCurator,
			EmailVerified: true,
		},
	}, nil
}

func (s *PortalService) authenticatePortal(ctx context.Context, email, password string) (store.User, error) {
	if !domain.LooksLikeEmail(email) {
		return store.User{}, domain.ErrUnauthorized
	}
	if s.db == nil {
		return store.User{}, domain.ErrUnavailable
	}
	user, err := s.db.Queries.GetUserByEmail(ctx, domain.CanonicalEmail(email))
	if err != nil {
		return store.User{}, mapNoRowsAs(err, domain.ErrUnauthorized, "portal login")
	}
	if user.PasswordHash == nil || !auth.Verify(*user.PasswordHash, password) {
		return store.User{}, domain.ErrUnauthorized
	}
	if user.Role == domain.AccountInternal {
		if _, err := s.LoadPortal(ctx, user.ID); err != nil {
			return store.User{}, domain.ErrUnauthorized
		}
		return user, nil
	}
	if user.Role == domain.RoleArtist {
		if _, err := s.LoadArtist(ctx, user.ID); err != nil {
			return store.User{}, domain.ErrUnauthorized
		}
		return user, nil
	}
	return store.User{}, domain.ErrUnauthorized
}

func (s *PortalService) ForgotPassword(ctx context.Context, rawEmail string) error {
	if !domain.LooksLikeEmail(rawEmail) {
		return nil
	}
	if s == nil || s.auth == nil || s.db == nil {
		return domain.ErrUnavailable
	}
	email := domain.CanonicalEmail(rawEmail)
	user, err := s.db.Queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.auth.sendPublicOTP(ctx, email, domain.OTPReset)
	}
	if err != nil {
		return fmt.Errorf("portal forgot password: %w", err)
	}
	if !s.canReset(ctx, user) {
		slog.Info("portal forgot password skipped", "email", email)
		return nil
	}
	return s.auth.issueOTP(ctx, email, domain.OTPReset)
}

func (s *PortalService) ResetPassword(ctx context.Context, rawEmail, code, password string) error {
	if len(password) < portalPasswordMin {
		return domain.ErrWeakPortalPassword
	}
	if !domain.LooksLikeEmail(rawEmail) {
		return domain.ErrInvalidOTP
	}
	if err := s.requireAuthDB(); err != nil {
		return err
	}
	return s.finishPortalPassword(ctx, domain.CanonicalEmail(rawEmail), code, password, domain.OTPReset, s.canReset, "portal reset password")
}

func (s *PortalService) ResendOTP(ctx context.Context, rawEmail, purpose string) (*OTPResendResult, error) {
	parsed, err := domain.ParseOTPPurpose(purpose)
	if err != nil {
		return nil, err
	}
	if parsed != domain.OTPClaim && parsed != domain.OTPReset {
		return nil, domain.ErrOTPPurpose
	}
	if !domain.LooksLikeEmail(rawEmail) {
		return &OTPResendResult{OK: true}, nil
	}
	if err := s.requireAuthDB(); err != nil {
		return nil, err
	}
	return s.resendPortalOTP(ctx, domain.CanonicalEmail(rawEmail), parsed)
}

func (s *PortalService) resendPortalOTP(ctx context.Context, email, purpose string) (*OTPResendResult, error) {
	ok := &OTPResendResult{OK: true}
	user, err := s.db.Queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.resendCuratorOTP(ctx, email, purpose)
	}
	if err != nil {
		return nil, fmt.Errorf("portal otp resend: %w", err)
	}
	if !s.otpAllowed(ctx, purpose, user) {
		slog.Info("portal otp resend skipped", "email", email, "purpose", purpose)
		return ok, nil
	}
	if err := s.auth.issueOTP(ctx, email, purpose); err != nil {
		return nil, err
	}
	return ok, nil
}

func (s *PortalService) resendCuratorOTP(ctx context.Context, email, purpose string) (*OTPResendResult, error) {
	ok := &OTPResendResult{OK: true}
	row, err := s.db.Queries.GetExternalCuratorByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return ok, nil
	}
	if err != nil {
		return nil, fmt.Errorf("portal curator otp resend: %w", err)
	}
	if !otpMatches(purpose, row.PasswordHash != nil) {
		slog.Info("portal curator otp resend skipped", "email", email, "purpose", purpose)
		return ok, nil
	}
	if err := s.auth.issueOTP(ctx, email, purpose); err != nil {
		return nil, err
	}
	return ok, nil
}

func otpMatches(purpose string, hasPassword bool) bool {
	switch purpose {
	case domain.OTPClaim:
		return !hasPassword
	case domain.OTPReset:
		return hasPassword
	default:
		return false
	}
}

func (s *PortalService) otpAllowed(ctx context.Context, purpose string, user store.User) bool {
	switch purpose {
	case domain.OTPClaim:
		return s.canClaim(ctx, user)
	case domain.OTPReset:
		return s.canReset(ctx, user)
	default:
		return false
	}
}

func (s *PortalService) canClaim(ctx context.Context, user store.User) bool {
	if user.PasswordHash != nil {
		return false
	}
	if user.Role == domain.AccountInternal {
		if _, err := s.db.Queries.GetUserInternalByUserID(ctx, user.ID); err != nil {
			return false
		}
		return true
	}
	if user.Role != domain.RoleArtist {
		return false
	}
	return s.confirmedArtist(ctx, user.ID)
}

func (s *PortalService) canReset(ctx context.Context, user store.User) bool {
	if user.PasswordHash == nil {
		return false
	}
	if user.Role == domain.AccountInternal {
		if _, err := s.LoadPortal(ctx, user.ID); err != nil {
			return false
		}
		return true
	}
	if user.Role != domain.RoleArtist {
		return false
	}
	return s.confirmedArtist(ctx, user.ID)
}

func (s *PortalService) confirmedArtist(ctx context.Context, userID uuid.UUID) bool {
	artist, err := s.db.Queries.GetArtistByUserID(ctx, userID)
	if err != nil {
		return false
	}
	n, err := s.db.Queries.CountLiveEventArtistsByArtist(ctx, artist.ID)
	return err == nil && n > 0
}

func (s *PortalService) userEmailStatus(ctx context.Context, user store.User) (*EmailStatus, error) {
	if user.Role == domain.RoleArtist && !s.confirmedArtist(ctx, user.ID) {
		return &EmailStatus{Status: EmailRegistered}, nil
	}
	return &EmailStatus{Status: ClassifyPortalEmail(true, user.PasswordHash != nil)}, nil
}

func (s *PortalService) SetPassword(ctx context.Context, rawEmail, code, password string) error {
	if len(password) < portalPasswordMin {
		return domain.ErrWeakPortalPassword
	}
	if err := s.requireAuthDB(); err != nil {
		return err
	}
	if !domain.LooksLikeEmail(rawEmail) {
		return domain.ErrInvalidOTP
	}
	return s.finishPortalPassword(ctx, domain.CanonicalEmail(rawEmail), code, password, domain.OTPClaim, s.canClaim, "portal set password")
}

func (s *PortalService) finishPortalPassword(
	ctx context.Context,
	email, code, password, purpose string,
	gate func(context.Context, store.User) bool,
	wrap string,
) error {
	user, err := s.db.Queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.finishCuratorPassword(ctx, email, code, password, purpose)
	}
	if err != nil {
		return mapNoRowsAs(err, domain.ErrInvalidOTP, wrap)
	}
	if !gate(ctx, user) {
		return domain.ErrInvalidOTP
	}
	if err := s.auth.consumeOTP(ctx, email, purpose, code); err != nil {
		return err
	}
	return s.writeVerifiedPassword(ctx, user.ID, password, wrap)
}

func (s *PortalService) finishCuratorPassword(ctx context.Context, email, code, password, purpose string) error {
	row, err := s.db.Queries.GetExternalCuratorByEmail(ctx, email)
	if err != nil {
		return mapNoRowsAs(err, domain.ErrInvalidOTP, "portal curator password")
	}
	if !otpMatches(purpose, row.PasswordHash != nil) {
		return domain.ErrInvalidOTP
	}
	if err := s.auth.consumeOTP(ctx, email, purpose, code); err != nil {
		return err
	}
	hash, err := auth.Hash(password)
	if err != nil {
		return fmt.Errorf("portal curator password: hash: %w", err)
	}
	if err := s.db.Queries.SetCuratorPassword(ctx, store.SetCuratorPasswordParams{
		ID:           row.ID,
		PasswordHash: &hash,
	}); err != nil {
		return fmt.Errorf("portal curator password: update: %w", err)
	}
	return nil
}

func (s *PortalService) writeVerifiedPassword(ctx context.Context, userID uuid.UUID, password, wrap string) error {
	hash, err := auth.Hash(password)
	if err != nil {
		return fmt.Errorf("%s: hash: %w", wrap, err)
	}
	if err := s.db.Queries.SetPassword(ctx, store.SetPasswordParams{
		ID:                 userID,
		PasswordHash:       &hash,
		MustChangePassword: false,
	}); err != nil {
		return fmt.Errorf("%s: update: %w", wrap, err)
	}
	if err := s.db.Queries.MarkEmailVerified(ctx, userID); err != nil {
		return fmt.Errorf("%s: verify: %w", wrap, err)
	}
	return nil
}

func (s *PortalService) portalSession(user store.User) (*PortalSession, error) {
	if s == nil || s.cfg == nil {
		return nil, domain.ErrUnavailable
	}
	ttl := s.cfg.JWTPortalExpiry
	if ttl <= 0 {
		ttl = time.Hour
	}
	var tok string
	var err error
	if user.Role == domain.RoleArtist {
		tok, err = auth.MintArtistPortalAccess(s.cfg.JWTAccessSecret, s.cfg.JWTIssuer, user.ID.String(), ttl)
	} else {
		tok, err = auth.MintPortalAccess(s.cfg.JWTAccessSecret, s.cfg.JWTIssuer, user.ID.String(), ttl)
	}
	if err != nil {
		return nil, fmt.Errorf("mint portal access: %w", err)
	}
	return &PortalSession{
		AccessToken: tok,
		ExpiresIn:   int(ttl.Seconds()),
		User:        userView(user),
	}, nil
}

func (s *PortalService) logLogin(ctx context.Context, userID *uuid.UUID, action, email, ip, requestID string) {
	if s == nil || s.db == nil {
		return
	}
	after, _ := json.Marshal(map[string]string{"email": email})
	if err := WriteActivity(ctx, s.db.Queries, ActivityInput{
		UserID:     userID,
		Action:     action,
		ObjectType: "auth",
		After:      after,
		RequestID:  strPtr(requestID),
		IP:         strPtr(ip),
	}); err != nil {
		slog.Error("portal login activity", "action", action, "err", err)
	}
}
