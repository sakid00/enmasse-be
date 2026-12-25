package auth_test

import (
	"testing"
	"time"

	"github.com/sakid00/enmasse-be/internal/auth"
)

func TestAccessRoundTrip(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintAccess(secret, issuer, "user-1", "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := auth.ParseAccess(secret, issuer, tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "user-1" || got.Role != "artist" || got.Typ != auth.TypAccess {
		t.Fatalf("claims %+v", got)
	}
}

func TestServiceRejectsAccess(t *testing.T) {
	t.Parallel()
	const secret = "test-service-secret-32-bytes-min"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintAccess(secret, issuer, "user-1", "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseService(secret, tok); err == nil {
		t.Fatal("human access token must not pass service middleware")
	}
}

func TestEnmasseServiceRejectsMassmakerParser(t *testing.T) {
	t.Parallel()
	const secret = "test-service-secret-32-bytes-min"
	tok, err := auth.MintEnmasseService(secret, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseService(secret, tok); err == nil {
		t.Fatal("Enmasse→Massmaker token must not parse as Massmaker→Enmasse service")
	}
}

func TestJicafServiceRejectsMassmakerParser(t *testing.T) {
	t.Parallel()
	const secret = "test-service-secret-32-bytes-min"
	tok, err := auth.MintJicafService(secret, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseService(secret, tok); err == nil {
		t.Fatal("Enmasse→jicaf token must not parse as Massmaker→Enmasse service")
	}
}

func TestServiceRoundTrip(t *testing.T) {
	t.Parallel()
	const secret = "test-service-secret-32-bytes-min"
	tok, err := auth.MintService(secret, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := auth.ParseService(secret, tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Typ != auth.TypService || got.Issuer != auth.IssMassmaker {
		t.Fatalf("claims %+v", got)
	}
}

func TestSignupRoundTrip(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintSignup(
		secret,
		issuer,
		"artist@example.com",
		30*time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}
	got, err := auth.ParseSignup(secret, issuer, tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "artist@example.com" || got.Typ != auth.TypSignup {
		t.Fatalf("claims %+v", got)
	}
}

func TestSignupRejectsAccess(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintAccess(secret, issuer, "user-1", "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseSignup(secret, issuer, tok); err == nil {
		t.Fatal("access token must not parse as signup")
	}
}

func TestAccessRejectsSignup(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintSignup(
		secret,
		issuer,
		"artist@example.com",
		30*time.Minute,
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseAccess(secret, issuer, tok); err == nil {
		t.Fatal("signup token must not parse as access")
	}
}

func TestPortalAccessRoundTrip(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	tok, err := auth.MintPortalAccess(secret, issuer, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := auth.ParsePortalAccess(secret, issuer, tok)
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "user-1" || got.Role != "internal" || got.Typ != auth.TypAccess {
		t.Fatalf("claims %+v", got)
	}
	curatorTok, err := auth.MintCuratorAccess(secret, issuer, "curator-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	curator, err := auth.ParsePortalAccess(secret, issuer, curatorTok)
	if err != nil || curator.Subject != "curator-1" || curator.Role != "curator" {
		t.Fatalf("curator claims %+v %v", curator, err)
	}
	artistTok, err := auth.MintArtistPortalAccess(secret, issuer, "artist-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	artist, err := auth.ParsePortalAccess(secret, issuer, artistTok)
	if err != nil || artist.Subject != "artist-1" || artist.Role != "artist" {
		t.Fatalf("artist claims %+v %v", artist, err)
	}
}

func TestPortalAccessRejects(t *testing.T) {
	t.Parallel()
	const secret = "test-access-secret-32-bytes-min!!"
	const issuer = "https://api.enmasse.id"
	portalTok, err := auth.MintPortalAccess(secret, issuer, "user-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	artistTok, err := auth.MintAccess(secret, issuer, "user-1", "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.ParseAccess(secret, issuer, portalTok); err == nil {
		t.Fatal("ParseAccess must reject portal token")
	}
	if _, err := auth.ParsePortalAccess(secret, issuer, artistTok); err == nil {
		t.Fatal("ParsePortalAccess must reject artist token")
	}
	if _, err := auth.ParseService(secret, portalTok); err == nil {
		t.Fatal("ParseService must reject portal token")
	}
}
