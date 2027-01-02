package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ArtistFeedbackView struct {
	ID        string   `json:"id"`
	EventID   string   `json:"eventId"`
	Note      string   `json:"note"`
	Fields    []string `json:"fields"`
	Resolved  bool     `json:"resolved"`
	CreatedAt string   `json:"createdAt"`
	UpdatedAt string   `json:"updatedAt"`
}

func (s *PortalService) ListArtistFeedback(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, page Page) ([]ArtistFeedbackView, int64, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, 0, err
	}
	return artistFeedbackPage(ctx, s, eventID, actor.ArtistID, page)
}

func artistFeedbackPage(ctx context.Context, s *PortalService, eventID, artistID uuid.UUID, page Page) ([]ArtistFeedbackView, int64, error) {
	total, err := s.db.Queries.CountArtistEventFeedback(ctx, store.CountArtistEventFeedbackParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Queries.ListArtistEventFeedback(ctx, store.ListArtistEventFeedbackParams{
		EventListID: eventID,
		ArtistID:    artistID,
		PageLimit:   page.Limit,
		PageOffset:  page.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]ArtistFeedbackView, 0, len(rows))
	for _, row := range rows {
		out = append(out, artistFeedbackView(row))
	}
	return out, total, nil
}

func (s *PortalService) ResolveArtistFeedback(ctx context.Context, actor domain.PortalPrincipal, eventID, feedbackID uuid.UUID, requestID, ip string) (*ArtistFeedbackView, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetArtistEventFeedback(ctx, feedbackID)
	if err != nil {
		return nil, mapNoRows(err, "portal artist feedback")
	}
	if row.EventListID != eventID || row.ArtistID != actor.ArtistID {
		return nil, domain.ErrNotFound
	}
	if row.Resolved {
		view := artistFeedbackView(row)
		return &view, nil
	}
	return s.writeArtistFeedbackResolved(ctx, actor, eventID, feedbackID, requestID, ip, row)
}

func (s *PortalService) writeArtistFeedbackResolved(
	ctx context.Context,
	actor domain.PortalPrincipal,
	eventID, feedbackID uuid.UUID,
	requestID, ip string,
	before store.EventArtistFeedback,
) (*ArtistFeedbackView, error) {
	tx, q, err := s.begin(ctx, "portal artist feedback")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	after, err := q.ResolveArtistEventFeedback(ctx, store.ResolveArtistEventFeedbackParams{
		ID:          feedbackID,
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
	})
	if err != nil {
		return nil, mapNoRows(err, "portal artist feedback")
	}
	view := artistFeedbackView(after)
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_artist_feedback", after.ID, artistSelfReason, requestID, ip, artistFeedbackView(before), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal artist feedback"); err != nil {
		return nil, err
	}
	return &view, nil
}

func insertArtistFeedback(ctx context.Context, q *store.Queries, eventID, artistID uuid.UUID, note string, fields []string) error {
	_, err := q.CreateEventArtistFeedback(ctx, store.CreateEventArtistFeedbackParams{
		EventListID: eventID,
		ArtistID:    artistID,
		Note:        note,
		Fields:      reviewFields(fields),
	})
	return err
}

func artistFeedbackView(row store.EventArtistFeedback) ArtistFeedbackView {
	return ArtistFeedbackView{
		ID:        row.ID.String(),
		EventID:   row.EventListID.String(),
		Note:      row.Note,
		Fields:    reviewFields(row.Fields),
		Resolved:  row.Resolved,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
