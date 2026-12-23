package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestRegisteredArtistIDs(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	raw := []byte(`[{"phase":"registered_artists","artistIds":["` + id.String() + `"]},{"phase":"internal_curation"}]`)
	got, err := registeredArtistIDs(raw)
	if err != nil || len(got) != 1 || got[0] != id {
		t.Fatalf("ids: %v %v", got, err)
	}
	none, err := registeredArtistIDs([]byte(`[{"phase":"open_call"}]`))
	if err != nil || len(none) != 0 {
		t.Fatalf("none: %v %v", none, err)
	}
	if _, err := registeredArtistIDs([]byte(`{`)); err != errPhaseStep {
		t.Fatal("invalid steps")
	}
}
