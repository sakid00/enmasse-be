package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

// FeaturePrefix gates every portal route under Prefix. Prefix is the path
// after /v1/portal, such as /vendors. The longest segment-bounded match wins.
type FeaturePrefix struct {
	Prefix string
	Key    string
}

// FeatureGate is the portal flag check for one user and portal version.
type FeatureGate interface {
	FeatureOn(ctx context.Context, userID uuid.UUID, key, portalVersion string) (bool, error)
}

// RequireFeature allows the request only when key is on for this portal user.
// It uses X-Portal-Version, same as GET /feature-flags. god_admin does not skip it.
func RequireFeature(gate FeatureGate, key string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := allowFeature(gate, key, r); err != nil {
				writeFeatureError(w, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// GateFeatures applies the first matching prefix. A path with no prefix skips
// the flag check and does not require X-Portal-Version.
func GateFeatures(gate FeatureGate, prefixes []FeaturePrefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, ok := matchFeaturePrefix(r.URL.Path, prefixes)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			if err := allowFeature(gate, key, r); err != nil {
				writeFeatureError(w, err)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func allowFeature(gate FeatureGate, key string, r *http.Request) error {
	if gate == nil {
		return domain.ErrUnavailable
	}
	version := r.Header.Get(service.PortalVersionHeader)
	if err := service.ValidatePortalVersion(version); err != nil {
		return err
	}
	p, err := PrincipalFromCtx(r.Context())
	if err != nil {
		return err
	}
	on, err := gate.FeatureOn(r.Context(), p.UserID, key, version)
	if err != nil {
		return err
	}
	if !on {
		return domain.ErrForbidden
	}
	return nil
}

func matchFeaturePrefix(path string, prefixes []FeaturePrefix) (string, bool) {
	rel := portalRelativePath(path)
	bestLen := -1
	bestKey := ""
	for _, prefix := range prefixes {
		p := prefix.Prefix
		if p == "" || prefix.Key == "" {
			continue
		}
		if !strings.HasPrefix(p, "/") {
			p = "/" + p
		}
		if rel != p && !strings.HasPrefix(rel, p+"/") {
			continue
		}
		if len(p) > bestLen {
			bestLen = len(p)
			bestKey = prefix.Key
		}
	}
	if bestLen < 0 {
		return "", false
	}
	return bestKey, true
}

func portalRelativePath(path string) string {
	const base = "/v1/portal"
	if path == base {
		return "/"
	}
	if strings.HasPrefix(path, base+"/") {
		return strings.TrimSuffix(path[len(base):], "/")
	}
	return path
}

func writeFeatureError(w http.ResponseWriter, err error) {
	if ae, ok := domain.IsAppError(err); ok {
		writeAuthError(w, ae)
		return
	}
	writeAuthError(w, domain.ErrUnavailable)
}
