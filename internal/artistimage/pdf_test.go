package artistimage_test

import (
	"bytes"
	"testing"

	"github.com/sakid00/enmasse-be/internal/artistimage"
)

func TestValidatePDF(t *testing.T) {
	t.Parallel()
	if err := artistimage.ValidatePDF([]byte("%PDF-1.4\n")); err != nil {
		t.Fatal(err)
	}
	if err := artistimage.ValidatePDF([]byte("not-a-pdf")); err == nil {
		t.Fatal("non-pdf must fail")
	}
	tooBig := append([]byte("%PDF"), bytes.Repeat([]byte("a"), artistimage.PDFMaxBytes)...)
	if err := artistimage.ValidatePDF(tooBig); err == nil {
		t.Fatal("oversized pdf must fail")
	}
}
