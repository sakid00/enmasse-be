package service_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sakid00/enmasse-be/internal/config"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/mail"
	"github.com/sakid00/enmasse-be/internal/service"
	"github.com/sakid00/enmasse-be/internal/turnstile"
)

func testPortal(t *testing.T) *service.PortalService {
	t.Helper()
	cfg := &config.Config{
		TurnstileSecret: config.DummyTurnstileSecret,
		JWTAccessSecret: "test-access-secret-32-bytes-minxx",
		JWTIssuer:       "https://api.enmasse.id",
		JWTPortalExpiry: time.Hour,
	}
	authSvc := service.NewAuthService(nil, cfg, turnstile.New(cfg), mail.Log{}, nil)
	return service.NewPortalService(nil, cfg, authSvc, mail.Log{})
}

func TestPortalLoginRequiresTurnstile(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.Login(context.Background(), "ada@enmasse.id", "password15chars", "", "", "")
	if err != domain.ErrTurnstileRequired {
		t.Fatalf("got %v", err)
	}
}

func TestPortalLoginNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.Login(context.Background(), "ada@enmasse.id", "password15chars", "ok", "", "")
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestPortalSetPasswordMinLength(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "short1!")
	if err != domain.ErrWeakPortalPassword {
		t.Fatalf("got %v", err)
	}
}

func TestPortalSetPasswordNeedsNumberAndSpecial(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password"); err != domain.ErrWeakPortalPassword {
		t.Fatalf("letters: %v", err)
	}
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password1"); err != domain.ErrWeakPortalPassword {
		t.Fatalf("no special: %v", err)
	}
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password!"); err != domain.ErrWeakPortalPassword {
		t.Fatalf("no number: %v", err)
	}
	long := strings.Repeat("a", 71) + "1!"
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", long); err != domain.ErrWeakPortalPassword {
		t.Fatalf("too long: %v", err)
	}
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password1!"); err != domain.ErrUnavailable {
		t.Fatalf("valid password should reach the store check, got %v", err)
	}
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password1."); err != domain.ErrWeakPortalPassword {
		t.Fatalf("disallowed special: %v", err)
	}
	if err := svc.SetPassword(context.Background(), "ada@enmasse.id", "123456", "password1!."); err != domain.ErrWeakPortalPassword {
		t.Fatalf("mixed specials: %v", err)
	}
}

