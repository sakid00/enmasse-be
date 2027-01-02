package handlers

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalEventsHandler struct {
	svc *service.PortalService
}

func NewPortalEventsHandler(svc *service.PortalService) *PortalEventsHandler {
	return &PortalEventsHandler{svc: svc}
}

func (h *PortalEventsHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestPage, (*service.PortalService).ListEvents)
}

func (h *PortalEventsHandler) Groups(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.ListEventGroups(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.EventGroupView]{Items: items})
}

func (h *PortalEventsHandler) OpenCall(w http.ResponseWriter, r *http.Request) {
	id, page, q, err := h.eventIntake(w, r)
	if err != nil {
		return
	}
	if err := h.allowLeaderRead(r, id, domain.PermEventDetailsView); err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.ListEventOpenCall(r.Context(), id, page, q)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) RegisteredArtists(w http.ResponseWriter, r *http.Request) {
	id, page, q, err := h.eventIntake(w, r)
	if err != nil {
		return
	}
	if err := h.allowLeaderRead(r, id, domain.PermEventDetailsView); err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.ListEventRegisteredArtists(r.Context(), id, page, q)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) RegisteredArtistPhoto(w http.ResponseWriter, r *http.Request) {
	id, artistID, err := h.eventChild(w, r, "artistId")
	if err != nil {
		return
	}
	if err := h.allowLeaderRead(r, id, domain.PermEventDetailsView); err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.EventRegisteredArtistPhoto(r.Context(), id, artistID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalEventsHandler) OpenCallApplication(w http.ResponseWriter, r *http.Request) {
	id, applicationID, err := h.eventChild(w, r, "applicationId")
	if err != nil {
		return
	}
	if err := h.allowLeaderRead(r, id, domain.PermEventDetailsView); err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.EventOpenCallApplication(r.Context(), id, applicationID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, file.Body)
}

func (h *PortalEventsHandler) Artists(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := h.svc.ListEventArtistsFor(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.EventArtistView]{Items: items})
}

func (h *PortalEventsHandler) Artist(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	artistID, err := pathUUID(r, "artistId")
	if err != nil {
		writeError(w, err)
		return
	}
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.GetEventArtistFor(r.Context(), actor, id, artistID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) ArtistProductPhoto(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	artistID, err := pathUUID(r, "artistId")
	if err != nil {
		writeError(w, err)
		return
	}
	productID, err := pathUUID(r, "productId")
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.allowEventRead(r, id); err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.EventArtistProductPhoto(r.Context(), id, artistID, productID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalEventsHandler) GetTradingTerms(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.allowEventRead(r, id); err != nil {
		writeError(w, err)
		return
	}
	file, err := h.svc.EventTradingTerms(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, file.Body)
}

func (h *PortalEventsHandler) PutTradingTerms(w http.ResponseWriter, r *http.Request) {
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
	upload, err := readTermsUpload(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PutEventTradingTerms(r.Context(), actor, id, upload.File, upload.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) eventChild(w http.ResponseWriter, r *http.Request, child string) (uuid.UUID, uuid.UUID, error) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return uuid.Nil, uuid.Nil, domain.ErrUnavailable
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return uuid.Nil, uuid.Nil, err
	}
	childID, err := pathUUID(r, child)
	if err != nil {
		writeError(w, err)
		return uuid.Nil, uuid.Nil, err
	}
	return id, childID, nil
}

func (h *PortalEventsHandler) eventPage(w http.ResponseWriter, r *http.Request) (uuid.UUID, *service.Page, error) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return uuid.Nil, nil, domain.ErrUnavailable
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return uuid.Nil, nil, err
	}
	page, err := optionalRequestPage(r)
	if err != nil {
		writeError(w, err)
		return uuid.Nil, nil, err
	}
	return id, page, nil
}

func (h *PortalEventsHandler) eventIntake(w http.ResponseWriter, r *http.Request) (uuid.UUID, *service.Page, string, error) {
	id, page, err := h.eventPage(w, r)
	if err != nil {
		return uuid.Nil, nil, "", err
	}
	return id, page, intakeQuery(r), nil
}

func intakeQuery(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("q"))
}

func (h *PortalEventsHandler) Get(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.eventActor(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetEventFor(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) Overview(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.eventActor(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetEventOverviewFor(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) allowEventRead(r *http.Request, id uuid.UUID) error {
	actor, err := portalActor(r)
	if err != nil {
		return err
	}
	return h.svc.AllowEventRead(r.Context(), actor, id, domain.PermEventListView, "leader", "artist_manager")
}

func (h *PortalEventsHandler) allowLeaderRead(r *http.Request, id uuid.UUID, slug string) error {
	actor, err := portalActor(r)
	if err != nil {
		return err
	}
	return h.svc.AllowEventRead(r.Context(), actor, id, slug, "leader")
}

func (h *PortalEventsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	body, err := eventBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.CreateEvent(r.Context(), actor, body.Name, body.Status, body.Reason, reqID, ip, body.Details)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
	body, err := eventBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchEvent(r.Context(), actor, id, body.Name, body.Status, body.Reason, reqID, ip, body.Details)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) PatchDetails(w http.ResponseWriter, r *http.Request) {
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
		Reason  string                   `json:"reason"`
		Details service.EventDetailInput `json:"details"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchEventDetails(r.Context(), actor, id, body.Reason, reqID, ip, body.Details)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) CompletePhase(w http.ResponseWriter, r *http.Request) {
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
		Reason string `json:"reason"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	if err := h.svc.CompletePhase(r.Context(), actor, id, body.Reason, reqID, ip); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *PortalEventsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	portalWithReason(w, r, h.svc, (*service.PortalService).SoftDeleteEvent)
}

type eventWriteBody struct {
	Reason  string                    `json:"reason"`
	Name    string                    `json:"name"`
	Status  string                    `json:"status"`
	Details *service.EventDetailInput `json:"details"`
}

func eventBody(r *http.Request) (eventWriteBody, error) {
	var body eventWriteBody
	if err := decode(r, &body); err != nil {
		return eventWriteBody{}, errBadJSON()
	}
	return body, nil
}
