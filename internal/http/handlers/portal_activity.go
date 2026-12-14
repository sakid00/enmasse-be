package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/service"
)

const (
	defaultActivityLimit int32 = 100
	maxActivityLimit     int32 = 100
)

type PortalActivityHandler struct {
	svc *service.PortalService
}

func NewPortalActivityHandler(svc *service.PortalService) *PortalActivityHandler {
	return &PortalActivityHandler{svc: svc}
}

func (h *PortalActivityHandler) List(w http.ResponseWriter, r *http.Request) {
	portalList(w, r, h.svc, requestActivityFilter, (*service.PortalService).ListActivityLogs)
}

func requestActivityFilter(r *http.Request) (service.ListActivityFilter, error) {
	return parseActivityFilter(r.URL.Query())
}

func parseActivityFilter(q url.Values) (service.ListActivityFilter, error) {
	var f service.ListActivityFilter
	if raw := strings.TrimSpace(q.Get("actorEmail")); raw != "" {
		pattern := containsPattern(raw)
		f.ActorEmail = &pattern
	}
	if raw := q.Get("objectType"); raw != "" {
		f.ObjectType = &raw
	}
	if raw := q.Get("accountKind"); raw != "" {
		f.AccountKind = &raw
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
	limit, err := queryLimit(q.Get("limit"))
	if err != nil {
		return f, err
	}
	f.Limit = limit
	offset, err := queryOffset(q.Get("offset"))
	if err != nil {
		return f, err
	}
	f.Offset = offset
	return f, nil
}

func containsPattern(raw string) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(raw)
	return "%" + escaped + "%"
}

func queryLimit(raw string) (int32, error) {
	if raw == "" {
		return defaultActivityLimit, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 1 || n > int64(maxActivityLimit) {
		return 0, domain.NewAppError(http.StatusBadRequest, "validation", "invalid limit")
	}
	return int32(n), nil
}

func queryOffset(raw string) (int32, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || n < 0 {
		return 0, domain.NewAppError(http.StatusBadRequest, "validation", "invalid offset")
	}
	return int32(n), nil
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
