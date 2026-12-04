package handlers

import (
	"net/http"

	chiMiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/sakid00/enmasse-be/internal/domain"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalProfileHandler struct {
	svc *service.PortalService
}

func NewPortalProfileHandler(svc *service.PortalService) *PortalProfileHandler {
	return &PortalProfileHandler{svc: svc}
}

func (h *PortalProfileHandler) Get(w http.ResponseWriter, r *http.Request) {
	p, err := mw.PrincipalFromCtx(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	out, err := h.svc.Profile(r.Context(), p)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *PortalProfileHandler) Patch(w http.ResponseWriter, r *http.Request) {
	p, err := mw.PrincipalFromCtx(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Reason         string  `json:"reason"`
		FirstName      *string `json:"firstName"`
		LastName       *string `json:"lastName"`
		Address        *string `json:"address"`
		Province       *string `json:"province"`
		City           *string `json:"city"`
		District       *string `json:"district"`
		WhatsappNumber *string `json:"whatsappNumber"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	view, err := h.svc.PatchOwnProfile(r.Context(), p, service.PatchOwnProfileInput{
		Reason:         body.Reason,
		FirstName:      body.FirstName,
		LastName:       body.LastName,
		Address:        body.Address,
		Province:       body.Province,
		City:           body.City,
		District:       body.District,
		WhatsappNumber: body.WhatsappNumber,
	}, chiMiddleware.GetReqID(r.Context()), remoteIP(r))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
