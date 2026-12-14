package handlers

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	mw "github.com/sakid00/enmasse-be/internal/http/middleware"
	"github.com/sakid00/enmasse-be/internal/service"
)

func portalActor(r *http.Request) (domain.PortalPrincipal, error) {
	return mw.PrincipalFromCtx(r.Context())
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, domain.ErrNotFound
	}
	return id, nil
}

func parseUUIDs(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, domain.NewAppError(http.StatusBadRequest, "validation", "invalid id")
		}
		out = append(out, id)
	}
	return out, nil
}

func reqMeta(r *http.Request) (string, string) {
	return chiMiddleware.GetReqID(r.Context()), remoteIP(r)
}

func portalWithReason[T any](
	w http.ResponseWriter,
	r *http.Request,
	svc *service.PortalService,
	del func(*service.PortalService, context.Context, domain.PortalPrincipal, uuid.UUID, string, string, string) (*T, error),
) {
	actor, err := portalActor(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if svc == nil {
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
	item, err := del(svc, r.Context(), actor, id, body.Reason, reqID, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
