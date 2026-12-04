package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalPermissionsHandler struct {
	svc *service.PortalService
}

func NewPortalPermissionsHandler(svc *service.PortalService) *PortalPermissionsHandler {
	return &PortalPermissionsHandler{svc: svc}
}

func (h *PortalPermissionsHandler) List(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.ListPermissions(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *PortalPermissionsHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.GetPermission(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalPermissionsHandler) Create(w http.ResponseWriter, r *http.Request) {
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
		Reason      string `json:"reason"`
		Slug        string `json:"slug"`
		Object      string `json:"object"`
		Action      string `json:"action"`
		Description string `json:"description"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.CreatePermission(r.Context(), actor, body.Reason, body.Slug, body.Object, body.Action, body.Description, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *PortalPermissionsHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
		Reason      string  `json:"reason"`
		Description *string `json:"description"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchPermission(r.Context(), actor, id, body.Reason, body.Description, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalPermissionsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	portalSoftDelete(w, r, h.svc, (*service.PortalService).SoftDeletePermission)
}
