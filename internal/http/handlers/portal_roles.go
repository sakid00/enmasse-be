package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalRolesHandler struct {
	svc *service.PortalService
}

func NewPortalRolesHandler(svc *service.PortalService) *PortalRolesHandler {
	return &PortalRolesHandler{svc: svc}
}

func (h *PortalRolesHandler) List(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	items, err := h.svc.ListRoles(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *PortalRolesHandler) Get(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := h.svc.GetRole(r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalRolesHandler) Create(w http.ResponseWriter, r *http.Request) {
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
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.CreateRole(r.Context(), actor, body.Reason, body.Slug, body.Name, body.Description, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, item)
}

func (h *PortalRolesHandler) Patch(w http.ResponseWriter, r *http.Request) {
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
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.PatchRole(r.Context(), actor, id, body.Reason, body.Name, body.Description, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *PortalRolesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	portalSoftDelete(w, r, h.svc, (*service.PortalService).SoftDeleteRole)
}

func (h *PortalRolesHandler) ReplacePermissions(w http.ResponseWriter, r *http.Request) {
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
		Reason        string   `json:"reason"`
		PermissionIDs []string `json:"permissionIds"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	ids, err := parseUUIDs(body.PermissionIDs)
	if err != nil {
		writeError(w, err)
		return
	}
	reqID, ip := reqMeta(r)
	item, err := h.svc.ReplaceRolePermissions(r.Context(), actor, id, body.Reason, ids, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
