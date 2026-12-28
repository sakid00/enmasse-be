package artistimage

import (
	"bytes"
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	PDFMaxBytes = 10 * 1024 * 1024
	pdfMagic    = "%PDF"
)

func ValidatePDF(raw []byte) error {
	if len(raw) == 0 {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
	}
	if len(raw) > PDFMaxBytes {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be 10 MiB or smaller")
	}
	if len(raw) < len(pdfMagic) || !bytes.Equal(raw[:len(pdfMagic)], []byte(pdfMagic)) {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be a PDF")
	}
	return nil
}
