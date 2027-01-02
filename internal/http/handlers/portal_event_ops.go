package handlers

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

func (h *PortalEventsHandler) Staff(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.eventActor(w, r)
	if !ok {
		return
	}
	item, err := h.svc.ListEventStaff(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) ReplaceStaff(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.eventActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason           string   `json:"reason"`
		LeaderIDs        []string `json:"leaderIds"`
		ArtistManagerIDs []string `json:"artistManagerIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	leaders, err := parseUUIDs(body.LeaderIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	managers, err := parseUUIDs(body.ArtistManagerIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.ReplaceEventStaff(r.Context(), actor, id, leaders, managers, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) ArtistReview(w http.ResponseWriter, r *http.Request) {
	actor, eventID, artistID, ok := h.reviewActor(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetEventArtistReview(r.Context(), actor, eventID, artistID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) AcceptArtistReview(w http.ResponseWriter, r *http.Request) {
	h.saveArtistReview(w, r, false)
}

func (h *PortalEventsHandler) SendBackArtistReview(w http.ResponseWriter, r *http.Request) {
	h.saveArtistReview(w, r, true)
}

func (h *PortalEventsHandler) ArtistReviewPhoto(w http.ResponseWriter, r *http.Request) {
	actor, eventID, artistID, ok := h.reviewActor(w, r)
	if !ok {
		return
	}
	file, err := h.svc.EventArtistReviewPhoto(r.Context(), actor, eventID, artistID, r.URL.Query().Get("kind"))
	if err != nil {
		writeError(w, err)
		return
	}
	writePhoto(w, file.ContentType, file.Body)
}

func (h *PortalEventsHandler) saveArtistReview(w http.ResponseWriter, r *http.Request, sendBack bool) {
	actor, eventID, artistID, ok := h.reviewActor(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string   `json:"reason"`
		Fields []string `json:"fields"`
		Note   string   `json:"note"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.reviewWrite(r, actor, eventID, artistID, sendBack, body.Fields, body.Note, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalEventsHandler) reviewWrite(
	r *http.Request,
	actor domain.PortalPrincipal,
	eventID, artistID uuid.UUID,
	sendBack bool,
	fields []string,
	note, reason, requestID, ip string,
) (*service.ArtistReviewView, error) {
	if sendBack {
		return h.svc.SendBackEventArtistReview(r.Context(), actor, eventID, artistID, fields, note, reason, requestID, ip)
	}
	return h.svc.AcceptEventArtistReview(r.Context(), actor, eventID, artistID, reason, requestID, ip)
}

func (h *PortalEventsHandler) eventActor(w http.ResponseWriter, r *http.Request) (domain.PortalPrincipal, uuid.UUID, bool) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return domain.PortalPrincipal{}, uuid.Nil, false
	}
	return staffPathActor(w, r)
}

func (h *PortalEventsHandler) reviewActor(w http.ResponseWriter, r *http.Request) (domain.PortalPrincipal, uuid.UUID, uuid.UUID, bool) {
	actor, eventID, ok := h.eventActor(w, r)
	if !ok {
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, false
	}
	artistID, err := pathUUID(r, "artistId")
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, uuid.Nil, false
	}
	return actor, eventID, artistID, true
}

type PortalIssueTicketsHandler struct {
	svc *service.PortalService
}

func NewPortalIssueTicketsHandler(svc *service.PortalService) *PortalIssueTicketsHandler {
	return &PortalIssueTicketsHandler{svc: svc}
}

func (h *PortalIssueTicketsHandler) List(w http.ResponseWriter, r *http.Request) {
	actor, page, ok := h.staffPage(w, r)
	if !ok {
		return
	}
	items, total, err := h.svc.ListIssueTickets(r.Context(), actor, page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemPage[service.IssueTicketView]{Items: items, Total: total})
}

func (h *PortalIssueTicketsHandler) Get(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.staffTicket(w, r)
	if !ok {
		return
	}
	item, err := h.svc.GetIssueTicket(r.Context(), actor, id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalIssueTicketsHandler) Fix(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.staffTicket(w, r)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
		Report string `json:"report"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.FixIssueTicket(r.Context(), actor, id, body.Report, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalIssueTicketsHandler) Escalate(w http.ResponseWriter, r *http.Request) {
	actor, id, ok := h.staffTicket(w, r)
	if !ok {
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
	item, err := h.svc.EscalateIssueTicket(r.Context(), actor, id, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) Tickets(w http.ResponseWriter, r *http.Request) {
	writeArtistEventPage(h, w, r, h.svc.ListArtistTickets)
}

func (h *PortalArtistSelfHandler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.CreateArtistTicket(r.Context(), actor, eventID, body.Subject, body.Body, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) Feedback(w http.ResponseWriter, r *http.Request) {
	writeArtistEventPage(h, w, r, h.svc.ListArtistFeedback)
}

func writeArtistEventPage[T any](
	h *PortalArtistSelfHandler,
	w http.ResponseWriter,
	r *http.Request,
	list func(context.Context, domain.PortalPrincipal, uuid.UUID, service.Page) ([]T, int64, error),
) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	page, err := requestPage(r)
	if err != nil {
		writeError(w, err)
		return
	}
	items, total, err := list(r.Context(), actor, eventID, page)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemPage[T]{Items: items, Total: total})
}

func (h *PortalArtistSelfHandler) ResolveFeedback(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	feedbackID, err := pathUUID(r, "feedbackId")
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.ResolveArtistFeedback(r.Context(), actor, eventID, feedbackID, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalArtistSelfHandler) Ticket(w http.ResponseWriter, r *http.Request) {
	actor, eventID, err := h.artistEvent(r)
	if err != nil {
		writeError(w, err)
		return
	}
	ticketID, err := pathUUID(r, "ticketId")
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.GetArtistTicket(r.Context(), actor, eventID, ticketID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalIssueTicketsHandler) staffPage(w http.ResponseWriter, r *http.Request) (domain.PortalPrincipal, service.Page, bool) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, service.Page{}, false
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return domain.PortalPrincipal{}, service.Page{}, false
	}
	page, err := requestPage(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, service.Page{}, false
	}
	return actor, page, true
}

func (h *PortalIssueTicketsHandler) staffTicket(w http.ResponseWriter, r *http.Request) (domain.PortalPrincipal, uuid.UUID, bool) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return domain.PortalPrincipal{}, uuid.Nil, false
	}
	return staffPathActor(w, r)
}

func staffPathActor(w http.ResponseWriter, r *http.Request) (domain.PortalPrincipal, uuid.UUID, bool) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, false
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return domain.PortalPrincipal{}, uuid.Nil, false
	}
	return actor, id, true
}
