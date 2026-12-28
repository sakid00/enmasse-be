package service

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func TestRosterArtist(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	details := store.EventDetail{
		PhaseSteps: []byte(`[{"phase":"registered_artists","artistIds":["` + id.String() + `"]}]`),
	}
	if err := rosterArtist(details, id); err != nil {
		t.Fatal(err)
	}
	other := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	if err := rosterArtist(details, other); err != domain.ErrNotFound {
		t.Fatalf("%v", err)
	}
}

func TestCurationMediaShortlist(t *testing.T) {
	t.Parallel()
	staff := domain.PortalPrincipal{}
	curator := domain.PortalPrincipal{CuratorID: uuid.MustParse("33333333-3333-3333-3333-333333333333")}
	afterInternal := store.EventDetail{
		Phase:      phaseExternal,
		PhaseSteps: []byte(`[{"phase":"registered_artists"},{"phase":"internal_curation"},{"phase":"external_curation"}]`),
	}
	if !shortlistOnly(curator, ballotKind(afterInternal.Phase), afterInternal) {
		t.Fatal("assigned external curator uses the shortlist")
	}
	if !shortlistOnly(staff, ballotKind(afterInternal.Phase), afterInternal) {
		t.Fatal("external board uses the shortlist")
	}
	internal := store.EventDetail{
		Phase:      phaseInternal,
		PhaseSteps: afterInternal.PhaseSteps,
	}
	if shortlistOnly(staff, ballotKind(internal.Phase), internal) {
		t.Fatal("staff internal curation uses the full roster")
	}
}

func TestParsePDFURL(t *testing.T) {
	t.Parallel()
	if _, err := parsePDFURL("https://media.jicaf.id/a.pdf"); err != nil {
		t.Fatal(err)
	}
	if _, err := parsePDFURL("file:///tmp/a.pdf"); err != domain.ErrNotFound {
		t.Fatalf("%v", err)
	}
	if _, err := parsePDFURL("javascript:alert(1)"); err != domain.ErrNotFound {
		t.Fatalf("%v", err)
	}
}

func TestFetchApplicationPDF(t *testing.T) {
	t.Parallel()
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "%PDF-1.4 test")
	}))
	t.Cleanup(ok.Close)
	got, err := fetchApplicationPDF(context.Background(), ok.Client(), ok.URL+"/a.pdf")
	if err != nil || string(got.Body) != "%PDF-1.4 test" {
		t.Fatalf("%v %+v", err, got)
	}

	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(missing.Close)
	if _, err := fetchApplicationPDF(context.Background(), missing.Client(), missing.URL+"/missing.pdf"); err != domain.ErrNotFound {
		t.Fatalf("%v", err)
	}
}

func TestFetchApplicationPDFRedirectHost(t *testing.T) {
	t.Parallel()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "%PDF-1.4 other")
	}))
	t.Cleanup(other.Close)
	src := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/a.pdf", http.StatusFound)
	}))
	t.Cleanup(src.Close)
	client := src.Client()
	client.CheckRedirect = checkPDFRedirect
	if _, err := fetchApplicationPDF(context.Background(), client, src.URL+"/a.pdf"); err != domain.ErrNotFound {
		t.Fatalf("%v", err)
	}
}

func TestArtistHasPhoto(t *testing.T) {
	t.Parallel()
	photo := "artists/one/profile.jpg"
	if !artistHasPhoto(&photo) {
		t.Fatal("photo")
	}
	if artistHasPhoto(nil) {
		t.Fatal("nil")
	}
}
