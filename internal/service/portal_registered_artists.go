package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

var errRegisteredUnused = domain.NewAppError(http.StatusBadRequest, "validation", "event does not use registered artists")

type RegisteredArtistView struct {
	ID          string `json:"id"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	Email       string `json:"email"`
	ArtistName  string `json:"artistName"`
	City        string `json:"city"`
	Nationality string `json:"nationality"`
	HasPhoto    bool   `json:"hasPhoto"`
}

type RegisteredArtistListView struct {
	Items []RegisteredArtistView `json:"items"`
	Total int64                  `json:"total"`
}

func (s *PortalService) ListEventRegisteredArtists(ctx context.Context, id uuid.UUID, page *Page, q string) (*RegisteredArtistListView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.registeredDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	ids, err := registeredArtistIDs(details.PhaseSteps)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return &RegisteredArtistListView{Items: []RegisteredArtistView{}}, nil
	}
	rows, err := s.db.Queries.ListArtistsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list registered artists: %w", err)
	}
	items, total := slicePage(filterRegisteredNames(orderRegistered(ids, rows), q), page)
	return &RegisteredArtistListView{Items: items, Total: total}, nil
}

func (s *PortalService) registeredDetail(ctx context.Context, id uuid.UUID) (store.EventDetail, error) {
	if _, err := s.db.Queries.GetEventList(ctx, id); err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal registered artists event")
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, id)
	if err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal registered artists details")
	}
	details = withCurrentPhase(details)
	if details.UsesOpenCall {
		return store.EventDetail{}, errRegisteredUnused
	}
	if err := requirePhase(details.Phase, phaseRegistered, false); err != nil {
		return store.EventDetail{}, err
	}
	return details, nil
}

func registeredArtistIDs(raw json.RawMessage) ([]uuid.UUID, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var steps []storedPhaseStep
	if err := json.Unmarshal(raw, &steps); err != nil {
		return nil, errPhaseStep
	}
	for i := range steps {
		if steps[i].Phase == phaseRegistered {
			return steps[i].ArtistIDs, nil
		}
	}
	return nil, nil
}

func orderRegistered(ids []uuid.UUID, rows []store.ListArtistsByIDsRow) []RegisteredArtistView {
	byID := make(map[uuid.UUID]store.ListArtistsByIDsRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	out := make([]RegisteredArtistView, 0, len(ids))
	for _, id := range ids {
		row, ok := byID[id]
		if !ok {
			continue
		}
		out = append(out, RegisteredArtistView{
			ID:          row.ID.String(),
			FirstName:   row.FirstName,
			LastName:    row.LastName,
			Email:       row.Email,
			ArtistName:  row.ArtistName,
			City:        deref(row.City),
			Nationality: deref(row.Nationality),
			HasPhoto:    artistHasPhoto(row.PhotoUrl),
		})
	}
	return out
}

func artistHasPhoto(photoURL *string) bool {
	return strings.TrimSpace(deref(photoURL)) != ""
}
