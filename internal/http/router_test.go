package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/auth"
)

func TestHealthAlwaysMounted(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health: got %d", rec.Code)
	}
}

func TestInternalRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{JWTServiceSecret: "test-service-secret-32-bytes-min"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/internal/profile-status/00000000-0000-0000-0000-000000000001", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("internal without jwt: got %d", rec.Code)
	}
}

func TestPasswordKeyUnavailableWithoutService(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/password-key", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestEmailVerifyRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: "test-access-secret-32-bytes-minxx", JWTIssuer: "https://api.enmasse.id"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/email/verify/send", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("verify send without jwt: got %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/auth/email/verify", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("verify without jwt: got %d", rec.Code)
	}
}

func TestLoginRateLimitReturnsJSON(t *testing.T) {
	t.Parallel()
	assertRateLimitedJSON(t, "/v1/auth/login", 6)
}

func TestPortalProfileRequiresAuth(t *testing.T) {
	t.Parallel()
	const (
		secret = "test-access-secret-32-bytes-minxx"
		issuer = "https://api.enmasse.id"
	)
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: secret, JWTIssuer: issuer})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/portal/profile", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("portal/profile without jwt: got %d", rec.Code)
	}

	artistTok, err := auth.MintAccess(secret, issuer, uuid.NewString(), "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/profile", nil)
	req.Header.Set("Authorization", "Bearer "+artistTok)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("portal/profile artist jwt: got %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPortalFeatureFlagsRequiresAuth(t *testing.T) {
	t.Parallel()
	const (
		secret = "test-access-secret-32-bytes-minxx"
		issuer = "https://api.enmasse.id"
	)
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: secret, JWTIssuer: issuer})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/portal/feature-flags", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("feature-flags without jwt: got %d", rec.Code)
	}

	artistTok, err := auth.MintAccess(secret, issuer, uuid.NewString(), "artist", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/feature-flags", nil)
	req.Header.Set("Authorization", "Bearer "+artistTok)
	req.Header.Set("X-Portal-Version", "0.1.0")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("feature-flags artist jwt: got %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPortalFeatureFlagsRejectsBadVersion(t *testing.T) {
	t.Parallel()
	const (
		secret = "test-access-secret-32-bytes-minxx"
		issuer = "https://api.enmasse.id"
	)
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: secret, JWTIssuer: issuer})
	portalTok, err := auth.MintPortalAccess(secret, issuer, uuid.NewString(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/feature-flags", nil)
	req.Header.Set("Authorization", "Bearer "+portalTok)
	h.ServeHTTP(rec, req)
	assertPortalVersionRejected(t, rec)

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/v1/portal/feature-flags", nil)
	req.Header.Set("Authorization", "Bearer "+portalTok)
	req.Header.Set("X-Portal-Version", "nope")
	h.ServeHTTP(rec, req)
	assertPortalVersionRejected(t, rec)
}

func assertPortalVersionRejected(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "validation" {
		t.Fatalf("code %q", body.Error.Code)
	}
}

func TestPortalArtistsRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/portal/artists", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("artists without jwt: got %d", rec.Code)
	}
}

func TestPortalVendorsRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/portal/vendors", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("vendors without jwt: got %d", rec.Code)
	}
}

func TestPortalPasswordKeyUnavailableWithoutService(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/portal/password-key", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestPortalLoginRateLimitReturnsJSON(t *testing.T) {
	t.Parallel()
	assertRateLimitedJSON(t, "/v1/portal/login", 6)
}

func TestPortalEmailStatusUnavailableWithoutService(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/portal/email/status", strings.NewReader(`{"email":"ada@enmasse.id"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPortalForgotPasswordUnavailableWithoutService(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/portal/password/forgot", strings.NewReader(`{"email":"not-an-email"}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
	}
}

func TestPortalForgotPasswordRateLimitReturnsJSON(t *testing.T) {
	t.Parallel()
	assertRateLimitedJSON(t, "/v1/portal/password/forgot", 6)
}

func TestPortalEmailStatusRateLimitReturnsJSON(t *testing.T) {
	t.Parallel()
	assertRateLimitedJSON(t, "/v1/portal/email/status", 11)
}

func assertRateLimitedJSON(t *testing.T, path string, n int) {
	t.Helper()
	h := NewRouter(nil, nil, RouterOptions{})
	var rec *httptest.ResponseRecorder
	for range n {
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
	}
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("json: %v body %s", err, rec.Body.String())
	}
	if body.Error.Code != "otp_rate_limited" {
		t.Fatalf("code: %s", body.Error.Code)
	}
}

func TestPortalProtectedRoutesRequireAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: "test-access-secret-32-bytes-minxx", JWTIssuer: "https://api.enmasse.id"})
	paths := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/portal/users"},
		{http.MethodPost, "/v1/portal/users"},
		{http.MethodGet, "/v1/portal/roles"},
		{http.MethodGet, "/v1/portal/permissions"},
		{http.MethodGet, "/v1/portal/activity-logs"},
		{http.MethodPost, "/v1/portal/otp/send"},
		{http.MethodPost, "/v1/portal/password/change/start"},
		{http.MethodPost, "/v1/portal/password/change"},
	}
	for _, p := range paths {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(p.method, p.path, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: got %d", p.method, p.path, rec.Code)
		}
	}
}

func TestAuthLoginIsNotPortal(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code == http.StatusNotFound {
		t.Fatal("/v1/auth/login must remain mounted")
	}
}

func TestPortalProfilePatchRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, nil, RouterOptions{JWTAccessSecret: "test-access-secret-32-bytes-minxx", JWTIssuer: "https://api.enmasse.id"})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/v1/portal/profile", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("patch without jwt: got %d", rec.Code)
	}
}
