package service

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) toggleVote(ctx context.Context, actor domain.PortalPrincipal, detailID, curatorID, applicationID uuid.UUID, reason, requestID, ip string) (*VoteToggle, error) {
	existing, err := s.db.Queries.GetCurationVote(ctx, store.GetCurationVoteParams{
		EventDetailID: detailID,
		CuratorID:     curatorID,
		ApplicationID: applicationID,
	})
	missing := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !missing {
		return nil, err
	}
	if missing {
		return s.castVote(ctx, actor, detailID, curatorID, applicationID, reason, requestID, ip)
	}
	return s.withdrawVote(ctx, actor, existing.ID, reason, requestID, ip)
}

func (s *PortalService) castVote(ctx context.Context, actor domain.PortalPrincipal, detailID, curatorID, applicationID uuid.UUID, reason, requestID, ip string) (*VoteToggle, error) {
	if err := allow(actor, domain.PermCurationVotesCreate); err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal curation vote")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreateCurationVote(ctx, store.CreateCurationVoteParams{
		EventDetailID: detailID,
		CuratorID:     curatorID,
		ApplicationID: applicationID,
	})
	if isUniqueViolation(err) {
		return nil, errBallotTaken
	}
	if err != nil {
		return nil, err
	}
	voted := VoteToggle{Voted: true}
	if err := logVote(ctx, q, actor, "create", row.ID, reason, requestID, ip, nil, &voted); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &voted, nil
}

func (s *PortalService) withdrawVote(ctx context.Context, actor domain.PortalPrincipal, voteID uuid.UUID, reason, requestID, ip string) (*VoteToggle, error) {
	if err := allow(actor, domain.PermCurationVotesUpdate); err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal curation withdraw")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteCurationVote(ctx, voteID); err != nil {
		return nil, err
	}
	voted := VoteToggle{Voted: false}
	before := VoteToggle{Voted: true}
	if err := logVote(ctx, q, actor, "delete", voteID, reason, requestID, ip, &before, &voted); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &voted, nil
}

func logVote(ctx context.Context, q *store.Queries, actor domain.PortalPrincipal, action string, voteID uuid.UUID, reason, requestID, ip string, before, after *VoteToggle) error {
	var userID *uuid.UUID
	if actor.CuratorID == uuid.Nil {
		id := actor.UserID
		userID = &id
	}
	var bJSON, aJSON []byte
	if before != nil {
		bJSON, _ = json.Marshal(before)
	}
	if after != nil {
		aJSON, _ = json.Marshal(after)
	}
	text := reason
	return WriteMutationActivity(ctx, q, ActivityInput{
		UserID:     userID,
		Action:     action,
		ObjectType: "curation_votes",
		ObjectID:   &voteID,
		Reason:     &text,
		Before:     bJSON,
		After:      aJSON,
		RequestID:  strPtr(requestID),
		IP:         strPtr(ip),
	})
}
