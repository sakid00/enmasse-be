package service

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	eventRoleLeader        = "leader"
	eventRoleArtistManager = "artist_manager"
	reviewPending          = "pending"
	reviewAccepted         = "accepted"
	reviewSentBack         = "sent_back"
	ticketInProgress       = "in_progress"
	ticketFixed            = "fixed"
)

var (
	errNotEventLeader   = domain.NewAppError(http.StatusForbidden, "forbidden", "only the event leader can change this event")
	errNotArtistManager = domain.NewAppError(http.StatusForbidden, "forbidden", "only the artist manager can review this artist")
	errReviewRequired   = domain.NewAppError(http.StatusBadRequest, "validation", "wait for the artist manager to accept your data before adding stock")
	errNoArtistManager  = domain.NewAppError(http.StatusBadRequest, "validation", "this event has no artist manager")
	errNoEventLeader    = domain.NewAppError(http.StatusBadRequest, "validation", "this event has no leader")
	errTicketFixed      = domain.NewAppError(http.StatusBadRequest, "validation", "this ticket is already fixed")
	errTicketOwner      = domain.NewAppError(http.StatusForbidden, "forbidden", "this ticket is assigned to another role")
	errOneEventLeader   = domain.NewAppError(http.StatusBadRequest, "validation", "select one leader")
	errOneArtistManager = domain.NewAppError(http.StatusBadRequest, "validation", "select one artist manager")
)

func staffActor(actor domain.PortalPrincipal) error {
	if actor.ArtistID != uuid.Nil || actor.CuratorID != uuid.Nil {
		return domain.ErrForbidden
	}
	if actor.UserInternalID == uuid.Nil {
		return domain.ErrForbidden
	}
	return nil
}

func (s *PortalService) eventStaffRoles(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) ([]string, error) {
	if err := staffActor(actor); err != nil {
		return nil, err
	}
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	roles, err := s.db.Queries.ListEventStaffRoles(ctx, store.ListEventStaffRolesParams{
		EventListID:    eventID,
		UserInternalID: actor.UserInternalID,
	})
	if err != nil {
		return nil, err
	}
	if roles == nil {
		return []string{}, nil
	}
	return roles, nil
}

func hasEventRole(roles []string, want string) bool {
	for _, role := range roles {
		if role == want {
			return true
		}
	}
	return false
}

func (s *PortalService) AllowEventRead(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, slug string, roles ...string) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if actor.Bypass || actor.Allows(slug) {
		return nil
	}
	mine, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return err
	}
	for _, role := range roles {
		if hasEventRole(mine, role) {
			return nil
		}
	}
	return domain.ErrForbidden
}

func (s *PortalService) allowEventWrite(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, slug string) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if eventWriteAllowed(actor, slug, nil) {
		return nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return err
	}
	if eventWriteAllowed(actor, slug, roles) {
		return nil
	}
	return errNotEventLeader
}

func (s *PortalService) allowDetailsCreate(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if detailsCreateAllowed(actor, nil) {
		return nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return err
	}
	if detailsCreateAllowed(actor, roles) {
		return nil
	}
	return domain.ErrForbidden
}

func eventWriteAllowed(actor domain.PortalPrincipal, slug string, roles []string) bool {
	if actor.Bypass || (slug != "" && actor.Allows(slug)) {
		return true
	}
	return hasEventRole(roles, eventRoleLeader)
}

func detailsCreateAllowed(actor domain.PortalPrincipal, roles []string) bool {
	if actor.Bypass || actor.Allows(domain.PermEventDetailsCreate) {
		return true
	}
	return hasEventRole(roles, eventRoleLeader)
}

func (s *PortalService) requireArtistManager(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if actor.Bypass {
		return nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return err
	}
	if hasEventRole(roles, eventRoleArtistManager) {
		return nil
	}
	return errNotArtistManager
}

func (s *PortalService) requireGodAdmin(actor domain.PortalPrincipal) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if actor.Bypass {
		return nil
	}
	return domain.ErrForbidden
}

func (s *PortalService) requireEventTeam(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if err := staffActor(actor); err != nil {
		return err
	}
	if actor.Bypass {
		return nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, eventID)
	if err != nil {
		return err
	}
	if hasEventRole(roles, eventRoleLeader) || hasEventRole(roles, eventRoleArtistManager) {
		return nil
	}
	return domain.ErrForbidden
}
