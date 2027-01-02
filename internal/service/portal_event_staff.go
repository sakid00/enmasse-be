package service

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

type EventStaffView struct {
	ID             string `json:"id"`
	UserInternalID string `json:"userInternalId"`
	Role           string `json:"role"`
	FirstName      string `json:"firstName"`
	LastName       string `json:"lastName"`
	Email          string `json:"email"`
}

type EventStaffList struct {
	Leaders        []EventStaffView `json:"leaders"`
	ArtistManagers []EventStaffView `json:"artistManagers"`
	MyRoles        []string         `json:"myRoles"`
}

func (s *PortalService) ListEventStaff(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (*EventStaffList, error) {
	if err := s.requireEventTeam(ctx, actor, eventID); err != nil {
		return nil, err
	}
	if _, err := s.db.Queries.GetEventList(ctx, eventID); err != nil {
		return nil, mapNoRows(err, "portal event staff")
	}
	return s.eventStaffList(ctx, actor, eventID)
}

func (s *PortalService) ReplaceEventStaff(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, leaderIDs, managerIDs []uuid.UUID, reason, requestID, ip string) (*EventStaffList, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := s.requireGodAdmin(actor); err != nil {
		return nil, err
	}
	if _, err := s.detailForList(ctx, eventID); err != nil {
		return nil, err
	}
	leaderIDs = uniqueIDs(leaderIDs)
	managerIDs = uniqueIDs(managerIDs)
	if err := oneStaffID(leaderIDs, errOneEventLeader); err != nil {
		return nil, err
	}
	if err := oneStaffID(managerIDs, errOneArtistManager); err != nil {
		return nil, err
	}
	if err := distinctStaff(leaderIDs, managerIDs); err != nil {
		return nil, err
	}
	if err := s.knownStaffUsers(ctx, leaderIDs, managerIDs); err != nil {
		return nil, err
	}
	before, err := s.eventStaffList(ctx, actor, eventID)
	if err != nil {
		return nil, err
	}
	if err := s.writeEventStaff(ctx, actor, eventID, leaderIDs, managerIDs, reason, requestID, ip, before); err != nil {
		return nil, err
	}
	return s.eventStaffList(ctx, actor, eventID)
}

func (s *PortalService) eventStaffList(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (*EventStaffList, error) {
	rows, err := s.db.Queries.ListEventStaff(ctx, eventID)
	if err != nil {
		return nil, err
	}
	out := &EventStaffList{
		Leaders:        []EventStaffView{},
		ArtistManagers: []EventStaffView{},
		MyRoles:        []string{},
	}
	for _, row := range rows {
		view := eventStaffView(row)
		if row.Role == eventRoleLeader {
			out.Leaders = append(out.Leaders, view)
			continue
		}
		out.ArtistManagers = append(out.ArtistManagers, view)
	}
	roles, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return nil, err
	}
	out.MyRoles = roles
	return out, nil
}

func oneStaffID(ids []uuid.UUID, tooMany error) error {
	if len(ids) > 1 {
		return tooMany
	}
	return nil
}

func distinctStaff(leaderIDs, managerIDs []uuid.UUID) error {
	if len(leaderIDs) == 1 && len(managerIDs) == 1 && leaderIDs[0] == managerIDs[0] {
		return domain.NewAppError(http.StatusBadRequest, "validation", "leader and artist manager must be different people")
	}
	return nil
}

func (s *PortalService) knownStaffUsers(ctx context.Context, groups ...[]uuid.UUID) error {
	for _, ids := range groups {
		for _, id := range ids {
			if _, err := s.db.Queries.GetUserInternalByID(ctx, id); err != nil {
				return mapNoRows(err, "portal event staff user")
			}
		}
	}
	return nil
}

func (s *PortalService) writeEventStaff(
	ctx context.Context,
	actor domain.PortalPrincipal,
	eventID uuid.UUID,
	leaderIDs, managerIDs []uuid.UUID,
	reason, requestID, ip string,
	before *EventStaffList,
) error {
	tx, q, err := s.begin(ctx, "portal event staff")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteEventStaff(ctx, eventID); err != nil {
		return err
	}
	if err := insertEventStaff(ctx, q, eventID, eventRoleLeader, leaderIDs); err != nil {
		return err
	}
	if err := insertEventStaff(ctx, q, eventID, eventRoleArtistManager, managerIDs); err != nil {
		return err
	}
	after := staffActivity{Leaders: uuidStrings(leaderIDs), ArtistManagers: uuidStrings(managerIDs)}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_staff", eventID, reason, requestID, ip, before, after); err != nil {
		return err
	}
	return commit(ctx, tx, "portal event staff")
}

