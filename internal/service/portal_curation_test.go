package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func TestKnownRegistered(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	raw := []byte(`[{"phase":"registered_artists","artistIds":["` + id.String() + `"]}]`)
	if err := knownRegistered(raw, id); err != nil {
		t.Fatal(err)
	}
	other := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	if err := knownRegistered(raw, other); err != errUnknownApplication {
		t.Fatalf("%v", err)
	}
}

func TestScoreHint(t *testing.T) {
	t.Parallel()
	details := store.EventDetail{Phase: phaseInternal}
	staff := domain.PortalPrincipal{}
	if scoreHint(details, staff, uuid.Nil, false, false) != "unassigned" {
		t.Fatal("missing curator")
	}
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	external := domain.PortalPrincipal{CuratorID: id}
	live := store.EventDetail{Phase: phaseExternal}
	if scoreHint(live, external, id, true, false) != "closed" {
		t.Fatal("closed window")
	}
	if scoreHint(details, external, id, true, false) != "kind" {
		t.Fatal("wrong kind")
	}
	if scoreHint(details, staff, id, true, true) != "" {
		t.Fatal("can score")
	}
}

func TestShortlistOnly(t *testing.T) {
	t.Parallel()
	staff := domain.PortalPrincipal{}
	external := store.EventDetail{
		Phase:      phaseExternal,
		PhaseSteps: []byte(`[{"phase":"open_call"},{"phase":"external_curation"}]`),
	}
	if shortlistOnly(staff, "external", external) {
		t.Fatal("external only uses the full intake")
	}
	afterInternal := store.EventDetail{
		Phase:      phaseExternal,
		PhaseSteps: []byte(`[{"phase":"open_call"},{"phase":"internal_curation"},{"phase":"external_curation"}]`),
	}
	if !shortlistOnly(staff, "external", afterInternal) {
		t.Fatal("external after internal uses the shortlist")
	}
}

func TestVotedCandidateNames(t *testing.T) {
	t.Parallel()
	candidates := []CurationCandidate{
		{ID: "a", Name: "Ada"},
		{ID: "b", Name: "Bea"},
		{ID: "c", Name: "Cara"},
	}
	ballots := []BallotCountView{
		{ApplicationID: "c", Ballots: 2},
		{ApplicationID: "a", Ballots: 1},
	}
	got := votedCandidateNames(candidates, ballots)
	if len(got) != 2 || got[0] != "Cara" || got[1] != "Ada" {
		t.Fatalf("got %v", got)
	}
	ranking := voteRanking(candidates, ballots)
	if len(ranking) != 2 || ranking[0].Name != "Cara" || ranking[0].Ballots != 2 {
		t.Fatalf("ranking %v", ranking)
	}
	if ranking[1].Name != "Ada" || ranking[1].Ballots != 1 {
		t.Fatalf("ranking %v", ranking)
	}
}
