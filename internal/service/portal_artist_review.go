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

const (
	reviewFieldPhoto     = "profile_photo"
	reviewFieldPersonal  = "personal_data"
	reviewFieldPassport  = "passport"
	reviewFieldBanking   = "banking"
	reviewFieldMarketing = "marketing"
)

var reviewFieldOrder = []string{
	reviewFieldPhoto,
	reviewFieldPersonal,
	reviewFieldPassport,
	reviewFieldBanking,
	reviewFieldMarketing,
}

type ArtistReviewView struct {
	EventID     string             `json:"eventId"`
	Artist      ArtistView         `json:"artist"`
	Status      string             `json:"status"`
	Note        string             `json:"note"`
	Fields      []string           `json:"fields"`
	HasPhoto    bool               `json:"hasPhoto"`
	HasPassport bool               `json:"hasPassport"`
	Banking     *ArtistBankingView `json:"banking"`
}

type ArtistReviewSelf struct {
	EventID   string   `json:"eventId"`
	EventName string   `json:"eventName"`
	Status    string   `json:"status"`
	Note      string   `json:"note"`
	Fields    []string `json:"fields"`
}

func (s *PortalService) GetEventArtistReview(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID) (*ArtistReviewView, error) {
	if err := s.requireArtistManager(ctx, actor, eventID); err != nil {
		return nil, err
	}
	if err := s.requireRosterArtist(ctx, eventID, artistID); err != nil {
		return nil, err
	}
	artist, err := s.GetArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	review, err := s.liveReview(ctx, eventID, artistID)
	if err != nil {
		return nil, err
	}
	return &ArtistReviewView{
		EventID:     eventID.String(),
		Artist:      *artist,
		Status:      review.Status,
		Note:        review.Note,
		Fields:      reviewFields(review.Fields),
		HasPhoto:    artist.PhotoURL != "",
		HasPassport: artist.PassportPhotoURL != "",
		Banking:     artist.Banking,
	}, nil
}

func (s *PortalService) AcceptEventArtistReview(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID, reason, requestID, ip string) (*ArtistReviewView, error) {
	return s.saveArtistReview(ctx, actor, eventID, artistID, reviewAccepted, "", nil, reason, requestID, ip)
}

func (s *PortalService) SendBackEventArtistReview(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID, fields []string, note, reason, requestID, ip string) (*ArtistReviewView, error) {
	artist, err := s.GetArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	clean, err := cleanReviewFields(fields, artist.Nationality)
	if err != nil {
		return nil, err
	}
	desc, err := cleanReviewNote(note)
	if err != nil {
		return nil, err
	}
	return s.saveArtistReview(ctx, actor, eventID, artistID, reviewSentBack, desc, clean, reason, requestID, ip)
}

func (s *PortalService) EventArtistReviewPhoto(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID, kind string) (*ArtistPhotoFile, error) {
	if err := s.AllowEventRead(ctx, actor, eventID, domain.PermEventListView, eventRoleLeader, eventRoleArtistManager); err != nil {
		return nil, err
	}
	if err := s.requireRosterArtist(ctx, eventID, artistID); err != nil {
		return nil, err
	}
	return s.ArtistPhoto(ctx, artistID, reviewPhotoKind(kind))
}

func (s *PortalService) saveArtistReview(
	ctx context.Context,
	actor domain.PortalPrincipal,
	eventID, artistID uuid.UUID,
	status, note string,
	fields []string,
	reason, requestID, ip string,
) (*ArtistReviewView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := s.requireArtistManager(ctx, actor, eventID); err != nil {
		return nil, err
	}
	if err := s.requireRosterArtist(ctx, eventID, artistID); err != nil {
		return nil, err
	}
	before, err := s.liveReview(ctx, eventID, artistID)
	if err != nil {
		return nil, err
	}
	if err := s.writeArtistReview(ctx, actor, eventID, artistID, status, note, fields, reason, requestID, ip, before); err != nil {
		return nil, err
	}
	return s.GetEventArtistReview(ctx, actor, eventID, artistID)
}

func (s *PortalService) writeArtistReview(
	ctx context.Context,
	actor domain.PortalPrincipal,
	eventID, artistID uuid.UUID,
	status, note string,
	fields []string,
	reason, requestID, ip string,
	before store.EventArtistReview,
) error {
	tx, q, err := s.begin(ctx, "portal artist review")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	reviewer := actor.UserInternalID
	after, err := q.UpdateEventArtistReview(ctx, store.UpdateEventArtistReviewParams{
		EventListID: eventID,
		ArtistID:    artistID,
		Status:      status,
		Note:        note,
		Fields:      reviewFields(fields),
		ReviewedBy:  &reviewer,
	})
	if err != nil {
		return mapNoRows(err, "portal artist review")
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_artist_reviews", after.ID, reason, requestID, ip, reviewActivity(before), reviewActivity(after)); err != nil {
		return err
	}
	if status == reviewSentBack {
		if err := insertArtistFeedback(ctx, q, eventID, artistID, note, fields); err != nil {
			return err
		}
	}
	return commit(ctx, tx, "portal artist review")
}

