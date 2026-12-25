package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/artistimage"
	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) PutArtistProductPhoto(ctx context.Context, actor domain.PortalPrincipal, eventID, productID uuid.UUID, raw []byte, requestID, ip string) (*StockItemView, error) {
	if err := s.requireArtistEventOpen(ctx, actor, eventID); err != nil {
		return nil, err
	}
	cur, err := s.ownStockItem(ctx, actor.ArtistID, eventID, productID)
	if err != nil {
		return nil, err
	}
	key, err := s.storeStockPhoto(ctx, eventID, actor.ArtistID, raw)
	if err != nil {
		return nil, err
	}
	clean := StockItemInput{
		Category:    cur.Category,
		SubCategory: cur.SubCategory,
		ItemName:    cur.ItemName,
		Description: cur.Description,
		PhotoURL:    key,
	}
	tx, q, err := s.begin(ctx, "portal artist product photo")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := s.syncFamilyMedia(ctx, q, eventID, actor.ArtistID, clean, key); err != nil {
		return nil, err
	}
	row, err := q.GetEventStockItem(ctx, productID)
	if err != nil {
		return nil, err
	}
	view := stockItemView(row)
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_stock_items", row.ID, artistSelfReason, requestID, ip, stockItemView(cur), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal artist product photo"); err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) storeStockPhoto(ctx context.Context, eventID, artistID uuid.UUID, raw []byte) (string, error) {
	info, err := artistimage.Validate(artistimage.KindStock, raw)
	if err != nil {
		return "", err
	}
	if s.media == nil || !s.media.Configured() {
		return "", domain.NewAppError(http.StatusServiceUnavailable, "media_unavailable", "media unavailable")
	}
	key := artistimage.StockObjectKey(eventID.String(), artistID.String(), info.Ext)
	if err := s.media.Put(ctx, key, info.ContentType, raw); err != nil {
		return "", err
	}
	return key, nil
}

func (s *PortalService) ArtistProductPhoto(ctx context.Context, actor domain.PortalPrincipal, eventID, productID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	row, err := s.ownStockItem(ctx, actor.ArtistID, eventID, productID)
	if err != nil {
		return nil, err
	}
	return s.readStoredMedia(ctx, row.PhotoUrl)
}

func (s *PortalService) EventArtistProductPhoto(ctx context.Context, eventID, artistID, productID uuid.UUID) (*ArtistPhotoFile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.requireRoster(ctx, eventID); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetEventStockItem(ctx, productID)
	if err != nil {
		return nil, mapNoRows(err, "portal event artist product")
	}
	if row.ArtistID != artistID || row.EventListID != eventID {
		return nil, domain.ErrNotFound
	}
	return s.readStoredMedia(ctx, row.PhotoUrl)
}

func (s *PortalService) withFamilyMedia(ctx context.Context, eventID, artistID uuid.UUID, in StockItemInput) (StockItemInput, error) {
	in.Category = strings.TrimSpace(in.Category)
	in.SubCategory = strings.TrimSpace(in.SubCategory)
	in.ItemName = strings.TrimSpace(in.ItemName)
	in.Description = strings.TrimSpace(in.Description)
	rows, err := s.db.Queries.ListEventStockItems(ctx, store.ListEventStockItemsParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err != nil {
		return StockItemInput{}, err
	}
	for _, row := range rows {
		item := stockItemView(row)
		if !sameStockFamily(item, in) {
			continue
		}
		if strings.TrimSpace(in.PhotoURL) == "" && strings.TrimSpace(row.PhotoUrl) != "" {
			in.PhotoURL = row.PhotoUrl
		}
		if strings.TrimSpace(in.Description) == "" && strings.TrimSpace(row.Description) != "" {
			in.Description = row.Description
		}
		if strings.TrimSpace(in.PhotoURL) != "" && strings.TrimSpace(in.Description) != "" {
			return in, nil
		}
	}
	return in, nil
}

func (s *PortalService) syncFamilyMedia(ctx context.Context, q *store.Queries, eventID, artistID uuid.UUID, in StockItemInput, photoURL string) error {
	return q.UpdateEventStockFamilyMedia(ctx, store.UpdateEventStockFamilyMediaParams{
		EventListID: eventID,
		ArtistID:    artistID,
		Category:    in.Category,
		SubCategory: in.SubCategory,
		ItemName:    in.ItemName,
		PhotoUrl:    photoURL,
		Description: in.Description,
	})
}

func (s *PortalService) readStoredMedia(ctx context.Context, stored string) (*ArtistPhotoFile, error) {
	if strings.TrimSpace(stored) == "" {
		return nil, domain.ErrNotFound
	}
	if s.media == nil {
		return nil, domain.ErrNotFound
	}
	key := s.media.KeyFromStored(stored)
	if key == "" {
		return nil, domain.ErrNotFound
	}
	obj, err := s.media.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	return &ArtistPhotoFile{Body: obj.Body, ContentType: obj.ContentType}, nil
}
