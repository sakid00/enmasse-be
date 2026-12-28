package service

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type curatorIDList struct {
	CuratorIDs []string `json:"curatorIds"`
}

func (s *PortalService) replaceCurators(ctx context.Context, actor domain.PortalPrincipal, detailID uuid.UUID, ids []uuid.UUID, before []string, reason, requestID, ip string) ([]CuratorView, error) {
	tx, q, err := s.begin(ctx, "portal event curators")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteEventCuratorsByDetail(ctx, detailID); err != nil {
		return nil, err
	}
	if err := dropRemovedVotes(ctx, q, detailID, before, ids); err != nil {
		return nil, err
	}
	if err := insertAssigned(ctx, q, detailID, ids); err != nil {
		return nil, err
	}
	after := curatorIDTexts(ids)
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_details", detailID, reason, requestID, ip, curatorIDList{before}, curatorIDList{after}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.assignedCurators(ctx, detailID)
}

func insertAssigned(ctx context.Context, q *store.Queries, detailID uuid.UUID, ids []uuid.UUID) error {
	for _, id := range ids {
		if err := q.CreateEventCurator(ctx, store.CreateEventCuratorParams{EventDetailID: detailID, CuratorID: id}); err != nil {
			return err
		}
	}
	return nil
}

func curatorIDTexts(ids []uuid.UUID) []string {
	after := make([]string, 0, len(ids))
	for _, id := range ids {
		after = append(after, id.String())
	}
	return after
}

func (s *PortalService) assignedCurators(ctx context.Context, detailID uuid.UUID) ([]CuratorView, error) {
	rows, err := s.db.Queries.ListEventCurators(ctx, detailID)
	if err != nil {
		return nil, err
	}
	out := make([]CuratorView, 0, len(rows))
	for _, row := range rows {
		out = append(out, curatorAssigned(row))
	}
	return out, nil
}

func (s *PortalService) knownCurators(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := s.db.Queries.CountLiveCuratorIDs(ctx, ids)
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return errUnknownCurator
	}
	return nil
}

func (s *PortalService) detailForList(ctx context.Context, eventID uuid.UUID) (store.EventDetail, error) {
	if _, err := s.db.Queries.GetEventList(ctx, eventID); err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal event curators")
	}
	detail, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal event detail")
	}
	detail = withCurrentPhase(detail)
	if err := requireCuration(detail.PhaseSteps); err != nil {
		return store.EventDetail{}, err
	}
	return detail, nil
}

func curatorInsert(kind string, userID *uuid.UUID, email, first, last string, events []string) (store.CreateCuratorParams, error) {
	names := trimEventNames(events)
	switch strings.TrimSpace(kind) {
	case "internal":
		if userID == nil || *userID == uuid.Nil {
			return store.CreateCuratorParams{}, errCuratorUser
		}
		return store.CreateCuratorParams{Kind: "internal", UserInternalID: userID, ParticipatedEvents: names}, nil
	case "external":
		return externalCurator(email, first, last, names)
	default:
		return store.CreateCuratorParams{}, errCuratorKind
	}
}

func externalCurator(email, first, last string, names []string) (store.CreateCuratorParams, error) {
	cleanEmail, err := cleanCuratorEmail(email)
	if err != nil {
		return store.CreateCuratorParams{}, err
	}
	cleanFirst, cleanLast, err := cleanCuratorName(first, last)
	if err != nil {
		return store.CreateCuratorParams{}, err
	}
	return store.CreateCuratorParams{
		Kind:               "external",
		Email:              &cleanEmail,
		FirstName:          &cleanFirst,
		LastName:           &cleanLast,
		ParticipatedEvents: names,
		InvitedAt:          pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	}, nil
}

