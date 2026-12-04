package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalUsersHandler struct {
	svc *service.PortalService
}

func NewPortalUsersHandler(svc *service.PortalService) *PortalUsersHandler {
	return &PortalUsersHandler{svc: svc}
}

func (h *PortalUsersHandler) List(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.ListUserInternal(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *PortalUsersHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.GetUserInternal(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalUsersHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Reason         string   `json:"reason"`
		Email          string   `json:"email"`
		FirstName      string   `json:"firstName"`
		LastName       string   `json:"lastName"`
		Address        string   `json:"address"`
		Province       string   `json:"province"`
		City           string   `json:"city"`
		District       string   `json:"district"`
		WhatsappNumber string   `json:"whatsappNumber"`
		RoleIDs        []string `json:"roleIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	roleIDs, err := parseUUIDs(body.RoleIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.InviteUserInternal(r.Context(), actor, service.InviteInternalInput{
		Reason:         body.Reason,
		Email:          body.Email,
		FirstName:      body.FirstName,
		LastName:       body.LastName,
		Address:        body.Address,
		Province:       body.Province,
		City:           body.City,
		District:       body.District,
		WhatsappNumber: body.WhatsappNumber,
		RoleIDs:        roleIDs,
	}, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *PortalUsersHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
		Reason         string  `json:"reason"`
		FirstName      *string `json:"firstName"`
		LastName       *string `json:"lastName"`
		Address        *string `json:"address"`
		Province       *string `json:"province"`
		City           *string `json:"city"`
		District       *string `json:"district"`
		WhatsappNumber *string `json:"whatsappNumber"`
		Active         *bool   `json:"active"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchUserInternal(r.Context(), actor, id, service.PatchUserInternalInput{
		Reason:         body.Reason,
		FirstName:      body.FirstName,
		LastName:       body.LastName,
		Address:        body.Address,
		Province:       body.Province,
		City:           body.City,
		District:       body.District,
		WhatsappNumber: body.WhatsappNumber,
		Active:         body.Active,
	}, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalUsersHandler) Delete(w http.ResponseWriter, r *http.Request) {
	portalSoftDelete(w, r, h.svc, (*service.PortalService).SoftDeleteUserInternal)
}

func (h *PortalUsersHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := h.svc.ListUserInternalRoles(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *PortalUsersHandler) ReplaceRoles(w http.ResponseWriter, r *http.Request) {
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
		Reason  string   `json:"reason"`
		RoleIDs []string `json:"roleIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	roleIDs, err := parseUUIDs(body.RoleIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	items, err := h.svc.ReplaceUserInternalRoles(r.Context(), actor, id, body.Reason, roleIDs, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
