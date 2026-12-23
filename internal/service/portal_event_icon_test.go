package service

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
)

func TestCleanEventIcon(t *testing.T) {
	t.Parallel()
	if got, err := cleanEventIcon("  "); err != nil || got != nil {
		t.Fatalf("empty icon: %v %#v", err, got)
	}
	png20 := tinyPNG(t, 20, 20)
	got, err := cleanEventIcon(base64.StdEncoding.EncodeToString(png20))
	if err != nil || !bytes.Equal(got, png20) {
		t.Fatalf("20x20: %v %d", err, len(got))
	}
	if _, err := cleanEventIcon(base64.StdEncoding.EncodeToString(tinyPNG(t, 21, 20))); err != errEventIcon {
		t.Fatalf("wrong size: %v", err)
	}
	if _, err := cleanEventIcon("not-a-png"); err != errEventIcon {
		t.Fatalf("garbage: %v", err)
	}
}

func tinyPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
