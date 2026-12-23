package service

import (
	"testing"

	"github.com/sakid00/enmasse-be/internal/domain"
)

func TestCleanEventIdentity(t *testing.T) {
	t.Parallel()
	name, status, err := cleanEventIdentity("  JICAF  ", "done")
	if err != nil || name != "JICAF" || status != "done" {
		t.Fatalf("got %q %q %v", name, status, err)
	}
	if _, _, err := cleanEventIdentity("", "planned"); err != errEventName {
		t.Fatalf("name: %v", err)
	}
	if _, _, err := cleanEventIdentity("JICAF", "later"); err != errEventStatus {
		t.Fatalf("status: %v", err)
	}
}

func TestCleanEventDetails(t *testing.T) {
	t.Parallel()
	in := validDetail()
	got, err := cleanEventDetails(in)
	if err != nil {
		t.Fatal(err)
	}
	if got.PrimaryColor != "#112233" || deref(got.City) != "Jakarta" {
		t.Fatalf("%+v", got)
	}
	in.EndsOn = "2026-10-01"
	if _, err := cleanEventDetails(in); err != errEventDates {
		t.Fatalf("dates: %v", err)
	}
	in.EndsOn = "2026-11-03"
	in.PrimaryColor = "blue"
	if _, err := cleanEventDetails(in); err != errEventColor {
		t.Fatalf("color: %v", err)
	}
	in.PrimaryColor = "#112233"
	in.ArtistPercent = 60
	if _, err := cleanEventDetails(in); err != errEventPercent {
		t.Fatalf("percent: %v", err)
	}
	in.ArtistPercent = 70
	if _, err := cleanEventDetails(in); err != nil {
		t.Fatalf("restored: %v", err)
	}
}

func TestOpenCallFromPhase(t *testing.T) {
	t.Parallel()
	in := validDetail()
	in.UsesOpenCall = false
	end := "2026-12-31T00:00:00Z"
	in.PhaseSteps = []PhaseStepInput{{
		Phase:    "open_call",
		Mode:     "range",
		StartsAt: "2026-11-01T00:00:00Z",
		EndsAt:   &end,
	}}
	got, err := cleanEventDetails(in)
	if err != nil || !got.UsesOpenCall || got.Phase != "open_call" {
		t.Fatalf("open call: %+v %v", got, err)
	}
}

func TestDetailsForCreate(t *testing.T) {
	t.Parallel()
	actor := domain.PortalPrincipal{Bypass: true}
	if _, err := detailsForCreate(actor, "done", &EventDetailInput{}); err != errDetailsForDone {
		t.Fatalf("done: %v", err)
	}
	if _, err := detailsForCreate(actor, "planned", nil); err != errDetailsRequired {
		t.Fatalf("planned: %v", err)
	}
	denied := domain.PortalPrincipal{}
	if _, err := detailsForCreate(denied, "running", validDetail()); err == nil {
		t.Fatal("expected forbidden")
	}
}

func validDetail() *EventDetailInput {
	return &EventDetailInput{
		StartsOn:       "2026-11-01",
		EndsOn:         "2026-11-03",
		PrimaryColor:   "#112233",
		EnmassePercent: 30,
		ArtistPercent:  70,
		UsesOpenCall:   true,
		City:           " Jakarta ",
	}
}
