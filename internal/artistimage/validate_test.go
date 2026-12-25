package artistimage_test

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"testing"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/domain"
)

func TestValidateProfilePhoto(t *testing.T) {
	t.Parallel()
	ok := jpegBytes(t, 1080, 1080, 90)
	info, err := artistimage.Validate(artistimage.KindProfile, ok)
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "image/jpeg" || info.Width != 1080 || info.Height != 1080 {
		t.Fatalf("got %+v", info)
	}

	small := jpegBytes(t, 800, 800, 90)
	if _, err := artistimage.Validate(artistimage.KindProfile, small); err == nil {
		t.Fatal("low-res profile photo must fail")
	}

	tinyFile := jpegBytes(t, 1080, 1080, 10)
	if len(tinyFile) >= artistimage.MinBytes {
		t.Skip("compressed fixture was not small enough")
	}
	if _, err := artistimage.Validate(artistimage.KindProfile, tinyFile); err == nil {
		t.Fatal("undersized file must fail")
	}
}

func TestValidatePassportPhoto(t *testing.T) {
	t.Parallel()
	ok := jpegBytes(t, 1200, 800, 90)
	if _, err := artistimage.Validate(artistimage.KindPassport, ok); err != nil {
		t.Fatal(err)
	}
	portrait := jpegBytes(t, 800, 1200, 90)
	if _, err := artistimage.Validate(artistimage.KindPassport, portrait); err != nil {
		t.Fatal(err)
	}
	low := jpegBytes(t, 1000, 800, 90)
	if _, err := artistimage.Validate(artistimage.KindPassport, low); err == nil {
		t.Fatal("low-res passport photo must fail")
	}
}

func TestValidateStockPhoto(t *testing.T) {
	t.Parallel()
	ok := jpegBytes(t, 800, 800, 90)
	if len(ok) < artistimage.MinBytes {
		t.Skip("compressed fixture was not large enough")
	}
	info, err := artistimage.Validate(artistimage.KindStock, ok)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 800 || info.Height != 800 {
		t.Fatalf("got %+v", info)
	}
}

func TestValidateRejectsUnknownBytes(t *testing.T) {
	t.Parallel()
	raw := bytes.Repeat([]byte("not-an-image"), 5000)
	_, err := artistimage.Validate(artistimage.KindProfile, raw)
	app, ok := domain.IsAppError(err)
	if !ok || app.Status != 400 {
		t.Fatalf("got %v", err)
	}
}

func TestPassportNumberAndNationality(t *testing.T) {
	t.Parallel()
	got, err := artistimage.NormalizePassportNumber("  AB123  ")
	if err != nil || got != "AB123" {
		t.Fatalf("got %q %v", got, err)
	}
	if _, err := artistimage.NormalizePassportNumber(string(bytes.Repeat([]byte("A"), 33))); err == nil {
		t.Fatal("long passport number must fail")
	}
	if artistimage.NeedsPassport("Indonesia") || artistimage.NeedsPassport(" indonesia ") {
		t.Fatal("Indonesia does not need a passport")
	}
	if !artistimage.NeedsPassport("Japan") {
		t.Fatal("other nationality needs a passport")
	}
}

func jpegBytes(t *testing.T, width, height, quality int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 80, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
