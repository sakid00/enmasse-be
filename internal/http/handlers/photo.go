package handlers

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	photoFormMemory = 6 << 20
	pdfFormMemory   = 11 << 20
)

func readPhotoUpload(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, photoFormMemory)
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
	}
	return readPhotoPart(reader)
}

func readPhotoPart(reader *multipart.Reader) ([]byte, error) {
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
		}
		if err != nil {
			return nil, photoUploadReadError(err)
		}
		raw, found, err := photoPartBytes(part)
		if err != nil {
			return nil, err
		}
		if found {
			return raw, nil
		}
	}
}

func photoPartBytes(part *multipart.Part) ([]byte, bool, error) {
	if part.FormName() != "file" {
		return nil, false, part.Close()
	}
	raw, readErr := io.ReadAll(io.LimitReader(part, artistimage.MaxBytes+1))
	closeErr := part.Close()
	if readErr != nil {
		return nil, false, photoUploadReadError(readErr)
	}
	if closeErr != nil {
		return nil, false, closeErr
	}
	if len(raw) > artistimage.MaxBytes {
		return nil, false, domain.NewAppError(http.StatusBadRequest, "validation", "file must be 5 MiB or smaller")
	}
	return raw, true, nil
}

func photoUploadReadError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be 5 MiB or smaller")
	}
	return domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
}

func writePhoto(w http.ResponseWriter, contentType string, body []byte) {
	w.Header().Set("Content-Type", photoContentType(contentType))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, bytes.NewReader(body)); err != nil {
		return
	}
}

func photoContentType(contentType string) string {
	switch contentType {
	case "image/jpeg", "image/png", "image/webp":
		return contentType
	default:
		return "application/octet-stream"
	}
}

func writePDF(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", "inline")
	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, bytes.NewReader(body)); err != nil {
		return
	}
}

type termsUpload struct {
	File   []byte
	Reason string
}

func readTermsUpload(w http.ResponseWriter, r *http.Request) (termsUpload, error) {
	r.Body = http.MaxBytesReader(w, r.Body, pdfFormMemory)
	reader, err := r.MultipartReader()
	if err != nil {
		return termsUpload{}, domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
	}
	return readTermsParts(reader)
}

func readTermsParts(reader *multipart.Reader) (termsUpload, error) {
	var out termsUpload
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return finishTermsUpload(out)
		}
		if err != nil {
			return termsUpload{}, pdfUploadReadError(err)
		}
		if err := readTermsPart(part, &out); err != nil {
			return termsUpload{}, err
		}
	}
}

func readTermsPart(part *multipart.Part, out *termsUpload) error {
	raw, readErr := io.ReadAll(io.LimitReader(part, termsPartLimit(part.FormName())))
	closeErr := part.Close()
	if readErr != nil {
		return pdfUploadReadError(readErr)
	}
	if closeErr != nil {
		return closeErr
	}
	return assignTermsPart(part.FormName(), raw, out)
}

func termsPartLimit(name string) int64 {
	if name == "reason" {
		return 2001
	}
	return int64(artistimage.PDFMaxBytes + 1)
}

func assignTermsPart(name string, raw []byte, out *termsUpload) error {
	switch name {
	case "file":
		if len(raw) > artistimage.PDFMaxBytes {
			return domain.NewAppError(http.StatusBadRequest, "validation", "file must be 10 MiB or smaller")
		}
		out.File = raw
	case "reason":
		out.Reason = string(raw)
	}
	return nil
}

func finishTermsUpload(out termsUpload) (termsUpload, error) {
	if len(out.File) == 0 {
		return termsUpload{}, domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
	}
	return out, nil
}

func pdfUploadReadError(err error) error {
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return domain.NewAppError(http.StatusBadRequest, "validation", "file must be 10 MiB or smaller")
	}
	return domain.NewAppError(http.StatusBadRequest, "validation", "file is required")
}
