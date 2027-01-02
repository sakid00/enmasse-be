package service

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ArtistEventRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ArtistView struct {
	ID                 string             `json:"id"`
	UserID             string             `json:"userId"`
	Email              string             `json:"email"`
	Handle             string             `json:"handle"`
	FirstName          string             `json:"firstName"`
	LastName           string             `json:"lastName"`
	ArtistName         string             `json:"artistName"`
	PhotoURL           string             `json:"photoUrl"`
	Address            string             `json:"address"`
	Province           string             `json:"province"`
	City               string             `json:"city"`
	District           string             `json:"district"`
	WebsiteURL         string             `json:"websiteUrl"`
	InstagramHandle    string             `json:"instagramHandle"`
	TwitterHandle      string             `json:"twitterHandle"`
	WhatsApp           string             `json:"whatsapp"`
	Bio                string             `json:"bio"`
	Nationality        string             `json:"nationality"`
	ParticipatedEvents []ArtistEventRef   `json:"participatedEvents"`
	ProfileComplete    bool               `json:"profileComplete"`
	Banking            *ArtistBankingView `json:"banking,omitempty"`
	PassportNumber     string             `json:"passportNumber,omitempty"`
	PassportPhotoURL   string             `json:"passportPhotoUrl,omitempty"`
	CreatedAt          string             `json:"createdAt"`
	UpdatedAt          string             `json:"updatedAt"`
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
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		out = append(out, artistPortalView(row))
		ids = append(ids, row.ID)
	}
	if err := s.attachArtistEvents(ctx, ids, out); err != nil {
		return nil, 0, err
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
	views := []ArtistView{artistPortalView(store.ListArtistsWithUsersRow(row))}
	if err := s.attachArtistEvents(ctx, []uuid.UUID{id}, views); err != nil {
		return nil, err
	}
	banking, err := s.bankingForArtist(ctx, id)
	if err != nil {
		return nil, err
	}
	views[0].Banking = banking
	views[0].PassportNumber = deref(row.PassportNumber)
	views[0].PassportPhotoURL = deref(row.PassportPhotoUrl)
	return &views[0], nil
}

type PatchArtistInput struct {
	Reason               string
	ParticipatedEventIDs *[]uuid.UUID
	Profile              PatchArtistSelfInput
	HasProfile           bool
	HasBanking           bool
}

func (s *PortalService) PatchArtistEvents(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, eventIDs []uuid.UUID, reason, requestID, ip string) (*ArtistView, error) {
	return s.PatchArtist(ctx, actor, id, PatchArtistInput{
		Reason:               reason,
		ParticipatedEventIDs: &eventIDs,
	}, requestID, ip)
}

func (s *PortalService) PatchArtist(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, in PatchArtistInput, requestID, ip string) (*ArtistView, error) {
	if err := s.requireReady(in.Reason); err != nil {
		return nil, err
	}
	if in.HasBanking {
		return nil, domain.ErrForbidden
	}
	cur, err := s.GetArtist(ctx, id)
	if err != nil {
		return nil, err
	}
	if in.HasProfile {
		if err := s.patchArtistProfile(ctx, actor, id, in.Profile, in.Reason, requestID, ip); err != nil {
			return nil, err
		}
	}
	if in.ParticipatedEventIDs != nil {
		if err := s.replaceArtistEventIDs(ctx, actor, id, cur.ParticipatedEvents, *in.ParticipatedEventIDs, in.Reason, requestID, ip); err != nil {
			return nil, err
		}
	}
	return s.GetArtist(ctx, id)
}

func (s *PortalService) replaceArtistEventIDs(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, before []ArtistEventRef, eventIDs []uuid.UUID, reason, requestID, ip string) error {
	clean := uniqueIDs(eventIDs)
	if err := s.requireLiveEvents(ctx, clean); err != nil {
		return err
	}
	return s.replaceArtistEvents(ctx, actor, id, before, clean, reason, requestID, ip)
}

func (s *PortalService) patchArtistProfile(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, in PatchArtistSelfInput, reason, requestID, ip string) error {
	cur, err := s.db.Queries.GetArtistByID(ctx, id)
	if err != nil {
		return mapNoRowsAs(err, domain.ErrNotFound, "portal artist")
	}
	next, err := applyArtistSelfPatch(cur, in)
	if err != nil {
		return err
	}
	tx, q, err := s.begin(ctx, "portal artist profile")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	updated, err := q.UpdateArtistOnboardingProfile(ctx, next)
	if err != nil {
		return err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artists", id, reason, requestID, ip, artistProfileSnapshot(cur), artistProfileSnapshot(updated)); err != nil {
		return err
	}
	if err := q.ResetArtistEventReviews(ctx, id); err != nil {
		return err
	}
	return commit(ctx, tx, "portal artist profile")
}

func artistProfileSnapshot(artist store.Artist) ArtistSelfProfile {
	return artistSelfView(artist, store.User{ID: artist.UserID})
}

func (s *PortalService) requireLiveEvents(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	count, err := s.db.Queries.CountLiveEventListIDs(ctx, ids)
	if err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return domain.NewAppError(http.StatusBadRequest, "validation", "unknown event")
	}
	return nil
}

func (s *PortalService) replaceArtistEvents(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, before []ArtistEventRef, ids []uuid.UUID, reason, requestID, ip string) error {
	tx, q, err := s.begin(ctx, "portal artist events")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteArtistEvents(ctx, id); err != nil {
		return err
	}
	for _, eventID := range ids {
		if _, err := q.CreateArtistEvent(ctx, store.CreateArtistEventParams{ArtistID: id, EventListID: eventID}); err != nil {
			return err
		}
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "artists", id, reason, requestID, ip, before, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PortalService) attachArtistEvents(ctx context.Context, ids []uuid.UUID, views []ArtistView) error {
	refs, err := s.artistEventRefs(ctx, ids)
	if err != nil {
		return err
	}
	for i := range views {
		artistID, err := uuid.Parse(views[i].ID)
		if err != nil {
			return err
		}
		views[i].ParticipatedEvents = refs[artistID]
	}
	return nil
}

func (s *PortalService) artistEventRefs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]ArtistEventRef, error) {
	out := map[uuid.UUID][]ArtistEventRef{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.db.Queries.ListArtistEventsByArtistIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.ArtistID] = append(out[row.ArtistID], ArtistEventRef{
			ID:   row.EventListID.String(),
			Name: row.Name,
		})
	}
	for _, id := range ids {
		if out[id] == nil {
			out[id] = []ArtistEventRef{}
		}
	}
	return out, nil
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
		ParticipatedEvents: []ArtistEventRef{},
		ProfileComplete:    fields.Complete(),
		CreatedAt:          row.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:          row.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	seen := map[uuid.UUID]struct{}{}
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