func curatorUpdate(kind string, id uuid.UUID, email, first, last string, events []string) (store.UpdateCuratorParams, error) {
	params := store.UpdateCuratorParams{ID: id, ParticipatedEvents: trimEventNames(events)}
	if kind != "external" {
		return params, nil
	}
	cleanEmail, err := cleanCuratorEmail(email)
	if err != nil {
		return store.UpdateCuratorParams{}, err
	}
	cleanFirst, cleanLast, err := cleanCuratorName(first, last)
	if err != nil {
		return store.UpdateCuratorParams{}, err
	}
	params.Email = &cleanEmail
	params.FirstName = &cleanFirst
	params.LastName = &cleanLast
	return params, nil
}

func cleanCuratorEmail(raw string) (string, error) {
	email, err := cleanPortalText(raw, portalEmailMax, true, "external curator requires an email")
	if err != nil {
		return "", errCuratorEmail
	}
	if !domain.LooksLikeEmail(email) {
		return "", errCuratorEmail
	}
	return email, nil
}

func cleanCuratorName(first, last string) (string, string, error) {
	cleanFirst, err := cleanPortalText(first, portalNameMax, true, "external curator requires a name")
	if err != nil {
		return "", "", errCuratorName
	}
	cleanLast, err := cleanPortalText(last, portalNameMax, true, "external curator requires a name")
	if err != nil {
		return "", "", errCuratorName
	}
	return cleanFirst, cleanLast, nil
}

func trimEventNames(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, name)
	}
	return out
}

func dropRemovedVotes(ctx context.Context, q *store.Queries, detailID uuid.UUID, before []string, ids []uuid.UUID) error {
	kept := map[string]struct{}{}
	for _, id := range ids {
		kept[id.String()] = struct{}{}
	}
	for _, raw := range before {
		if _, ok := kept[raw]; ok {
			continue
		}
		id, err := uuid.Parse(raw)
		if err != nil {
			return err
		}
		if err := q.SoftDeleteCurationVotesByEventCurator(ctx, store.SoftDeleteCurationVotesByEventCuratorParams{
			EventDetailID: detailID,
			CuratorID:     id,
		}); err != nil {
			return err
		}
	}
	return nil
}

func assignedCuratorIDs(rows []store.ListEventCuratorsRow) []string {
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		out = append(out, row.ID.String())
	}
	return out
}

func curatorByID(ctx context.Context, q *store.Queries, id uuid.UUID) (*CuratorView, error) {
	row, err := q.GetCurator(ctx, id)
	if err != nil {
		return nil, mapNoRows(err, "curator")
	}
	view := curatorFields(row.ID, row.Kind, row.UserInternalID, row.Email, row.FirstName, row.LastName, row.ParticipatedEvents, row.InvitedAt, row.CreatedAt, row.UpdatedAt)
	return &view, nil
}

func curatorListed(row store.ListCuratorsRow) CuratorView {
	return curatorFields(row.ID, row.Kind, row.UserInternalID, row.Email, row.FirstName, row.LastName, row.ParticipatedEvents, row.InvitedAt, row.CreatedAt, row.UpdatedAt)
}

func curatorAssigned(row store.ListEventCuratorsRow) CuratorView {
	return curatorFields(row.ID, row.Kind, row.UserInternalID, row.Email, row.FirstName, row.LastName, row.ParticipatedEvents, row.InvitedAt, row.CreatedAt, row.UpdatedAt)
}

func curatorFields(id uuid.UUID, kind string, userID *uuid.UUID, email, first, last string, events []string, invited pgtype.Timestamptz, created, updated time.Time) CuratorView {
	if events == nil {
		events = []string{}
	}
	var uid *string
	if userID != nil {
		text := userID.String()
		uid = &text
	}
	return CuratorView{
		ID:                 id.String(),
		Kind:               kind,
		UserInternalID:     uid,
		Email:              email,
		FirstName:          first,
		LastName:           last,
		ParticipatedEvents: events,
		InvitedAt:          invitedText(invited),
		CreatedAt:          created.UTC().Format(time.RFC3339),
		UpdatedAt:          updated.UTC().Format(time.RFC3339),
	}
}

func invitedText(t pgtype.Timestamptz) *string {
	if !t.Valid {
		return nil
	}
	text := t.Time.UTC().Format(time.RFC3339)
	return &text
}
