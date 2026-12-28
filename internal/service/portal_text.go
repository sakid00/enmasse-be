package service

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	portalPasswordMin      = 8
	portalPasswordMax      = 72
	portalPasswordSpecials = "!@#$%^&*()-_=+[]{}"
	portalEmailMax         = 254
	portalNameMax          = 100
	portalAddressMax       = 300
	portalPlaceMax         = 100
	portalBioMax           = 5000
	portalReasonMax        = 500
	portalEventNameMax     = 120
	portalRoleNameMax      = 100
	portalDescMax          = 2000
	portalBankMax          = 120
	portalAccountMax       = 40
	portalHandleMax        = 64
	portalWebsiteMax       = 300
	portalStockNameMax     = 120
	portalWhatsAppMax      = 20
	portalSwiftMax         = 20
	portalIBANMax          = 40
	portalCurrencyMax      = 10
)

func errField(msg string) error {
	return domain.NewAppError(http.StatusBadRequest, "validation", msg)
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}

func cleanPortalText(raw string, max int, required bool, emptyMsg string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		if required {
			return "", errField(emptyMsg)
		}
		return "", nil
	}
	if hasControl(s) {
		return "", errField("invalid characters")
	}
	if utf8.RuneCountInString(s) > max {
		return "", errField("value is too long")
	}
	return s, nil
}

func cleanOptionalPtr(in *string, max int) (*string, error) {
	if in == nil {
		return nil, nil
	}
	s, err := cleanPortalText(*in, max, false, "")
	if err != nil {
		return nil, err
	}
	return strPtr(s), nil
}

func checkPortalPassword(password string) error {
	if !portalPasswordLengthOK(password) || !portalPasswordClassOK(password) {
		return domain.ErrWeakPortalPassword
	}
	return nil
}

func portalPasswordLengthOK(password string) bool {
	return len(password) <= portalPasswordMax && utf8.RuneCountInString(password) >= portalPasswordMin
}

func portalPasswordClassOK(password string) bool {
	return passwordHasDigit(password) && passwordHasSpecial(password) && passwordCharsOK(password)
}

func passwordHasDigit(password string) bool {
	for i := 0; i < len(password); i++ {
		if password[i] >= '0' && password[i] <= '9' {
			return true
		}
	}
	return false
}

func passwordHasSpecial(password string) bool {
	for i := 0; i < len(password); i++ {
		if passwordSpecial(password[i]) {
			return true
		}
	}
	return false
}

func passwordCharsOK(password string) bool {
	for i := 0; i < len(password); i++ {
		c := password[i]
		if !asciiLetterOrDigit(c) && !passwordSpecial(c) {
			return false
		}
	}
	return true
}

func passwordSpecial(c byte) bool {
	return strings.ContainsRune(portalPasswordSpecials, rune(c))
}

func asciiLetterOrDigit(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func validOTPCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := 0; i < len(code); i++ {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}