func TestClassifyPortalEmail(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		found       bool
		hasPassword bool
		want        string
	}{
		{name: "missing user", want: service.EmailAvailable},
		{name: "in db no password", found: true, want: service.EmailUnclaimed},
		{name: "in db with password", found: true, hasPassword: true, want: service.EmailRegistered},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := service.ClassifyPortalEmail(tc.found, tc.hasPassword)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestPortalEmailStatusInvalidEmail(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.EmailStatus(context.Background(), "not-an-email")
	if err != domain.ErrInvalidEmail {
		t.Fatalf("got %v", err)
	}
}

func TestPortalEmailStatusNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.EmailStatus(context.Background(), "ada@enmasse.id")
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestPortalForgotPasswordAlwaysOK(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	if err := svc.ForgotPassword(context.Background(), "not-an-email"); err != nil {
		t.Fatalf("got %v", err)
	}
}

func TestPortalForgotPasswordNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	if err := svc.ForgotPassword(context.Background(), "ada@enmasse.id"); err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestPortalResetPasswordMinLength(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.ResetPassword(context.Background(), "ada@enmasse.id", "123456", "short1!")
	if err != domain.ErrWeakPortalPassword {
		t.Fatalf("got %v", err)
	}
}

func TestPortalResetPasswordInvalidEmail(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.ResetPassword(context.Background(), "not-an-email", "123456", "password1!")
	if err != domain.ErrInvalidOTP {
		t.Fatalf("got %v", err)
	}
}

func TestPortalResendOTPRejectsSignup(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.ResendOTP(context.Background(), "ada@enmasse.id", domain.OTPSignup)
	if err != domain.ErrOTPPurpose {
		t.Fatalf("got %v", err)
	}
}

func TestPortalResendOTPRejectsSignedInPurposes(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	for _, purpose := range []string{domain.OTPPasswordChange, domain.OTPBanking} {
		_, err := svc.ResendOTP(context.Background(), "ada@enmasse.id", purpose)
		if err != domain.ErrOTPPurpose {
			t.Fatalf("%s: got %v", purpose, err)
		}
	}
}

func TestSendPortalOTPRejectsPublicPurpose(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.SendPortalOTP(context.Background(), domain.PortalPrincipal{}, domain.OTPReset)
	if err != domain.ErrOTPPurpose {
		t.Fatalf("got %v", err)
	}
}

func TestSendPortalOTPBankingRequiresArtist(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.SendPortalOTP(context.Background(), domain.PortalPrincipal{}, domain.OTPBanking)
	if err != domain.ErrForbidden {
		t.Fatalf("got %v", err)
	}
}

func TestSendPortalOTPNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.SendPortalOTP(context.Background(), domain.PortalPrincipal{}, domain.OTPPasswordChange)
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestStartPasswordChangeMinLength(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.StartPasswordChange(context.Background(), domain.PortalPrincipal{}, "current-password", "short1!")
	if err != domain.ErrWeakPortalPassword {
		t.Fatalf("got %v", err)
	}
}

func TestStartPasswordChangeNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.StartPasswordChange(context.Background(), domain.PortalPrincipal{}, "current-password", "password1!")
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestChangePasswordRequiresOTP(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	err := svc.ChangePassword(context.Background(), domain.PortalPrincipal{}, "current-password", "password1!", "")
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestPutArtistBankingRequiresOTP(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.PutArtistBanking(context.Background(), domain.PortalPrincipal{}, service.ArtistBankingInput{}, "", "")
	if err != domain.ErrOTPRequired {
		t.Fatalf("got %v", err)
	}
}

func TestPortalResendOTPClaimBadEmailOK(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	out, err := svc.ResendOTP(context.Background(), "not-an-email", domain.OTPClaim)
	if err != nil {
		t.Fatalf("got %v", err)
	}
	if out == nil || !out.OK {
		t.Fatalf("got %+v", out)
	}
}

func TestPortalResendOTPNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.ResendOTP(context.Background(), "ada@enmasse.id", domain.OTPClaim)
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestPatchOwnProfileRequiresReason(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.PatchOwnProfile(context.Background(), domain.PortalPrincipal{}, service.PatchOwnProfileInput{}, "", "")
	ae, ok := domain.IsAppError(err)
	if !ok || ae.Code != "validation" {
		t.Fatalf("got %v", err)
	}
}

func TestSeedGodAdminInvalidEmail(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.SeedGodAdmin(context.Background(), "not-an-email")
	if err != domain.ErrInvalidEmail {
		t.Fatalf("got %v", err)
	}
}

func TestSeedGodAdminNeedsStore(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.SeedGodAdmin(context.Background(), "ada@enmasse.id")
	if err != domain.ErrUnavailable {
		t.Fatalf("got %v", err)
	}
}

func TestInviteRequiresReason(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.InviteUserInternal(context.Background(), domain.PortalPrincipal{}, service.InviteInternalInput{
		Email:     "budi@enmasse.id",
		FirstName: "Budi",
		LastName:  "Santoso",
	}, "", "")
	ae, ok := domain.IsAppError(err)
	if !ok || ae.Code != "validation" {
		t.Fatalf("got %v", err)
	}
}

func TestCreateRoleRequiresReason(t *testing.T) {
	t.Parallel()
	svc := testPortal(t)
	_, err := svc.CreateRole(context.Background(), domain.PortalPrincipal{}, "", "ticketing", "Ticketing", "", "", "")
	ae, ok := domain.IsAppError(err)
	if !ok || ae.Code != "validation" {
		t.Fatalf("got %v", err)
	}
}
