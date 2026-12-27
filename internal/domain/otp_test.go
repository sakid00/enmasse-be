package domain

import "testing"

func TestParseOTPPurpose(t *testing.T) {
	t.Parallel()
	purposes := []string{
		OTPSignup,
		OTPClaim,
		OTPReset,
		OTPVerify,
		OTPPasswordChange,
		OTPBanking,
	}
	for _, purpose := range purposes {
		got, err := ParseOTPPurpose(purpose)
		if err != nil || got != purpose {
			t.Fatalf("%s: got %q err=%v", purpose, got, err)
		}
	}
	if _, err := ParseOTPPurpose("login"); err != ErrOTPPurpose {
		t.Fatalf("got %v", err)
	}
}
