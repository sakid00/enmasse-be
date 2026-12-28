package service

import (
	"testing"
	"time"

	"github.com/sakid00/enmasse-be/internal/store"
)

func TestDeclaredCatalogueGmv(t *testing.T) {
	t.Parallel()
	if got := declaredCatalogueGmv(4, 25000); got != 100000 {
		t.Fatalf("gmv %d", got)
	}
	if got := declaredCatalogueGmv(0, 25000); got != 0 {
		t.Fatalf("empty gmv %d", got)
	}
}

func TestEventOverviewWithoutRoster(t *testing.T) {
	t.Parallel()
	ends := time.Date(2026, 12, 31, 16, 59, 59, 0, time.UTC)
	event := &EventView{
		Status: "planned",
		Details: &EventDetailView{
			StartsOn:        "2026-11-01",
			EndsOn:          "2026-12-31",
			EnmassePercent:  30,
			ArtistPercent:   70,
			PrimaryColor:    "#d77a23",
			Phase:           "open_call",
			HasTradingTerms: false,
			PhaseSteps: []PhaseStepView{{
				Phase:  "open_call",
				EndsAt: &ends,
			}},
		},
	}
	view := eventOverviewView(event, 0, store.EventStockOverviewRow{})
	if view.ConfirmedArtistCount != 0 || view.ProductCount != 0 || view.DeclaredGmv != 0 {
		t.Fatalf("%+v", view)
	}
	if view.Phase != "open_call" || view.PhaseEndsAt != "2026-12-31T16:59:59Z" {
		t.Fatalf("phase %+v", view)
	}
	if view.HasTradingTerms {
		t.Fatal("expected missing trading terms")
	}
	if view.PrimaryColor != "#d77a23" {
		t.Fatalf("color %q", view.PrimaryColor)
	}
}

func TestEventOverviewStockTotals(t *testing.T) {
	t.Parallel()
	event := &EventView{
		Status: "running",
		Details: &EventDetailView{
			Phase:           "draft",
			HasTradingTerms: true,
		},
	}
	stock := store.EventStockOverviewRow{
		ProductCount:     2,
		TotalQuantity:    5,
		DeclaredGmv:      declaredCatalogueGmv(5, 20000),
		ArtistsWithStock: 1,
	}
	view := eventOverviewView(event, 3, stock)
	if view.ConfirmedArtistCount != 3 || view.ProductCount != 2 || view.TotalQuantity != 5 {
		t.Fatalf("%+v", view)
	}
	if view.DeclaredGmv != 100000 || view.ArtistsWithStock != 1 || !view.HasTradingTerms {
		t.Fatalf("%+v", view)
	}
	if view.PhaseEndsAt != "" {
		t.Fatalf("draft end %q", view.PhaseEndsAt)
	}
}
