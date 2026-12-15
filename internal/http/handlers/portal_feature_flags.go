package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalFeatureFlagsHandler struct {
	svc *service.PortalService
}

func NewPortalFeatureFlagsHandler(svc *service.PortalService) *PortalFeatureFlagsHandler {
	return &PortalFeatureFlagsHandler{svc: svc}
}

func RequirePortalVersion(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := service.ValidatePortalVersion(r.Header.Get(service.PortalVersionHeader)); err != nil {
			writeError(w, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *PortalFeatureFlagsHandler) Get(w http.ResponseWriter, r *http.Request) {
	p, err := mw.PrincipalFromCtx(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	keys, err := h.svc.FeatureKeys(r.Context(), p.UserID, r.Header.Get(service.PortalVersionHeader))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Keys []string `json:"keys"`
	}{Keys: keys})
}
