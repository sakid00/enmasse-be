package handlers

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type itemPage[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

type itemList[T any] struct {
	Items []T `json:"items"`
}

func portalList[In any, T any](
	w http.ResponseWriter,
	r *http.Request,
	svc *service.PortalService,
	parse func(*http.Request) (In, error),
	list func(*service.PortalService, context.Context, In) ([]T, int64, error),
) {
	if svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	in, err := parse(r)
	if err != nil {
		writeError(w, err)
		return
	}
	items, total, err := list(svc, r.Context(), in)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, itemPage[T]{Items: items, Total: total})
}

func portalGet[T any](
	w http.ResponseWriter,
	r *http.Request,
	svc *service.PortalService,
	get func(*service.PortalService, context.Context, uuid.UUID) (*T, error),
) {
	if svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, err)
		return
	}
	item, err := get(svc, r.Context(), id)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}
