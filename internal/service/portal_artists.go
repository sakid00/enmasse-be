package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ArtistView struct {
	ID                 string   `json:"id"`
	UserID             string   `json:"userId"`
	Email              string   `json:"email"`
	Handle             string   `json:"handle"`
	FirstName          string   `json:"firstName"`
	LastName           string   `json:"lastName"`
	ArtistName         string   `json:"artistName"`
	PhotoURL           string   `json:"photoUrl"`
	Address            string   `json:"address"`
	Province           string   `json:"province"`
	City               string   `json:"city"`
	District           string   `json:"district"`
	WebsiteURL         string   `json:"websiteUrl"`
	InstagramHandle    string   `json:"instagramHandle"`
	TwitterHandle      string   `json:"twitterHandle"`
	WhatsApp           string   `json:"whatsapp"`
	Bio                string   `json:"bio"`
	Nationality        string   `json:"nationality"`
	ParticipatedEvents []string `json:"participatedEvents"`
	ProfileComplete    bool     `json:"profileComplete"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}

func (s *PortalService) ListArtists(ctx context.Context, page Page) ([]ArtistView, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	total, err := s.db.Queries.CountArtists(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count artists: %w", err)
	}
	rows, err := s.db.Queries.ListArtistsWithUsers(ctx, store.ListArtistsWithUsersParams{
		PageLimit:  page.Limit,
		PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list artists: %w", err)
	}
	out := make([]ArtistView, 0, len(rows))
	for _, row := range rows {
		out = append(out, artistPortalView(row))
	}
	return out, total, nil
}

func (s *PortalService) GetArtist(ctx context.Context, id uuid.UUID) (*ArtistView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetArtistWithUser(ctx, id)
	if err != nil {
		return nil, mapNoRowsAs(err, domain.ErrNotFound, "portal artist")
	}
	view := artistPortalView(store.ListArtistsWithUsersRow(row))
	return &view, nil
}

func (s *PortalService) PatchArtistEvents(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, events []string, reason, requestID, ip string) (*ArtistView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	cur, err := s.GetArtist(ctx, id)
	if err != nil {
		return nil, err
	}
	clean := normalizeEvents(events)
	tx, q, err := s.begin(ctx, "portal artist events")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if _, err := q.UpdateArtistParticipatedEvents(ctx, store.UpdateArtistParticipatedEventsParams{
		ID:                 id,
		ParticipatedEvents: clean,
	}); err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artists", id, reason, requestID, ip, cur.ParticipatedEvents, clean); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetArtist(ctx, id)
}

func artistPortalView(row store.ListArtistsWithUsersRow) ArtistView {
	fields := domain.ProfileFields{
		PhotoURL:        deref(row.PhotoUrl),
		Address:         deref(row.Address),
		Province:        deref(row.Province),
		City:            deref(row.City),
		District:        deref(row.District),
		WebsiteURL:      deref(row.WebsiteUrl),
		InstagramHandle: deref(row.InstagramHandle),
		TwitterHandle:   deref(row.TwitterHandle),
		WhatsApp:        deref(row.Whatsapp),
		Bio:             deref(row.Bio),
	}
	events := row.ParticipatedEvents
	if events == nil {
		events = []string{}
	}
	return ArtistView{
		ID:                 row.ID.String(),
		UserID:             row.UserID.String(),
		Email:              row.Email,
		Handle:             row.Handle,
		FirstName:          row.FirstName,
		LastName:           row.LastName,
		ArtistName:         row.ArtistName,
		PhotoURL:           deref(row.PhotoUrl),
		Address:            deref(row.Address),
		Province:           deref(row.Province),
		City:               deref(row.City),
		District:           deref(row.District),
		WebsiteURL:         deref(row.WebsiteUrl),
		InstagramHandle:    deref(row.InstagramHandle),
		TwitterHandle:      deref(row.TwitterHandle),
		WhatsApp:           deref(row.Whatsapp),
		Bio:                deref(row.Bio),
		Nationality:        deref(row.Nationality),
		ParticipatedEvents: events,
		ProfileComplete:    fields.Complete(),
		CreatedAt:          row.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:          row.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func normalizeEvents(events []string) []string {
	out := make([]string, 0, len(events))
	seen := map[string]struct{}{}
	for _, raw := range events {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}
