package domain

import (
	"strings"
	"unicode"
)

var (
	ErrInvalidWhatsApp       = NewAppError(400, "validation", "whatsapp must be a +62 number")
	ErrInvalidArtistWhatsApp = NewAppError(400, "validation", "whatsapp must be a valid number")
)

func NormalizeWhatsApp(raw string) (string, error) {
	s := compactWhatsApp(raw)
	if s == "" {
		return "", nil
	}
	normalized, ok := indonesianE164(s)
	if !ok {
		return "", ErrInvalidWhatsApp
	}
	return validIndonesianWhatsApp(normalized)
}

func indonesianE164(s string) (string, bool) {
	switch {
	case strings.HasPrefix(s, "+62"):
		return s, true
	case strings.HasPrefix(s, "62"):
		return "+" + s, true
	case strings.HasPrefix(s, "08"):
		return "+62" + s[1:], true
	case strings.HasPrefix(s, "8"):
		return "+62" + s, true
	default:
		return "", false
	}
}

func validIndonesianWhatsApp(s string) (string, error) {
	rest := strings.TrimPrefix(s, "+62")
	if rest == "" || rest[0] == '0' || len(rest) < 8 || len(rest) > 13 {
		return "", ErrInvalidWhatsApp
	}
	for _, r := range rest {
		if !unicode.IsDigit(r) {
			return "", ErrInvalidWhatsApp
		}
	}
	return "+62" + rest, nil
}

func NormalizeArtistWhatsApp(raw string) (string, error) {
	s := compactWhatsApp(raw)
	if s == "" {
		return "", nil
	}
	if indonesianWhatsApp(s) {
		got, err := NormalizeWhatsApp(raw)
		if err != nil {
			return "", ErrInvalidArtistWhatsApp
		}
		return got, nil
	}
	return normalizeE164WhatsApp(s)
}

func compactWhatsApp(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsDigit(r) || r == '+' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func indonesianWhatsApp(s string) bool {
	return strings.HasPrefix(s, "+62") ||
		strings.HasPrefix(s, "62") ||
		strings.HasPrefix(s, "08") ||
		strings.HasPrefix(s, "8")
}

func normalizeE164WhatsApp(s string) (string, error) {
	if !strings.HasPrefix(s, "+") {
		return "", ErrInvalidArtistWhatsApp
	}
	digits := strings.TrimPrefix(s, "+")
	if len(digits) < 8 || len(digits) > 15 || digits[0] == '0' {
		return "", ErrInvalidArtistWhatsApp
	}
	for _, r := range digits {
		if !unicode.IsDigit(r) {
			return "", ErrInvalidArtistWhatsApp
		}
	}
	return "+" + digits, nil
}
