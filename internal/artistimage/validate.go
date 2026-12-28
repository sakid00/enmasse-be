package artistimage

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"

	_ "golang.org/x/image/webp"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	KindProfile  = "profile"
	KindPassport = "passport"
	KindStock    = "stock"

	MinBytes  = 50 * 1024
	MaxBytes  = 5 * 1024 * 1024
	MaxPixels = 6000

	profileMinSide    = 1080
	passportMinLong   = 1200
	passportMinShort  = 800
	passportNumberMax = 32
)

type Info struct {
	ContentType string
	Ext         string
	Width       int
	Height      int
}

func Validate(kind string, raw []byte) (Info, error) {
	if err := checkSize(raw); err != nil {
		return Info{}, err
	}
	info, err := decodeInfo(raw)
	if err != nil {
		return Info{}, err
	}
	if err := checkPixels(kind, info.Width, info.Height); err != nil {
		return Info{}, err
	}
	return info, nil
}

func NormalizePassportNumber(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) > passportNumberMax {
		return "", domain.NewAppError(http.StatusBadRequest, "validation", "passport number must be 32 characters or fewer")
	}
	return trimmed, nil
}

func NeedsPassport(nationality string) bool {
	trimmed := strings.TrimSpace(nationality)
	return trimmed != "" && !strings.EqualFold(trimmed, "Indonesia")
}

func checkSize(raw []byte) error {
	n := len(raw)
	if n < MinBytes {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be at least 50 KiB")
	}
	if n > MaxBytes {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be 5 MiB or smaller")
	}
	return nil
}

func decodeInfo(raw []byte) (Info, error) {
	contentType, ext, err := detectType(raw)
	if err != nil {
		return Info{}, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return Info{}, domain.NewAppError(http.StatusBadRequest, "validation", "file must be a JPEG, PNG, or WebP image")
	}
	return Info{ContentType: contentType, Ext: ext, Width: cfg.Width, Height: cfg.Height}, nil
}

func detectType(raw []byte) (string, string, error) {
	switch {
	case len(raw) >= 3 && raw[0] == 0xff && raw[1] == 0xd8 && raw[2] == 0xff:
		return "image/jpeg", "jpg", nil
	case len(raw) >= 8 && bytes.Equal(raw[:8], []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}):
		return "image/png", "png", nil
	case len(raw) >= 12 && bytes.Equal(raw[:4], []byte("RIFF")) && bytes.Equal(raw[8:12], []byte("WEBP")):
		return "image/webp", "webp", nil
	default:
		return "", "", domain.NewAppError(http.StatusBadRequest, "validation", "file must be a JPEG, PNG, or WebP image")
	}
}

func checkPixels(kind string, width, height int) error {
	if width <= 0 || height <= 0 {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be a JPEG, PNG, or WebP image")
	}
	if width > MaxPixels || height > MaxPixels {
		return domain.NewAppError(http.StatusBadRequest, "validation", "image must be 6000 pixels or smaller on each side")
	}
	if kind == KindPassport {
		return checkPassportPixels(width, height)
	}
	if kind == KindStock {
		return nil
	}
	if width < profileMinSide || height < profileMinSide {
		return domain.NewAppError(http.StatusBadRequest, "validation", "profile photo must be at least 1080 by 1080 pixels")
	}
	return nil
}

func checkPassportPixels(width, height int) error {
	longSide, shortSide := width, height
	if height > width {
		longSide, shortSide = height, width
	}
	if longSide < passportMinLong || shortSide < passportMinShort {
		return domain.NewAppError(http.StatusBadRequest, "validation", "passport photo must be at least 1200 by 800 pixels")
	}
	return nil
}

func ObjectKey(artistID, kind, ext string) string {
	folder := "profile"
	if kind == KindPassport {
		folder = "passport"
	}
	return fmt.Sprintf("artists/%s/%s/%s.%s", artistID, folder, uuid.NewString(), ext)
}

func StockObjectKey(eventID, artistID, ext string) string {
	return fmt.Sprintf("events/%s/artists/%s/stock/%s.%s", eventID, artistID, uuid.NewString(), ext)
}

func TradingTermsObjectKey(eventID string) string {
	return fmt.Sprintf("events/%s/trading-terms/%s.pdf", eventID, uuid.NewString())
}
