package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
)

const (
	testSecret = "test-access-secret-32-bytes-minxx"
	testIssuer = "https://api.enmasse.id"
)

func TestPortalJWT(t *testing.T) {
	t.Parallel()
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	h := mw.PortalJWT(testSecret, testIssuer)(ok)

	portalTok, err := auth.MintPortalAccess(testSecret, testIssuer, uuid.NewString(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	artistTok, err := auth.MintAccess(testSecret, testIssuer, uuid.NewString(), "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	artistPortalTok, err := auth.MintArtistPortalAccess(testSecret, testIssuer, uuid.NewString(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	vendorTok, err := auth.MintAccess(testSecret, testIssuer, uuid.NewString(), "vendor", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		token string
		want  int
	}{
		{name: "missing token", want: http.StatusUnauthorized},
		{name: "portal token", token: portalTok, want: http.StatusNoContent},
		{name: "artist portal token", token: artistPortalTok, want: http.StatusNoContent},
		{name: "artist token", token: artistTok, want: http.StatusForbidden},
		{name: "vendor token", token: vendorTok, want: http.StatusForbidden},
		{name: "garbage", token: "not-a-jwt", want: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, "/v1/portal/profile", nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("got %d want %d body %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}

type stubLoader struct {
	p   *domain.PortalPrincipal
	err error
}

func (s stubLoader) LoadPortal(context.Context, uuid.UUID) (*domain.PortalPrincipal, error) {
	return s.p, s.err
}

func (s stubLoader) LoadCurator(context.Context, uuid.UUID) (*domain.PortalPrincipal, error) {
	return s.p, s.err
}

func (s stubLoader) LoadArtist(context.Context, uuid.UUID) (*domain.PortalPrincipal, error) {
	return s.p, s.err
}

func TestPortalIdentityDeletedInternal(t *testing.T) {
	t.Parallel()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	uid := uuid.New()
	h := mw.PortalJWT(testSecret, testIssuer)(
		mw.PortalIdentity(stubLoader{err: domain.ErrUnauthorized})(ok),
	)
	tok, err := auth.MintPortalAccess(testSecret, testIssuer, uid.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/profile", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("deleted/inactive internal: got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRequirePermissionBypass(t *testing.T) {
	t.Parallel()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	uid := uuid.New()
	god := &domain.PortalPrincipal{
		UserID:         uid,
		UserInternalID: uuid.New(),
		Roles:          []string{"god_admin"},
		Bypass:         true,
	}
	admin := &domain.PortalPrincipal{
		UserID:         uid,
		UserInternalID: uuid.New(),
		Roles:          []string{"admin"},
		Permissions:    []string{"users.view"},
	}

	tok, err := auth.MintPortalAccess(testSecret, testIssuer, uid.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/users", nil)
	req.Header.Set("Authorization", "Bearer "+tok)

	h := mw.PortalJWT(testSecret, testIssuer)(
		mw.PortalIdentity(stubLoader{p: god})(
			mw.RequirePermission("users.create")(ok),
		),
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("god_admin bypass: got %d %s", rec.Code, rec.Body.String())
	}

	h2 := mw.PortalJWT(testSecret, testIssuer)(
		mw.PortalIdentity(stubLoader{p: admin})(
			mw.RequirePermission("users.create")(ok),
		),
	)
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("admin missing perm: got %d %s", rec.Code, rec.Body.String())
	}
}

func TestRequireAdmin(t *testing.T) {
	t.Parallel()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	uid := uuid.New()
	tok, err := auth.MintPortalAccess(testSecret, testIssuer, uid.String(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/activity-logs", nil)
	req.Header.Set("Authorization", "Bearer "+tok)

	editor := &domain.PortalPrincipal{
		UserID:         uid,
		UserInternalID: uuid.New(),
		Roles:          []string{"editor"},
		Permissions:    []string{domain.PermActivityLogsView},
	}
	h := mw.PortalJWT(testSecret, testIssuer)(
		mw.PortalIdentity(stubLoader{p: editor})(mw.RequireAdmin(ok)),
	)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("editor with slug: got %d", rec.Code)
	}

	admin := &domain.PortalPrincipal{
		UserID:         uid,
		UserInternalID: uuid.New(),
		Roles:          []string{domain.RoleAdmin},
	}
	h2 := mw.PortalJWT(testSecret, testIssuer)(
		mw.PortalIdentity(stubLoader{p: admin})(mw.RequireAdmin(ok)),
	)
	rec = httptest.NewRecorder()
	h2.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("admin role: got %d", rec.Code)
	}
}
