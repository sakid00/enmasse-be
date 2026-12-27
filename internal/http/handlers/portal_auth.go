package handlers

import (
	"context"
	"net/http"

	chiMiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalAuthHandler struct {
	svc *service.PortalService
}

func NewPortalAuthHandler(svc *service.PortalService) *PortalAuthHandler {
	return &PortalAuthHandler{svc: svc}
}

func (h *PortalAuthHandler) PasswordKey(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	jwk, err := h.svc.PasswordPublicJWK()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jwk)
}

func (h *PortalAuthHandler) EmailStatus(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	status, err := h.svc.EmailStatus(r.Context(), body.Email)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *PortalAuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Email          string `json:"email"`
		Password       string `json:"password"`
		PasswordCipher string `json:"passwordCipher"`
		TurnstileToken string `json:"turnstileToken"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	password, err := h.svc.UnwrapPassword(body.Password, body.PasswordCipher)
	if err != nil {
		writeError(w, err)
		return
	}
	sess, err := h.svc.Login(
		r.Context(),
		body.Email,
		password,
		body.TurnstileToken,
		remoteIP(r),
		chiMiddleware.GetReqID(r.Context()),
	)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sess)
}

func (h *PortalAuthHandler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Email string `json:"email"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), body.Email); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *PortalAuthHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	h.withPasswordCode(w, r, h.svc.ResetPassword)
}

func (h *PortalAuthHandler) SendOTP(w http.ResponseWriter, r *http.Request) {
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
		Purpose string `json:"purpose"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	out, err := h.svc.SendPortalOTP(r.Context(), actor, body.Purpose)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *PortalAuthHandler) ResendOTP(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Email   string `json:"email"`
		Purpose string `json:"purpose"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	out, err := h.svc.ResendOTP(r.Context(), body.Email, body.Purpose)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *PortalAuthHandler) SetPassword(w http.ResponseWriter, r *http.Request) {
	h.withPasswordCode(w, r, h.svc.SetPassword)
}

func (h *PortalAuthHandler) withPasswordCode(w http.ResponseWriter, r *http.Request, fn func(ctx context.Context, email, code, password string) error) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	var body struct {
		Email          string `json:"email"`
		Code           string `json:"code"`
		Password       string `json:"password"`
		PasswordCipher string `json:"passwordCipher"`
	}
	if err := decode(r, &body); err != nil {
		writeError(w, errBadJSON())
		return
	}
	password, err := h.svc.UnwrapPassword(body.Password, body.PasswordCipher)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := fn(r.Context(), body.Email, body.Code, password); err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
