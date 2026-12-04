package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type ActivityLogView struct {
	ID         string          `json:"id"`
	UserID     *string         `json:"userId"`
	Action     string          `json:"action"`
	ObjectType string          `json:"objectType"`
	ObjectID   *string         `json:"objectId"`
	Reason     *string         `json:"reason"`
	Before     json.RawMessage `json:"before"`
	After      json.RawMessage `json:"after"`
	RequestID  *string         `json:"requestId"`
	IP         *string         `json:"ip"`
	CreatedAt  time.Time       `json:"createdAt"`
}

type ListActivityFilter struct {
	UserID     *uuid.UUID
	ObjectType *string
	ObjectID   *uuid.UUID
	From       *time.Time
	To         *time.Time
}

func (s *PortalService) ListActivityLogs(ctx context.Context, f ListActivityFilter) ([]ActivityLogView, error) {
	if s == nil || s.db == nil {
		return nil, domain.ErrUnavailable
	}
	rows, err := s.db.Queries.ListActivityLogs(ctx, store.ListActivityLogsParams{
		UserID:     f.UserID,
		ObjectType: f.ObjectType,
		ObjectID:   f.ObjectID,
		FromTime:   ts(f.From),
		ToTime:     ts(f.To),
	})
	if err != nil {
		return nil, fmt.Errorf("list activity logs: %w", err)
	}
	items := make([]ActivityLogView, 0, len(rows))
	for _, row := range rows {
		items = append(items, activityView(row))
	}
	return items, nil
}

func activityView(row store.ActivityLog) ActivityLogView {
	return ActivityLogView{
		ID:         row.ID.String(),
		UserID:     uuidString(row.UserID),
		Action:     row.Action,
		ObjectType: row.ObjectType,
		ObjectID:   uuidString(row.ObjectID),
		Reason:     row.Reason,
		Before:     rawOrNull(row.BeforeJson),
		After:      rawOrNull(row.AfterJson),
		RequestID:  row.RequestID,
		IP:         row.Ip,
		CreatedAt:  row.CreatedAt,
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
