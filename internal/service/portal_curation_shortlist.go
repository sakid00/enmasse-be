package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ShortlistArtist struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	ApplicationURL *string `json:"applicationUrl"`
	Ballots        int64   `json:"ballots"`
}

type CuratorEvent struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (s *PortalService) VotedArtists(ctx context.Context, eventID uuid.UUID) ([]ShortlistArtist, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if details.Phase != phaseInternal {
		return nil, errCurationPhase
	}
	return s.votedArtists(ctx, details)
}

func (s *PortalService) ConfirmShortlist(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, ids []uuid.UUID, reason, requestID, ip string) error {
	if err := s.requireReady(reason); err != nil {
		return err
	}
	if err := allow(actor, domain.PermEventDetailsUpdate); err != nil {
		return err
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return err
	}
	if details.Phase != phaseInternal {
		return errCurationPhase
	}
	chosen, err := s.chosenVotes(ctx, details.ID, ids)
	if err != nil {
		return err
	}
	if err := s.saveShortlist(ctx, actor, details, chosen, reason, requestID, ip); err != nil {
		return err
	}
	s.mailShortlisted(ctx, details, chosen)
	return nil
}

func (s *PortalService) votedArtists(ctx context.Context, details store.EventDetail) ([]ShortlistArtist, error) {
	ballots, err := s.ballotCounts(ctx, details.ID, "internal")
	if err != nil {
		return nil, err
	}
	items, err := s.intakeCandidates(ctx, details)
	if err != nil {
		return nil, err
	}
	byID := map[string]CurationCandidate{}
	for _, item := range items {
		byID[item.ID] = item
	}
	out := make([]ShortlistArtist, 0, len(ballots))
	for _, row := range ballots {
		if row.Ballots < 1 {
			continue
		}
		item, ok := byID[row.ApplicationID]
		if !ok {
			continue
		}
		out = append(out, ShortlistArtist{
			ID:             item.ID,
			Name:           item.Name,
			ApplicationURL: item.ApplicationURL,
			Ballots:        row.Ballots,
		})
	}
	return out, nil
}

func (s *PortalService) chosenVotes(ctx context.Context, detailID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	ballots, err := s.ballotCounts(ctx, detailID, "internal")
	if err != nil {
		return nil, err
	}
	voted := map[uuid.UUID]struct{}{}
	for _, row := range ballots {
		if row.Ballots > 0 {
			id, err := uuid.Parse(row.ApplicationID)
			if err != nil {
				continue
			}
			voted[id] = struct{}{}
		}
	}
	clean := uniqueIDs(ids)
	if len(clean) == 0 {
		return nil, errShortlist
	}
	for _, id := range clean {
		if _, ok := voted[id]; !ok {
			return nil, errUnknownApplication
		}
	}
	return clean, nil
}

func (s *PortalService) saveShortlist(ctx context.Context, actor domain.PortalPrincipal, details store.EventDetail, ids []uuid.UUID, reason, requestID, ip string) error {
	steps, phase, err := completeCurrentStep(details.PhaseSteps, time.Now())
	if err != nil {
		return err
	}
	tx, q, err := s.begin(ctx, "portal curation shortlist")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteShortlist(ctx, details.ID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := q.CreateShortlistEntry(ctx, store.CreateShortlistEntryParams{
			EventDetailID: details.ID,
			ApplicationID: id,
		}); err != nil {
			return err
		}
	}
	if err := q.UpdateEventPhase(ctx, store.UpdateEventPhaseParams{
		ID:         details.ID,
		Phase:      phase,
		PhaseSteps: steps,
	}); err != nil {
		return err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_details", details.ID, reason, requestID, ip, nil, phaseActivity{Phase: phase}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PortalService) CuratorEvents(ctx context.Context, actor domain.PortalPrincipal) ([]CuratorEvent, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if actor.CuratorID == uuid.Nil {
		return []CuratorEvent{}, nil
	}
	rows, err := s.db.Queries.ListExternalCuratorEvents(ctx, actor.CuratorID)
	if err != nil {
		return nil, err
	}
	out := make([]CuratorEvent, 0, len(rows))
	now := time.Now()
	for _, row := range rows {
		if currentPhase(row.PhaseSteps, "", now) != phaseExternal {
			continue
		}
		out = append(out, CuratorEvent{ID: row.ID.String(), Name: row.Name})
	}
	return out, nil
}
