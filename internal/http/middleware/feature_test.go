package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
)

var errGateCalled = errors.New("gate called")

type fakeGate struct {
	on  bool
	err error
}

func (f fakeGate) FeatureOn(context.Context, uuid.UUID, string, string) (bool, error) {
	return f.on, f.err
}

func TestRequireFeature(t *testing.T) {
	t.Parallel()
	userID := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	tests := []struct {
		name    string
		gate    FeatureGate
		version string
		want    int
	}{
		{name: "off", gate: fakeGate{}, version: "0.1.0", want: http.StatusForbidden},
		{name: "on", gate: fakeGate{on: true}, version: "0.1.0", want: http.StatusNoContent},
		{name: "bad version", gate: fakeGate{on: true}, version: "", want: http.StatusBadRequest},
		{name: "no gate", gate: nil, version: "0.1.0", want: http.StatusServiceUnavailable},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			h := RequireFeature(tt.gate, "VENDOR")(next)
			req := httptest.NewRequest(http.MethodGet, "/v1/portal/vendors", nil)
			req.Header.Set("X-Portal-Version", tt.version)
			ctx := context.WithValue(req.Context(), contextPrincipal, domain.PortalPrincipal{
				UserID: userID,
				Roles:  []string{"admin"},
			})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req.WithContext(ctx))
			if rec.Code != tt.want {
				t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGateFeatures(t *testing.T) {
	t.Parallel()
	userID := uuid.MustParse("33333333-3333-3333-3333-333333333333")
	prefixes := []FeaturePrefix{{Prefix: "/vendors", Key: "VENDOR"}}

	tests := []struct {
		name    string
		path    string
		gate    FeatureGate
		version string
		want    int
	}{
		{name: "vendor list off", path: "/v1/portal/vendors", gate: fakeGate{}, version: "0.1.0", want: http.StatusForbidden},
		{name: "vendor id on", path: "/v1/portal/vendors/11111111-1111-1111-1111-111111111111", gate: fakeGate{on: true}, version: "0.1.0", want: http.StatusNoContent},
		{name: "vendor publish bad version", path: "/v1/portal/vendors/11111111-1111-1111-1111-111111111111/publish", gate: fakeGate{on: true}, version: "", want: http.StatusBadRequest},
		{name: "nil gate", path: "/v1/portal/vendors", gate: nil, version: "0.1.0", want: http.StatusServiceUnavailable},
		{name: "users skip the gate", path: "/v1/portal/users", gate: failIfCalled{}, version: "", want: http.StatusNoContent},
		{name: "vendors-extra skips the gate", path: "/v1/portal/vendors-extra", gate: failIfCalled{}, version: "", want: http.StatusNoContent},
		{name: "internal vendors skip the gate", path: "/v1/internal/vendors/11111111-1111-1111-1111-111111111111", gate: failIfCalled{}, version: "", want: http.StatusNoContent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := GateFeatures(tt.gate, prefixes)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}))
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			req.Header.Set("X-Portal-Version", tt.version)
			ctx := context.WithValue(req.Context(), contextPrincipal, domain.PortalPrincipal{
				UserID: userID,
				Roles:  []string{"admin"},
			})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req.WithContext(ctx))
			if rec.Code != tt.want {
				t.Fatalf("got %d body %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGateFeaturesLongestPrefix(t *testing.T) {
	t.Parallel()
	prefixes := []FeaturePrefix{
		{Prefix: "/vendors", Key: "VENDOR"},
		{Prefix: "/vendors/reports", Key: "REPORTS"},
	}
	gate := &keyGate{}
	h := GateFeatures(gate, prefixes)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodGet, "/v1/portal/vendors/reports/1", nil)
	req.Header.Set("X-Portal-Version", "0.1.0")
	ctx := context.WithValue(req.Context(), contextPrincipal, domain.PortalPrincipal{
		UserID: uuid.MustParse("33333333-3333-3333-3333-333333333333"),
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d", rec.Code)
	}
	if gate.key != "REPORTS" {
		t.Fatalf("key %q", gate.key)
	}
}

type failIfCalled struct{}

func (failIfCalled) FeatureOn(context.Context, uuid.UUID, string, string) (bool, error) {
	return false, errGateCalled
}

type keyGate struct {
	key string
}

func (g *keyGate) FeatureOn(_ context.Context, _ uuid.UUID, key, _ string) (bool, error) {
	g.key = key
	return true, nil
}
