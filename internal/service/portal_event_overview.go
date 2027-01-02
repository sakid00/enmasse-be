package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type EventOverviewView struct {
	Status               string `json:"status"`
	Phase                string `json:"phase"`
	StartsOn             string `json:"startsOn"`
	EndsOn               string `json:"endsOn"`
	EnmassePercent       int32  `json:"enmassePercent"`
	ArtistPercent        int32  `json:"artistPercent"`
	PrimaryColor         string `json:"primaryColor"`
	PhaseEndsAt          string `json:"phaseEndsAt"`
	ConfirmedArtistCount int64  `json:"confirmedArtistCount"`
	ProductCount         int64  `json:"productCount"`
	TotalQuantity        int64  `json:"totalQuantity"`
	DeclaredGmv          int64  `json:"declaredGmv"`
	ArtistsWithStock     int64  `json:"artistsWithStock"`
	HasTradingTerms      bool   `json:"hasTradingTerms"`
}

func (s *PortalService) GetEventOverviewFor(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID) (*EventOverviewView, error) {
	if err := s.AllowEventRead(ctx, actor, id, domain.PermEventListView, eventRoleLeader, eventRoleArtistManager); err != nil {
		return nil, err
	}
	return s.GetEventOverview(ctx, id)
}

func (s *PortalService) GetEventOverview(ctx context.Context, id uuid.UUID) (*EventOverviewView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	event, err := s.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	if event.Details == nil {
		return nil, mapNoRows(pgx.ErrNoRows, "portal event overview")
	}
	artists, err := s.db.Queries.CountLiveEventArtistsByEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	stock, err := s.db.Queries.EventStockOverview(ctx, id)
	if err != nil {
		return nil, err
	}
	view := eventOverviewView(event, artists, stock)
	return &view, nil
}

func eventOverviewView(event *EventView, artists int64, stock store.EventStockOverviewRow) EventOverviewView {
	details := event.Details
	return EventOverviewView{
		Status:               event.Status,
		Phase:                details.Phase,
		StartsOn:             details.StartsOn,
		EndsOn:               details.EndsOn,
		EnmassePercent:       details.EnmassePercent,
		ArtistPercent:        details.ArtistPercent,
		PrimaryColor:         details.PrimaryColor,
		PhaseEndsAt:          phaseEndsAt(details.Phase, details.PhaseSteps),
		ConfirmedArtistCount: artists,
		ProductCount:         stock.ProductCount,
		TotalQuantity:        stock.TotalQuantity,
		DeclaredGmv:          stock.DeclaredGmv,
		ArtistsWithStock:     stock.ArtistsWithStock,
		HasTradingTerms:      details.HasTradingTerms,
	}
}

func declaredCatalogueGmv(quantity, price int64) int64 {
	return quantity * price
}

func phaseEndsAt(phase string, steps []PhaseStepView) string {
	if phase == "" || phase == "draft" {
		return ""
	}
	for _, step := range steps {
		if step.Phase == phase && step.EndsAt != nil {
			return step.EndsAt.UTC().Format(time.RFC3339)
		}
	}
	return ""
}