func (s *PortalService) liveReview(ctx context.Context, eventID, artistID uuid.UUID) (store.EventArtistReview, error) {
	row, err := s.db.Queries.GetLiveEventArtistReview(ctx, store.GetLiveEventArtistReviewParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err == nil {
		return row, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return store.EventArtistReview{}, err
	}
	created, cerr := s.db.Queries.CreateEventArtistReview(ctx, store.CreateEventArtistReviewParams{
		EventListID: eventID,
		ArtistID:    artistID,
		Status:      reviewPending,
	})
	if cerr != nil {
		return store.EventArtistReview{}, cerr
	}
	return created, nil
}

func (s *PortalService) requireRosterArtist(ctx context.Context, eventID, artistID uuid.UUID) error {
	if err := s.requireRoster(ctx, eventID); err != nil {
		return err
	}
	_, err := s.db.Queries.GetLiveEventArtist(ctx, store.GetLiveEventArtistParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	return mapNoRows(err, "portal event artist")
}

func (s *PortalService) requireArtistAccepted(ctx context.Context, eventID, artistID uuid.UUID) error {
	review, err := s.liveReview(ctx, eventID, artistID)
	if err != nil {
		return err
	}
	if review.Status == reviewAccepted {
		return nil
	}
	return errReviewRequired
}

func (s *PortalService) artistReviewNotes(ctx context.Context, artistID uuid.UUID) ([]ArtistReviewSelf, error) {
	rows, err := s.db.Queries.ListArtistEventReviews(ctx, artistID)
	if err != nil {
		return nil, err
	}
	out := make([]ArtistReviewSelf, 0, len(rows))
	for _, row := range rows {
		out = append(out, ArtistReviewSelf{
			EventID:   row.EventListID.String(),
			EventName: row.EventName,
			Status:    row.Status,
			Note:      row.Note,
			Fields:    reviewFields(row.Fields),
		})
	}
	return out, nil
}

func (s *PortalService) reviewStatusFor(ctx context.Context, eventID, artistID uuid.UUID) (string, string, error) {
	review, err := s.liveReview(ctx, eventID, artistID)
	if err != nil {
		return "", "", err
	}
	return review.Status, review.Note, nil
}

func (s *PortalService) attachReviewStatus(ctx context.Context, eventID uuid.UUID, items []EventArtistView) error {
	rows, err := s.db.Queries.ListEventArtistReviews(ctx, eventID)
	if err != nil {
		return err
	}
	byArtist := map[string]string{}
	for _, row := range rows {
		byArtist[row.ArtistID.String()] = row.Status
	}
	for i := range items {
		status := byArtist[items[i].ArtistID]
		if status == "" {
			status = reviewPending
		}
		items[i].ReviewStatus = status
	}
	return nil
}

func (s *PortalService) ensureRosterReviews(ctx context.Context, q *store.Queries, eventID uuid.UUID, members []rosterMember) error {
	if len(members) == 0 {
		return nil
	}
	if err := q.SoftDeleteEventArtistReviews(ctx, eventID); err != nil {
		return err
	}
	for _, member := range members {
		if _, err := q.CreateEventArtistReview(ctx, store.CreateEventArtistReviewParams{
			EventListID: eventID,
			ArtistID:    member.ArtistID,
			Status:      reviewPending,
		}); err != nil {
			return err
		}
	}
	return nil
}

func reviewActivity(row store.EventArtistReview) map[string]string {
	return map[string]string{
		"status": row.Status,
		"note":   row.Note,
		"fields": strings.Join(reviewFields(row.Fields), ","),
		"name":   row.ArtistID.String(),
	}
}

func reviewPhotoKind(kind string) string {
	if kind == artistimage.KindPassport {
		return artistimage.KindPassport
	}
	return artistimage.KindProfile
}

func reviewFields(fields []string) []string {
	if fields == nil {
		return []string{}
	}
	return fields
}

func cleanReviewFields(fields []string, nationality string) ([]string, error) {
	seen := map[string]bool{}
	for _, field := range fields {
		if !knownReviewField(field) {
			return nil, domain.NewAppError(http.StatusBadRequest, "validation", "review field is invalid")
		}
		if field == reviewFieldPassport && !artistimage.NeedsPassport(nationality) {
			return nil, domain.NewAppError(http.StatusBadRequest, "validation", "review field is invalid")
		}
		seen[field] = true
	}
	out := make([]string, 0, len(seen))
	for _, field := range reviewFieldOrder {
		if seen[field] {
			out = append(out, field)
		}
	}
	if len(out) == 0 {
		return nil, domain.NewAppError(http.StatusBadRequest, "validation", "select at least one field")
	}
	return out, nil
}

func knownReviewField(field string) bool {
	for _, item := range reviewFieldOrder {
		if item == field {
			return true
		}
	}
	return false
}

func cleanReviewNote(note string) (string, error) {
	return cleanPortalText(note, portalDescMax, true, "description is required")
}
