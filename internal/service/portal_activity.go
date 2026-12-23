package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ActivityLogView struct {
	ID          string          `json:"id"`
	UserID      *string         `json:"userId"`
	ActorEmail  *string         `json:"actorEmail"`
	AccountKind *string         `json:"accountKind"`
	Action      string          `json:"action"`
	ObjectType  string          `json:"objectType"`
	ObjectID    *string         `json:"objectId"`
	ObjectName  string          `json:"objectName,omitempty"`
	Reason      *string         `json:"reason"`
	Before      json.RawMessage `json:"before"`
	After       json.RawMessage `json:"after"`
	RequestID   *string         `json:"requestId"`
	IP          *string         `json:"ip"`
	CreatedAt   time.Time       `json:"createdAt"`
}

type ListActivityFilter struct {
	ActorEmail  *string
	ObjectType  *string
	ObjectID    *uuid.UUID
	AccountKind *string
	From        *time.Time
	To          *time.Time
	Limit       int32
	Offset      int32
}

func (s *PortalService) ListActivityLogs(ctx context.Context, f ListActivityFilter) ([]ActivityLogView, int64, error) {
	if s == nil || s.db == nil {
		return nil, 0, domain.ErrUnavailable
	}
	count, err := s.db.Queries.CountActivityLogs(ctx, store.CountActivityLogsParams{
		ActorEmail:  f.ActorEmail,
		ObjectType:  f.ObjectType,
		ObjectID:    f.ObjectID,
		AccountKind: f.AccountKind,
		FromTime:    ts(f.From),
		ToTime:      ts(f.To),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("count activity logs: %w", err)
	}
	rows, err := s.db.Queries.ListActivityLogs(ctx, store.ListActivityLogsParams{
		ActorEmail:  f.ActorEmail,
		ObjectType:  f.ObjectType,
		ObjectID:    f.ObjectID,
		AccountKind: f.AccountKind,
		FromTime:    ts(f.From),
		ToTime:      ts(f.To),
		PageLimit:   f.Limit,
		PageOffset:  f.Offset,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list activity logs: %w", err)
	}
	items := make([]ActivityLogView, 0, len(rows))
	for _, row := range rows {
		view := activityView(row)
		if snapshotLabel(row.AfterJson) == "" && snapshotLabel(row.BeforeJson) == "" && row.ObjectID != nil {
			view.ObjectName = s.objectLiveName(ctx, row.ObjectType, *row.ObjectID)
		}
		items = append(items, view)
	}
	return items, count, nil
}

func (s *PortalService) objectLiveName(ctx context.Context, objectType string, id uuid.UUID) string {
	switch objectType {
	case "users":
		return s.userLiveName(ctx, id)
	case "artists":
		return s.artistLiveName(ctx, id)
	case "vendors":
		return s.vendorLiveName(ctx, id)
	case "roles":
		return s.roleLiveName(ctx, id)
	case "permissions":
		return s.permissionLiveName(ctx, id)
	case "event_list":
		return s.eventListLiveName(ctx, id)
	case "event_details":
		return s.eventDetailLiveName(ctx, id)
	case "curators":
		return s.curatorLiveName(ctx, id)
	case "curation_votes":
		return s.curationVoteLiveName(ctx, id)
	default:
		return ""
	}
}

func (s *PortalService) eventListLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetEventList(ctx, id)
	if err != nil {
		return ""
	}
	return row.Name
}

func (s *PortalService) eventDetailLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetEventDetailsByID(ctx, id)
	if err != nil {
		return ""
	}
	return s.eventListLiveName(ctx, row.EventListID)
}

func (s *PortalService) curatorLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetCurator(ctx, id)
	if err != nil {
		return ""
	}
	if name := personName(row.FirstName, row.LastName); name != "" {
		return name
	}
	return strings.TrimSpace(row.Email)
}

func (s *PortalService) curationVoteLiveName(context.Context, uuid.UUID) string {
	return "vote"
}

func (s *PortalService) userLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetUserInternalByID(ctx, id)
	if err != nil {
		return ""
	}
	if name := personName(row.FirstName, row.LastName); name != "" {
		return name
	}
	user, err := s.db.Queries.GetUserByID(ctx, row.UserID)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(user.Email)
}

func (s *PortalService) artistLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetArtistWithUser(ctx, id)
	if err != nil {
		return ""
	}
	return firstNonEmpty(row.ArtistName, personName(row.FirstName, row.LastName), row.Email)
}

func (s *PortalService) vendorLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetVendorWithUser(ctx, id)
	if err != nil {
		return ""
	}
	return firstNonEmpty(row.Name, row.Email)
}

func (s *PortalService) roleLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetRoleByID(ctx, id)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(row.Name)
}

func (s *PortalService) permissionLiveName(ctx context.Context, id uuid.UUID) string {
	row, err := s.db.Queries.GetPermissionByID(ctx, id)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(row.Slug)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if name := strings.TrimSpace(value); name != "" {
			return name
		}
	}
	return ""
}

func activityView(row store.ListActivityLogsRow) ActivityLogView {
	return ActivityLogView{
		ID:          row.ID.String(),
		UserID:      uuidString(row.UserID),
		ActorEmail:  row.ActorEmail,
		AccountKind: row.AccountKind,
		Action:      row.Action,
		ObjectType:  row.ObjectType,
		ObjectID:    uuidString(row.ObjectID),
		Reason:      row.Reason,
		Before:      rawOrNull(row.BeforeJson),
		After:       rawOrNull(row.AfterJson),
		RequestID:   row.RequestID,
		IP:          row.Ip,
		CreatedAt:   row.CreatedAt,
	}
}

func uuidString(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func rawOrNull(raw *json.RawMessage) json.RawMessage {
	if raw == nil {
		return nil
	}
	return *raw
}

func ts(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func snapshotLabel(raw *json.RawMessage) string {
	if raw == nil || len(*raw) == 0 || string(*raw) == "null" {
		return ""
	}
	fields, err := snapshotStrings(*raw)
	if err != nil {
		return ""
	}
	if s := fields["name"]; s != "" {
		return s
	}
	if s := fields["artistName"]; s != "" {
		return s
	}
	if s := personName(fields["firstName"], fields["lastName"]); s != "" {
		return s
	}
	if s := fields["email"]; s != "" {
		return s
	}
	if s := fields["slug"]; s != "" {
		return s
	}
	return fields["handle"]
}

func snapshotStrings(raw []byte) (map[string]string, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, err
	}
	fields := make(map[string]string, len(obj))
	for key, value := range obj {
		var text string
		if err := json.Unmarshal(value, &text); err != nil {
			continue
		}
		fields[key] = strings.TrimSpace(text)
	}
	return fields, nil
}

func personName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}
