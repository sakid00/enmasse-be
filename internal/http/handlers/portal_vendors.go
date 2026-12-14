package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalVendorsHandler struct {
	svc *service.PortalService
}

func NewPortalVendorsHandler(svc *service.PortalService) *PortalVendorsHandler {
	return &PortalVendorsHandler{svc: svc}
}

func (h *PortalVendorsHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestPage, (*service.PortalService).ListVendors)
}

func (h *PortalVendorsHandler) Get(w http.ResponseWriter, r *http.Request) {
	portalGet(w, r, h.svc, (*service.PortalService).GetVendor)
}

func (h *PortalVendorsHandler) Publish(w http.ResponseWriter, r *http.Request) {
	portalWithReason(w, r, h.svc, (*service.PortalService).PublishVendor)
}

func (h *PortalVendorsHandler) Withdraw(w http.ResponseWriter, r *http.Request) {
	portalWithReason(w, r, h.svc, (*service.PortalService).WithdrawVendor)
}