func insertEventStaff(ctx context.Context, q *store.Queries, eventID uuid.UUID, role string, ids []uuid.UUID) error {
	for _, id := range ids {
		if _, err := q.CreateEventStaff(ctx, store.CreateEventStaffParams{
			EventListID:    eventID,
			UserInternalID: id,
			Role:           role,
		}); err != nil {
			return err
		}
	}
	return nil
}

func eventStaffView(row store.ListEventStaffRow) EventStaffView {
	return EventStaffView{
		ID:             row.ID.String(),
		UserInternalID: row.UserInternalID.String(),
		Role:           row.Role,
		FirstName:      row.FirstName,
		LastName:       row.LastName,
		Email:          row.Email,
	}
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

type staffActivity struct {
	Leaders        []string `json:"leaders"`
	ArtistManagers []string `json:"artistManagers"`
}

func (s *PortalService) staffRolesByEvent(ctx context.Context, actor domain.PortalPrincipal) (map[uuid.UUID][]string, error) {
	rows, err := s.db.Queries.ListEventStaffRolesByUser(ctx, actor.UserInternalID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]string{}
	for _, row := range rows {
		out[row.EventListID] = append(out[row.EventListID], row.Role)
	}
	return out, nil
}

func (s *PortalService) allEventGroups(ctx context.Context, roles map[uuid.UUID][]string) ([]EventGroupView, error) {
	rows, err := s.db.Queries.ListEventGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]EventGroupView, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.eventGroupView(row, roles[row.ID]))
	}
	return out, nil
}

func (s *PortalService) assignedEventGroups(ctx context.Context, actor domain.PortalPrincipal, roles map[uuid.UUID][]string) ([]EventGroupView, error) {
	rows, err := s.db.Queries.ListAssignedEventGroups(ctx, actor.UserInternalID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, domain.ErrForbidden
	}
	out := make([]EventGroupView, 0, len(rows))
	for _, row := range rows {
		out = append(out, s.eventGroupView(assignedGroupRow(row), roles[row.ID]))
	}
	return out, nil
}

func (s *PortalService) assignedEventStaff(ctx context.Context, actor domain.PortalPrincipal) (bool, error) {
	if actor.UserInternalID == uuid.Nil {
		return false, nil
	}
	n, err := s.db.Queries.CountEventStaffByUser(ctx, actor.UserInternalID)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *PortalService) eventGroupView(row store.ListEventGroupsRow, roles []string) EventGroupView {
	return EventGroupView{
		ID:           row.ID.String(),
		Name:         row.Name,
		UsesOpenCall: row.UsesOpenCall,
		HasCuration:  hasCurationStep(row.PhaseSteps),
		HasArtists:   row.HasArtists,
		Phase:        currentPhase(row.PhaseSteps, row.Phase, time.Now()),
		IconPng:      encodeIcon(row.IconPng),
		PrimaryColor: row.PrimaryColor,
		MyRoles:      nonempty(roles),
	}
}

func assignedGroupRow(row store.ListAssignedEventGroupsRow) store.ListEventGroupsRow {
	return store.ListEventGroupsRow(row)
}
