package service

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) PutEventTradingTerms(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, raw []byte, reason, requestID, ip string) (*EventView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := s.allowEventWrite(ctx, actor, eventID, domain.PermEventDetailsUpdate); err != nil {
		return nil, err
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return nil, mapNoRows(err, "portal event details")
	}
	key, err := s.storeTradingTermsPDF(ctx, eventID, raw)
	if err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal event trading terms")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.UpdateEventTradingTerms(ctx, store.UpdateEventTradingTermsParams{
		EventListID:     eventID,
		TradingTermsKey: key,
	})
	if err != nil {
		return nil, err
	}
	if err := q.SoftDeleteTradingTermAgreementsByEvent(ctx, eventID); err != nil {
		return nil, err
	}
	after := map[string]string{"changed": "tradingTerms"}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_details", row.ID, reason, requestID, ip, map[string]string{"tradingTermsKey": details.TradingTermsKey}, after); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal event trading terms"); err != nil {
		return nil, err
	}
	return s.eventViewAfterWrite(ctx, actor, eventID)
}

func (s *PortalService) storeTradingTermsPDF(ctx context.Context, eventID uuid.UUID, raw []byte) (string, error) {
	if err := artistimage.ValidatePDF(raw); err != nil {
		return "", err
	}
	if s.media == nil || !s.media.Configured() {
		return "", domain.NewAppError(http.StatusServiceUnavailable, "media_unavailable", "media unavailable")
	}
	key := artistimage.TradingTermsObjectKey(eventID.String())
	if err := s.media.Put(ctx, key, "application/pdf", raw); err != nil {
		return "", err
	}
	return key, nil
}

func (s *PortalService) EventTradingTerms(ctx context.Context, eventID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return nil, mapNoRows(err, "portal event details")
	}
	file, err := s.readStoredMedia(ctx, details.TradingTermsKey)
	if err != nil {
		return nil, err
	}
	file.ContentType = "application/pdf"
	return file, nil
}

func (s *PortalService) ArtistTradingTerms(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	return s.EventTradingTerms(ctx, eventID)
}

func (s *PortalService) AgreeArtistTradingTerms(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, requestID, ip string) (*ArtistProductList, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	if err := s.requireArtistOnboarding(ctx, actor); err != nil {
		return nil, err
	}
	event, err := s.db.Queries.GetEventList(ctx, eventID)
	if err != nil {
		return nil, mapNoRows(err, "portal artist event list")
	}
	if event.Status != "planned" && event.Status != "running" {
		return nil, errArtistEvent
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return nil, mapNoRows(err, "portal event details")
	}
	if strings.TrimSpace(details.TradingTermsKey) == "" {
		return nil, errTermsMissing
	}
	if err := s.saveTradingTermAgreement(ctx, actor, eventID, details.TradingTermsKey, requestID, ip); err != nil {
		return nil, err
	}
	return s.ArtistProducts(ctx, actor, eventID)
}

func (s *PortalService) saveTradingTermAgreement(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, termsKey, requestID, ip string) error {
	current, err := s.db.Queries.GetLiveTradingTermAgreement(ctx, store.GetLiveTradingTermAgreementParams{
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
	})
	if err == nil && current.TermsKey == termsKey {
		return nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	tx, q, err := s.begin(ctx, "portal artist trading terms")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err == nil {
		if delErr := q.SoftDeleteLiveTradingTermAgreement(ctx, store.SoftDeleteLiveTradingTermAgreementParams{
			EventListID: eventID,
			ArtistID:    actor.ArtistID,
		}); delErr != nil {
			return delErr
		}
	}
	row, err := q.CreateTradingTermAgreement(ctx, store.CreateTradingTermAgreementParams{
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
		TermsKey:    termsKey,
	})
	if err != nil {
		return err
	}
	after := map[string]string{"termsKey": termsKey}
	if err := mutationLog(ctx, q, actor.UserID, "create", "event_trading_term_agreements", row.ID, artistSelfReason, requestID, ip, nil, after); err != nil {
		return err
	}
	return commit(ctx, tx, "portal artist trading terms")
}

func (s *PortalService) artistTradingTermsState(ctx context.Context, eventID, artistID uuid.UUID) (bool, bool, error) {
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return false, false, mapNoRows(err, "portal event details")
	}
	key := strings.TrimSpace(details.TradingTermsKey)
	if key == "" {
		return false, false, nil
	}
	row, err := s.db.Queries.GetLiveTradingTermAgreement(ctx, store.GetLiveTradingTermAgreementParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return true, row.TermsKey == key, nil
}

func (s *PortalService) requireTradingTermsAgreed(ctx context.Context, eventID, artistID uuid.UUID) error {
	uploaded, agreed, err := s.artistTradingTermsState(ctx, eventID, artistID)
	if err != nil {
		return err
	}
	if !uploaded {
		return errTermsMissing
	}
	if !agreed {
		return errTermsAgree
	}
	return nil
}
