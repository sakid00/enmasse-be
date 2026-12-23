package service

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

var (
	errCuratorKind     = domain.NewAppError(http.StatusBadRequest, "validation", "curator kind must be internal or external")
	errCuratorUser     = domain.NewAppError(http.StatusBadRequest, "validation", "internal curator requires a user")
	errCuratorEmail    = domain.NewAppError(http.StatusBadRequest, "validation", "external curator requires an email")
	errCuratorName     = domain.NewAppError(http.StatusBadRequest, "validation", "external curator requires a name")
	errCuratorTaken    = domain.NewAppError(http.StatusConflict, "conflict", "curator already exists")
	errUnknownCurator  = domain.NewAppError(http.StatusBadRequest, "validation", "unknown curator")
	errCuratorEvent    = domain.NewAppError(http.StatusBadRequest, "validation", "external curator requires an event")
	errCuratorExternal = domain.NewAppError(http.StatusBadRequest, "validation", "event has no external curation")
)

type CuratorView struct {
	ID                 string   `json:"id"`
	Kind               string   `json:"kind"`
	UserInternalID     *string  `json:"userInternalId"`
	Email              string   `json:"email"`
	FirstName          string   `json:"firstName"`
	LastName           string   `json:"lastName"`
	ParticipatedEvents []string `json:"participatedEvents"`
	InvitedAt          *string  `json:"invitedAt"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}

func (s *PortalService) ListCurators(ctx context.Context, page Page) ([]CuratorView, int64, error) {
	return pageOf(s, ctx,
		func(q *store.Queries, ctx context.Context) (int64, error) {
			return q.CountCurators(ctx)
		},
		func(q *store.Queries, ctx context.Context) ([]store.ListCuratorsRow, error) {
			return q.ListCurators(ctx, store.ListCuratorsParams{PageLimit: page.Limit, PageOffset: page.Offset})
		},
		"curators",
		func(_ context.Context, _ *store.Queries, row store.ListCuratorsRow) (CuratorView, error) {
			return curatorListed(row), nil
		},
	)
}

func (s *PortalService) GetCurator(ctx context.Context, id uuid.UUID) (*CuratorView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	return curatorByID(ctx, s.db.Queries, id)
}

func (s *PortalService) CreateCurator(
	ctx context.Context,
	actor domain.PortalPrincipal,
	kind string,
	userID *uuid.UUID,
	eventListID *uuid.UUID,
	email, first, last string,
	events []string,
	reason, requestID, ip string,
) (*CuratorView, error) {
	params, err := s.prepareCurator(ctx, actor, kind, userID, email, first, last, events, reason)
	if err != nil {
		return nil, err
	}
	invite, err := s.curatorInviteEvent(ctx, params.Kind, eventListID)
	if err != nil {
		return nil, err
	}
	existing, err := s.existingInternalCurator(ctx, params)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}
	return s.insertCurator(ctx, actor, params, invite, reason, requestID, ip)
}

func (s *PortalService) existingInternalCurator(ctx context.Context, params store.CreateCuratorParams) (*CuratorView, error) {
	if params.Kind != "internal" || params.UserInternalID == nil {
		return nil, nil
	}
	id, found, err := s.internalCuratorID(ctx, *params.UserInternalID)
	if err != nil || !found {
		return nil, err
	}
	return s.GetCurator(ctx, id)
}

func (s *PortalService) prepareCurator(ctx context.Context, actor domain.PortalPrincipal, kind string, userID *uuid.UUID, email, first, last string, events []string, reason string) (store.CreateCuratorParams, error) {
	if err := s.requireReady(reason); err != nil {
		return store.CreateCuratorParams{}, err
	}
	if err := allow(actor, domain.PermCuratorsCreate); err != nil {
		return store.CreateCuratorParams{}, err
	}
	params, err := curatorInsert(kind, userID, email, first, last, events)
	if err != nil {
		return store.CreateCuratorParams{}, err
	}
	if params.Kind != "internal" {
		return params, nil
	}
	if _, err := s.db.Queries.GetUserInternalByID(ctx, *params.UserInternalID); err != nil {
		return store.CreateCuratorParams{}, mapNoRowsAs(err, errCuratorUser, "curator user")
	}
	return params, nil
}

func (s *PortalService) insertCurator(
	ctx context.Context,
	actor domain.PortalPrincipal,
	params store.CreateCuratorParams,
	invite *store.EventDetail,
	reason, requestID, ip string,
) (*CuratorView, error) {
	tx, q, err := s.begin(ctx, "portal curator create")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	id, err := q.CreateCurator(ctx, params)
	if isUniqueViolation(err) {
		return nil, errCuratorTaken
	}
	if err != nil {
		return nil, err
	}
	view, err := curatorByID(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "create", "curators", id, reason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.mailCuratorInvite(ctx, params, invite)
	return view, nil
}

func (s *PortalService) PatchCurator(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, email, first, last string, events []string, reason, requestID, ip string) (*CuratorView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := allow(actor, domain.PermCuratorsUpdate); err != nil {
		return nil, err
	}
	before, err := s.GetCurator(ctx, id)
	if err != nil {
		return nil, err
	}
	params, err := curatorUpdate(before.Kind, id, email, first, last, events)
	if err != nil {
		return nil, err
	}
	return s.updateCurator(ctx, actor, params, before, reason, requestID, ip)
}

func (s *PortalService) updateCurator(ctx context.Context, actor domain.PortalPrincipal, params store.UpdateCuratorParams, before *CuratorView, reason, requestID, ip string) (*CuratorView, error) {
	tx, q, err := s.begin(ctx, "portal curator update")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.UpdateCurator(ctx, params); err != nil {
		if isUniqueViolation(err) {
			return nil, errCuratorTaken
		}
		return nil, err
	}
	view, err := curatorByID(ctx, q, params.ID)
	if err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "curators", params.ID, reason, requestID, ip, before, view); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return view, nil
}

func (s *PortalService) SoftDeleteCurator(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*CuratorView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := allow(actor, domain.PermCuratorsDelete); err != nil {
		return nil, err
	}
	cur, err := s.GetCurator(ctx, id)
	if err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal curator delete")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteCurationVotesByCurator(ctx, id); err != nil {
		return nil, err
	}
	if err := q.SoftDeleteEventCuratorsByCurator(ctx, id); err != nil {
		return nil, err
	}
	if err := q.SoftDeleteCurator(ctx, id); err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "delete", "curators", id, reason, requestID, ip, cur, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return cur, nil
}

func (s *PortalService) ListEventCurators(ctx context.Context, eventID uuid.UUID) ([]CuratorView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	detail, err := s.detailForList(ctx, eventID)
	if err != nil {
		return nil, err
	}
	return s.assignedCurators(ctx, detail.ID)
}

func (s *PortalService) ReplaceEventCurators(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, ids []uuid.UUID, reason, requestID, ip string) ([]CuratorView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := allow(actor, domain.PermCuratorsUpdate); err != nil {
		return nil, err
	}
	detail, err := s.detailForList(ctx, eventID)
	if err != nil {
		return nil, err
	}
	ids = uniqueIDs(ids)
	if err := s.knownCurators(ctx, ids); err != nil {
		return nil, err
	}
	before, err := s.db.Queries.ListEventCurators(ctx, detail.ID)
	if err != nil {
		return nil, err
	}
	return s.replaceCurators(ctx, actor, detail.ID, ids, assignedCuratorIDs(before), reason, requestID, ip)
}
