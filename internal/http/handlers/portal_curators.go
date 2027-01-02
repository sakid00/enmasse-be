package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalCuratorsHandler struct {
	svc *service.PortalService
}

func NewPortalCuratorsHandler(svc *service.PortalService) *PortalCuratorsHandler {
	return &PortalCuratorsHandler{svc: svc}
}

func (h *PortalCuratorsHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestPage, (*service.PortalService).ListCurators)
}

func (h *PortalCuratorsHandler) Get(w http.ResponseWriter, r *http.Request) {
	portalGet(w, r, h.svc, (*service.PortalService).GetCurator)
}

func (h *PortalCuratorsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	portalWithReason(w, r, h.svc, (*service.PortalService).SoftDeleteCurator)
}

func (h *PortalCuratorsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	body, err := curatorBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	userID, err := optionalUUID(body.UserInternalID)
	if err != nil {
		writeError(w, err)
		return
	}
	eventListID, err := optionalUUID(body.EventListID)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.CreateCurator(
		r.Context(),
		actor,
		body.Kind,
		userID,
		eventListID,
		body.Email,
		body.FirstName,
		body.LastName,
		body.ParticipatedEvents,
		body.Reason,
		reqID,
		ip,
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalCuratorsHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
	body, err := curatorBody(r)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchCurator(r.Context(), actor, id, body.Email, body.FirstName, body.LastName, body.ParticipatedEvents, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalCuratorsHandler) ListForEvent(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := h.svc.ListEventCurators(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.CuratorView]{Items: items})
}

func (h *PortalCuratorsHandler) ReplaceForEvent(w http.ResponseWriter, r *http.Request) {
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
		Reason     string   `json:"reason"`
		CuratorIDs []string `json:"curatorIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	ids, err := parseUUIDs(body.CuratorIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	items, err := h.svc.ReplaceEventCurators(r.Context(), actor, id, ids, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.CuratorView]{Items: items})
}

func (h *PortalCuratorsHandler) CandidatePhoto(w http.ResponseWriter, r *http.Request) {
	actor, eventID, artistID, err := h.curationChild(w, r, "artistId")
	if err != nil {
		return
	}
	file, err := h.svc.CurationArtistPhoto(r.Context(), actor, eventID, artistID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalCuratorsHandler) CandidateApplication(w http.ResponseWriter, r *http.Request) {
	actor, eventID, applicationID, err := h.curationChild(w, r, "applicationId")
	if err != nil {
		return
	}
	file, err := h.svc.CurationApplicationPDF(r.Context(), actor, eventID, applicationID)
	if err != nil {
		writeError(w, err)
		return
	}
	writePDF(w, file.Body)
}

func (h *PortalCuratorsHandler) curationChild(w http.ResponseWriter, r *http.Request, child string) (domain.PortalPrincipal, uuid.UUID, uuid.UUID, error) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, err
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, domain.ErrUnavailable
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, err
	}
	childID, err := pathUUID(r, child)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, err
	}
	return actor, id, childID, nil
}

func (h *PortalCuratorsHandler) Board(w http.ResponseWriter, r *http.Request) {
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
	page, err := optionalRequestPage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.CurationBoard(r.Context(), actor, id, page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalCuratorsHandler) Toggle(w http.ResponseWriter, r *http.Request) {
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
		Reason        string `json:"reason"`
		ApplicationID string `json:"applicationId"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	applicationID, err := uuid.Parse(strings.TrimSpace(body.ApplicationID))
	if err != nil {
		writeError(w, domain.NewAppError(http.StatusBadRequest, "validation", "invalid id"))
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.ToggleVote(r.Context(), actor, id, applicationID, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalCuratorsHandler) Shortlist(w http.ResponseWriter, r *http.Request) {
	h.writeVoted(w, r, (*service.PortalService).VotedArtists)
}

func (h *PortalCuratorsHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	h.confirmVotes(w, r, (*service.PortalService).ConfirmShortlist)
}

func (h *PortalCuratorsHandler) OnboardingShortlist(w http.ResponseWriter, r *http.Request) {
	h.writeVoted(w, r, (*service.PortalService).VotedOnboardingArtists)
}

func (h *PortalCuratorsHandler) writeVoted(
	w http.ResponseWriter,
	r *http.Request,
	load func(*service.PortalService, context.Context, uuid.UUID) ([]service.ShortlistArtist, error),
) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := h.allowLeaderRead(r, id); err != nil {
		writeError(w, err)
		return
	}
	items, err := load(h.svc, r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.ShortlistArtist]{Items: items})
}

func (h *PortalCuratorsHandler) ConfirmOnboarding(w http.ResponseWriter, r *http.Request) {
	h.confirmVotes(w, r, (*service.PortalService).ConfirmOnboarding)
}

func (h *PortalCuratorsHandler) allowLeaderRead(r *http.Request, id uuid.UUID) error {
	actor, err := portalActor(r)
	if err != nil {
		return err
	}
	return h.svc.AllowEventRead(r.Context(), actor, id, domain.PermEventDetailsUpdate, "leader")
}

func (h *PortalCuratorsHandler) confirmVotes(
	w http.ResponseWriter,
	r *http.Request,
	save func(*service.PortalService, context.Context, domain.PortalPrincipal, uuid.UUID, []uuid.UUID, string, string, string) error,
) {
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
		Reason         string   `json:"reason"`
		ApplicationIDs []string `json:"applicationIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	ids, err := parseUUIDs(body.ApplicationIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	if err := save(h.svc, r.Context(), actor, id, ids, body.Reason, reqID, ip); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *PortalCuratorsHandler) Events(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.CuratorEvents(r.Context(), actor)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemList[service.CuratorEvent]{Items: items})
}

type curatorWrite struct {
	Reason             string   `json:"reason"`
	Kind               string   `json:"kind"`
	UserInternalID     string   `json:"userInternalId"`
	EventListID        string   `json:"eventListId"`
	Email              string   `json:"email"`
	FirstName          string   `json:"firstName"`
	LastName           string   `json:"lastName"`
	ParticipatedEvents []string `json:"participatedEvents"`
}

func curatorBody(r *http.Request) (curatorWrite, error) {
	var body curatorWrite
	if err := decode(r, &body); err != nil {
		return curatorWrite{}, errBadJSON()
	}
	return body, nil
}

func optionalUUID(raw string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.NewAppError(http.StatusBadRequest, "validation", "invalid id")
	}
	return &id, nil
}
