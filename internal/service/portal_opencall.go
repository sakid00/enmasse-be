package service

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/jicaf"
	"github.com/sakid00/enmasse-be/internal/store"
)

var errOpenCallUnused = domain.NewAppError(http.StatusBadRequest, "validation", "event does not use the open call")

type OpenCallApplicationView struct {
	ID               string  `json:"id"`
	FirstName        string  `json:"firstName"`
	LastName         string  `json:"lastName"`
	Email            string  `json:"email"`
	ArtistName       string  `json:"artistName"`
	Category         *string `json:"category"`
	CountryPhoneCode string  `json:"countryPhoneCode"`
	PhoneNumber      string  `json:"phoneNumber"`
	Country          string  `json:"country"`
	ApplicationURL   *string `json:"applicationUrl"`
	AppliedAt        *string `json:"appliedAt"`
	CreatedAt        string  `json:"createdAt"`
}

type OpenCallListView struct {
	Closed bool                      `json:"closed"`
	Items  []OpenCallApplicationView `json:"items"`
	Total  int64                     `json:"total"`
}

func (s *PortalService) ListEventOpenCall(ctx context.Context, id uuid.UUID, page *Page, q string) (*OpenCallListView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.openCallDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	if s.jc == nil {
		return nil, domain.ErrUnavailable
	}
	list, err := s.jc.ListOpenCall(ctx, id.String())
	if err != nil {
		return nil, err
	}
	items, total := slicePage(filterOpenCallNames(openCallViews(list.Items), q), page)
	return &OpenCallListView{
		Closed: openCallClosed(details.PhaseSteps, time.Now()),
		Items:  items,
		Total:  total,
	}, nil
}

func (s *PortalService) openCallDetail(ctx context.Context, id uuid.UUID) (store.EventDetail, error) {
	if _, err := s.db.Queries.GetEventList(ctx, id); err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal open call event")
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, id)
	if err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal open call details")
	}
	details = withCurrentPhase(details)
	if !details.UsesOpenCall {
		return store.EventDetail{}, errOpenCallUnused
	}
	if err := requirePhase(details.Phase, "open_call", details.UsesOpenCall); err != nil {
		return store.EventDetail{}, err
	}
	return details, nil
}

func openCallViews(items []jicaf.Application) []OpenCallApplicationView {
	out := make([]OpenCallApplicationView, 0, len(items))
	for _, item := range items {
		out = append(out, OpenCallApplicationView{
			ID:               item.ID,
			FirstName:        item.FirstName,
			LastName:         item.LastName,
			Email:            item.Email,
			ArtistName:       item.ArtistName,
			Category:         item.Category,
			CountryPhoneCode: item.CountryPhoneCode,
			PhoneNumber:      item.PhoneNumber,
			Country:          item.Country,
			ApplicationURL:   item.ApplicationURL,
			AppliedAt:        item.AppliedAt,
			CreatedAt:        item.CreatedAt,
		})
	}
	return out
}
