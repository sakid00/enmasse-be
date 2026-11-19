package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHealthAlwaysMounted(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health: got %d", rec.Code)
	}
}

func TestInternalRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, RouterOptions{JWTServiceSecret: "test-service-secret-32-bytes-min"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/internal/profile-status/00000000-0000-0000-0000-000000000001", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("internal without jwt: got %d", rec.Code)
	}
}

func TestPasswordKeyUnavailableWithoutService(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, RouterOptions{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/password-key", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestEmailVerifyRequiresAuth(t *testing.T) {
	t.Parallel()
	h := NewRouter(nil, RouterOptions{JWTAccessSecret: "test-access-secret-32-bytes-minxx", JWTIssuer: "https://api.enmasse.id"})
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
	h := NewRouter(nil, RouterOptions{})
	var rec *httptest.ResponseRecorder
	for range 6 {
		rec = httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{}`))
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
