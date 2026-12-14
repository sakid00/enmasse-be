package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	contextPrincipal contextKey = "portalPrincipal"
)

type PortalLoader interface {
	LoadPortal(ctx context.Context, userID uuid.UUID) (*domain.PortalPrincipal, error)
}

func PortalJWT(secret, issuer string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractBearer(r)
			if token == "" {
				writeAuthError(w, domain.ErrUnauthorized)
				return
			}
			claims, err := auth.ParsePortalAccess(secret, issuer, token)
			if err == nil {
				id, perr := uuid.Parse(claims.Subject)
				if perr != nil {
					writeAuthError(w, domain.ErrUnauthorized)
					return
				}
				ctx := context.WithValue(r.Context(), contextUserID, id)
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if _, aerr := auth.ParseAccess(secret, issuer, token); aerr == nil {
				writeAuthError(w, domain.ErrForbidden)
				return
			}
			writeAuthError(w, domain.ErrUnauthorized)
		})
	}
}

func PortalIdentity(loader PortalLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if loader == nil {
				writeAuthError(w, domain.ErrUnavailable)
				return
			}
			id, err := UserIDFromCtx(r.Context())
			if err != nil {
				writeAuthError(w, domain.ErrUnauthorized)
				return
			}
			p, err := loader.LoadPortal(r.Context(), id)
			if err != nil {
				writeAuthError(w, toAppError(err))
				return
			}
			if p == nil || len(p.Roles) == 0 {
				writeAuthError(w, domain.ErrUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), contextPrincipal, *p)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := PrincipalFromCtx(r.Context())
		if err != nil {
			writeAuthError(w, domain.ErrUnauthorized)
			return
		}
		if !p.CanReadActivity() {
			writeAuthError(w, domain.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequirePermission(slug string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := PrincipalFromCtx(r.Context())
			if err != nil {
				writeAuthError(w, domain.ErrUnauthorized)
				return
			}
			if !p.Allows(slug) {
				writeAuthError(w, domain.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func PrincipalFromCtx(ctx context.Context) (domain.PortalPrincipal, error) {
	p, ok := ctx.Value(contextPrincipal).(domain.PortalPrincipal)
	if !ok {
		return domain.PortalPrincipal{}, domain.ErrUnauthorized
	}
	return p, nil
}

func toAppError(err error) *domain.AppError {
	if ae, ok := domain.IsAppError(err); ok {
		return ae
	}
	return domain.ErrUnavailable
}
