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

type ArtistPhotoFile struct {
	Body        []byte
	ContentType string
}

func (s *PortalService) PutArtistSelfPhoto(ctx context.Context, actor domain.PortalPrincipal, kind string, raw []byte, requestID, ip string) (*ArtistSelfProfile, error) {
	artist, user, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return nil, err
	}
	updated, err := s.saveArtistPhoto(ctx, actor, artist, kind, raw, artistSelfReason, requestID, ip)
	if err != nil {
		return nil, err
	}
	view, err := s.artistSelfProfileView(ctx, updated, user)
	if err != nil {
		return nil, err
	}
	return &view, nil
}

func (s *PortalService) ArtistSelfPhoto(ctx context.Context, actor domain.PortalPrincipal, kind string) (*ArtistPhotoFile, error) {
	artist, _, err := s.loadSelfArtist(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.readArtistPhoto(ctx, artist, kind)
}

func (s *PortalService) ArtistPhoto(ctx context.Context, artistID uuid.UUID, kind string) (*ArtistPhotoFile, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	artist, err := s.db.Queries.GetArtistByID(ctx, artistID)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrNotFound, "portal artist")
	}
	return s.readArtistPhoto(ctx, artist, kind)
}

func (s *PortalService) saveArtistPhoto(ctx context.Context, actor domain.PortalPrincipal, artist store.Artist, kind string, raw []byte, reason, requestID, ip string) (store.Artist, error) {
	info, err := artistimage.Validate(kind, raw)
	if err != nil {
		return store.Artist{}, err
	}
	if s.media == nil || !s.media.Configured() {
		return store.Artist{}, domain.NewAppError(http.StatusServiceUnavailable, "media_unavailable", "media unavailable")
	}
	key := artistimage.ObjectKey(artist.ID.String(), kind, info.Ext)
	if err := s.media.Put(ctx, key, info.ContentType, raw); err != nil {
		return store.Artist{}, err
	}
	stored := key
	if kind == artistimage.KindProfile {
		stored = s.media.PublicURL(key)
	}
	return s.persistArtistPhoto(ctx, actor, artist, kind, stored, reason, requestID, ip)
}

func (s *PortalService) persistArtistPhoto(
	ctx context.Context,
	actor domain.PortalPrincipal,
	artist store.Artist,
	kind, stored, reason, requestID, ip string,
) (store.Artist, error) {
	tx, q, err := s.begin(ctx, "portal artist photo")
	if err != nil {
		return store.Artist{}, err
	}
	defer rollback(ctx, tx)
	updated, err := writeArtistPhotoURL(ctx, q, artist.ID, kind, stored)
	if err != nil {
		return store.Artist{}, err
	}
	after := map[string]string{"changed": photoChangeName(kind)}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artists", artist.ID, reason, requestID, ip, map[string]string{"changed": photoChangeName(kind)}, after); err != nil {
		return store.Artist{}, err
	}
	if err := q.ResetArtistEventReviews(ctx, artist.ID); err != nil {
		return store.Artist{}, err
	}
	if err := commit(ctx, tx, "portal artist photo"); err != nil {
		return store.Artist{}, err
	}
	return updated, nil
}

func writeArtistPhotoURL(ctx context.Context, q *store.Queries, artistID uuid.UUID, kind, stored string) (store.Artist, error) {
	value := strPtr(stored)
	if kind == artistimage.KindPassport {
		return q.UpdateArtistPassportPhotoURL(ctx, store.UpdateArtistPassportPhotoURLParams{ID: artistID, PassportPhotoUrl: value})
	}
	return q.UpdateArtistPhotoURL(ctx, store.UpdateArtistPhotoURLParams{ID: artistID, PhotoUrl: value})
}

func photoChangeName(kind string) string {
	if kind == artistimage.KindPassport {
		return "passportPhoto"
	}
	return "profilePhoto"
}

func (s *PortalService) readArtistPhoto(ctx context.Context, artist store.Artist, kind string) (*ArtistPhotoFile, error) {
	stored := deref(artist.PhotoUrl)
	if kind == artistimage.KindPassport {
		stored = deref(artist.PassportPhotoUrl)
	}
	if strings.TrimSpace(stored) == "" {
		return nil, domain.ErrNotFound
	}
	if s.media != nil {
		if key := s.media.KeyFromStored(stored); key != "" {
			obj, err := s.media.Get(ctx, key)
			if err != nil {
				return nil, err
			}
			return &ArtistPhotoFile{Body: obj.Body, ContentType: obj.ContentType}, nil
		}
	}
	return nil, domain.ErrNotFound
}

func ArtistPhotoKind(kind string) (string, error) {
	switch kind {
	case artistimage.KindProfile, artistimage.KindPassport:
		return kind, nil
	default:
		return "", domain.NewAppError(http.StatusBadRequest, "validation", "unknown photo kind")
	}
}
