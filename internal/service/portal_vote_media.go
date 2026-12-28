package service

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	openCallPDFMaxBytes = 100 << 20
	openCallPDFTimeout  = 60 * time.Second
	openCallPDFHops     = 5
)

var errPDFRedirectHost = errors.New("pdf redirect host")

type pdfHTTP interface {
	Do(req *http.Request) (*http.Response, error)
}

func (s *PortalService) EventRegisteredArtistPhoto(ctx context.Context, eventID, artistID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.registeredDetail(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if err := rosterArtist(details, artistID); err != nil {
		return nil, err
	}
	return s.ArtistPhoto(ctx, artistID, artistimage.KindProfile)
}

func (s *PortalService) EventOpenCallApplication(ctx context.Context, eventID, applicationID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if _, err := s.openCallDetail(ctx, eventID); err != nil {
		return nil, err
	}
	raw, err := s.openCallApplicationURL(ctx, eventID, applicationID)
	if err != nil {
		return nil, err
	}
	return fetchApplicationPDF(ctx, openCallPDFClient(), raw)
}

func (s *PortalService) CurationArtistPhoto(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID) (*ArtistPhotoFile, error) {
	details, err := s.curationMediaDetail(ctx, actor, eventID, artistID)
	if err != nil {
		return nil, err
	}
	if details.UsesOpenCall {
		return nil, errRegisteredUnused
	}
	return s.ArtistPhoto(ctx, artistID, artistimage.KindProfile)
}

func (s *PortalService) CurationApplicationPDF(ctx context.Context, actor domain.PortalPrincipal, eventID, applicationID uuid.UUID) (*ArtistPhotoFile, error) {
	details, err := s.curationMediaDetail(ctx, actor, eventID, applicationID)
	if err != nil {
		return nil, err
	}
	if !details.UsesOpenCall {
		return nil, errOpenCallUnused
	}
	raw, err := s.openCallApplicationURL(ctx, details.EventListID, applicationID)
	if err != nil {
		return nil, err
	}
	return fetchApplicationPDF(ctx, openCallPDFClient(), raw)
}

func (s *PortalService) curationMediaDetail(ctx context.Context, actor domain.PortalPrincipal, eventID, candidateID uuid.UUID) (store.EventDetail, error) {
	if err := s.requireDB(); err != nil {
		return store.EventDetail{}, err
	}
	if err := s.rejectUnassignedCurator(ctx, actor, eventID); err != nil {
		return store.EventDetail{}, err
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return store.EventDetail{}, err
	}
	if err := s.curationMediaCandidate(ctx, actor, details, candidateID); err != nil {
		return store.EventDetail{}, err
	}
	return details, nil
}

func (s *PortalService) curationMediaCandidate(ctx context.Context, actor domain.PortalPrincipal, details store.EventDetail, candidateID uuid.UUID) error {
	if err := s.knownCandidate(ctx, details, candidateID); err != nil {
		return mediaUnknown(err)
	}
	if !shortlistOnly(actor, ballotKind(details.Phase), details) {
		return nil
	}
	return mediaUnknown(s.onShortlist(ctx, details.ID, candidateID))
}

func rosterArtist(details store.EventDetail, artistID uuid.UUID) error {
	return mediaUnknown(knownRegistered(details.PhaseSteps, artistID))
}

func mediaUnknown(err error) error {
	if errors.Is(err, errUnknownApplication) {
		return domain.ErrNotFound
	}
	return err
}

func (s *PortalService) openCallApplicationURL(ctx context.Context, eventListID, applicationID uuid.UUID) (string, error) {
	if s.jc == nil {
		return "", domain.ErrUnavailable
	}
	list, err := s.jc.ListOpenCall(ctx, eventListID.String())
	if err != nil {
		return "", err
	}
	want := applicationID.String()
	for _, item := range list.Items {
		if item.ID != want {
			continue
		}
		raw := strings.TrimSpace(deref(item.ApplicationURL))
		if raw == "" {
			return "", domain.ErrNotFound
		}
		return raw, nil
	}
	return "", domain.ErrNotFound
}

func openCallPDFClient() *http.Client {
	return &http.Client{
		Timeout:       openCallPDFTimeout,
		CheckRedirect: checkPDFRedirect,
	}
}

func checkPDFRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= openCallPDFHops {
		return errPDFRedirectHost
	}
	if len(via) == 0 {
		return nil
	}
	if !samePDFHost(via[0].URL, req.URL) {
		return errPDFRedirectHost
	}
	return nil
}

func samePDFHost(from, to *url.URL) bool {
	if from == nil || to == nil {
		return false
	}
	return strings.EqualFold(from.Host, to.Host)
}

func parsePDFURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return nil, domain.ErrNotFound
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, domain.ErrNotFound
	}
	return parsed, nil
}

func fetchApplicationPDF(ctx context.Context, client pdfHTTP, raw string) (*ArtistPhotoFile, error) {
	parsed, err := parsePDFURL(raw)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, domain.ErrNotFound
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, pdfFetchError(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusNotFound {
		return nil, domain.ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		return nil, domain.ErrUnavailable
	}
	body, err := readPDFBody(res.Body)
	if err != nil {
		return nil, err
	}
	return &ArtistPhotoFile{Body: body, ContentType: "application/pdf"}, nil
}

func pdfFetchError(err error) error {
	if errors.Is(err, errPDFRedirectHost) {
		return domain.ErrNotFound
	}
	return domain.ErrUnavailable
}

func readPDFBody(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, openCallPDFMaxBytes+1))
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if len(raw) > openCallPDFMaxBytes {
		return nil, domain.ErrNotFound
	}
	if !bytes.HasPrefix(raw, []byte("%PDF")) {
		return nil, domain.ErrNotFound
	}
	return raw, nil
}
