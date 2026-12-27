package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/store"
)

func TestOrderRegisteredHasPhoto(t *testing.T) {
	t.Parallel()
	withPhoto := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	withoutPhoto := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	photo := "artists/one/profile.jpg"
	blank := "  "
	got := orderRegistered([]uuid.UUID{withPhoto, withoutPhoto}, []store.ListArtistsByIDsRow{
		{ID: withPhoto, ArtistName: "Ada", PhotoUrl: &photo},
		{ID: withoutPhoto, ArtistName: "Bea", PhotoUrl: &blank},
	})
	if len(got) != 2 || !got[0].HasPhoto || got[1].HasPhoto {
		t.Fatalf("hasPhoto %+v", got)
	}
}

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
