package handlers

import (
	"net/http"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalPasswordHandler struct {
	svc *service.PortalService
}

func NewPortalPasswordHandler(svc *service.PortalService) *PortalPasswordHandler {
	return &PortalPasswordHandler{svc: svc}
}

func (h *PortalPasswordHandler) StartChange(w http.ResponseWriter, r *http.Request) {
	h.withPasswords(w, r, false, func(actor domain.PortalPrincipal, current, next, _ string) error {
		return h.svc.StartPasswordChange(r.Context(), actor, current, next)
	})
}

func (h *PortalPasswordHandler) Change(w http.ResponseWriter, r *http.Request) {
	h.withPasswords(w, r, true, func(actor domain.PortalPrincipal, current, next, code string) error {
		return h.svc.ChangePassword(r.Context(), actor, current, next, code)
	})
}

func (h *PortalPasswordHandler) withPasswords(
	w http.ResponseWriter,
	r *http.Request,
	needCode bool,
	fn func(actor domain.PortalPrincipal, current, next, code string) error,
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
	var body struct {
		Current               string `json:"currentPassword"`
		CurrentPasswordCipher string `json:"currentPasswordCipher"`
		Password              string `json:"password"`
		PasswordCipher        string `json:"passwordCipher"`
		Code                  string `json:"code"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	if needCode && body.Code == "" {
		writeError(w, domain.ErrOTPRequired)
		return
	}
	current, err := h.svc.UnwrapPassword(body.Current, body.CurrentPasswordCipher)
	if err != nil {
		writeError(w, err)
		return
	}
	next, err := h.svc.UnwrapPassword(body.Password, body.PasswordCipher)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := fn(actor, current, next, body.Code); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
