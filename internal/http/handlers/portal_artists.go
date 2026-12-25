package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalArtistsHandler struct {
	svc *service.PortalService
}

func NewPortalArtistsHandler(svc *service.PortalService) *PortalArtistsHandler {
	return &PortalArtistsHandler{svc: svc}
}

func (h *PortalArtistsHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestPage, (*service.PortalService).ListArtists)
}

func (h *PortalArtistsHandler) Get(w http.ResponseWriter, r *http.Request) {
	portalGet(w, r, h.svc, (*service.PortalService).GetArtist)
}

func (h *PortalArtistsHandler) GetProfilePhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "profile")
}

func (h *PortalArtistsHandler) GetPassportPhoto(w http.ResponseWriter, r *http.Request) {
	h.getPhoto(w, r, "passport")
}

func (h *PortalArtistsHandler) getPhoto(w http.ResponseWriter, r *http.Request, kind string) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.ArtistPhoto(r.Context(), id, kind)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalArtistsHandler) Patch(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Reason               string   `json:"reason"`
		ParticipatedEventIds []string `json:"participatedEventIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	eventIDs, err := parseUUIDs(body.ParticipatedEventIds)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchArtistEvents(r.Context(), actor, id, eventIDs, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
