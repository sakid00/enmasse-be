package domain

const (
	OTPSignup         = "signup"
	OTPClaim          = "claim"
	OTPReset          = "reset"
	OTPVerify         = "verify"
	OTPPasswordChange = "password_change"
	OTPBanking        = "banking"
)

func ParseOTPPurpose(raw string) (string, error) {
	switch raw {
	case OTPSignup, OTPClaim, OTPReset, OTPVerify, OTPPasswordChange, OTPBanking:
		return raw, nil
	default:
		return "", ErrOTPPurpose
	}
}
