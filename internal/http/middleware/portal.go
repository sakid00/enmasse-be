package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/auth"
	"github.com/sakid00/enmasse-be/internal/domain"
)

const (
	contextPrincipal  contextKey = "portalPrincipal"
	contextCuratorID  contextKey = "curatorID"
	contextPortalRole contextKey = "portalRole"
)

type PortalLoader interface {
	LoadPortal(ctx context.Context, userID uuid.UUID) (*domain.PortalPrincipal, error)
	LoadCurator(ctx context.Context, curatorID uuid.UUID) (*domain.PortalPrincipal, error)
	LoadArtist(ctx context.Context, userID uuid.UUID) (*domain.PortalPrincipal, error)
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
				key := contextUserID
				if claims.Role == domain.RoleCurator {
					key = contextCuratorID
				}
				ctx := context.WithValue(r.Context(), key, id)
				ctx = context.WithValue(ctx, contextPortalRole, claims.Role)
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
			p, err := loadPrincipal(r, loader)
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
	return RequireAnyPermission(slug)
}

func RequireAnyPermission(slugs ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := PrincipalFromCtx(r.Context())
			if err != nil {
				writeAuthError(w, domain.ErrUnauthorized)
				return
			}
			if !allowsAny(p, slugs) {
				writeAuthError(w, domain.ErrForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func allowsAny(p domain.PortalPrincipal, slugs []string) bool {
	for _, slug := range slugs {
		if p.Allows(slug) {
			return true
		}
	}
	return false
}

func loadPrincipal(r *http.Request, loader PortalLoader) (*domain.PortalPrincipal, error) {
	if id, ok := curatorIDFromCtx(r.Context()); ok {
		return loader.LoadCurator(r.Context(), id)
	}
	id, err := UserIDFromCtx(r.Context())
	if err != nil {
		return nil, domain.ErrUnauthorized
	}
	if portalRoleFromCtx(r.Context()) == domain.RoleArtist {
		return loader.LoadArtist(r.Context(), id)
	}
	return loader.LoadPortal(r.Context(), id)
}

func portalRoleFromCtx(ctx context.Context) string {
	role, _ := ctx.Value(contextPortalRole).(string)
	return role
}

func RequireInternal(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := PrincipalFromCtx(r.Context())
		if err != nil {
			writeAuthError(w, domain.ErrUnauthorized)
			return
		}
		if p.ArtistID != uuid.Nil || p.CuratorID != uuid.Nil || p.UserInternalID == uuid.Nil {
			writeAuthError(w, domain.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequireArtist(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := PrincipalFromCtx(r.Context())
		if err != nil {
			writeAuthError(w, domain.ErrUnauthorized)
			return
		}
		if p.ArtistID == uuid.Nil {
			writeAuthError(w, domain.ErrForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func curatorIDFromCtx(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(contextCuratorID).(uuid.UUID)
	if !ok || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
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
