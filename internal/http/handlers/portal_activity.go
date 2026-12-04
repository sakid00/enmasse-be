package handlers

import (
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

type PortalActivityHandler struct {
	svc *service.PortalService
}

func NewPortalActivityHandler(svc *service.PortalService) *PortalActivityHandler {
	return &PortalActivityHandler{svc: svc}
}

func (h *PortalActivityHandler) List(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil {
		writeError(w, domain.ErrUnavailable)
		return
	}
	f, err := parseActivityFilter(r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}
	items, err := h.svc.ListActivityLogs(r.Context(), f)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func parseActivityFilter(q url.Values) (service.ListActivityFilter, error) {
	var f service.ListActivityFilter
	id, err := optionalQueryUUID(q.Get("userId"), "userId")
	if err != nil {
		return f, err
	}
	f.UserID = id
	if raw := q.Get("objectType"); raw != "" {
		f.ObjectType = &raw
	}
	oid, err := optionalQueryUUID(q.Get("objectId"), "objectId")
	if err != nil {
		return f, err
	}
	f.ObjectID = oid
	from, err := optionalQueryTime(q.Get("from"), "from")
	if err != nil {
		return f, err
	}
	f.From = from
	to, err := optionalQueryTime(q.Get("to"), "to")
	if err != nil {
		return f, err
	}
	f.To = to
	return f, nil
}

func optionalQueryUUID(raw, field string) (*uuid.UUID, error) {
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return nil, domain.NewAppError(http.StatusBadRequest, "validation", "invalid "+field)
	}
	return &id, nil
}

func optionalQueryTime(raw, field string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, domain.NewAppError(http.StatusBadRequest, "validation", "invalid "+field)
	}
	return &t, nil
}
