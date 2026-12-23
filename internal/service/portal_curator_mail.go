package service

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

func (s *PortalService) curatorInviteEvent(
	ctx context.Context,
	kind string,
	eventListID *uuid.UUID,
) (*store.EventDetail, error) {
	if kind != "external" {
		return nil, nil
	}
	if eventListID == nil || *eventListID == uuid.Nil {
		return nil, errCuratorEvent
	}
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if _, err := s.db.Queries.GetEventList(ctx, *eventListID); err != nil {
		return nil, mapNoRows(err, "portal curator event")
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, *eventListID)
	if err != nil {
		return nil, mapNoRows(err, "portal curator event detail")
	}
	if !hasExternalStep(details.PhaseSteps) {
		return nil, errCuratorExternal
	}
	if details.UsesOpenCall {
		if _, err := externalSelectionDeadline(details.PhaseSteps); err != nil {
			return nil, err
		}
	}
	return &details, nil
}

func (s *PortalService) mailCuratorInvite(
	ctx context.Context,
	params store.CreateCuratorParams,
	details *store.EventDetail,
) {
	if params.Kind != "external" || params.Email == nil {
		return
	}
	if details != nil && details.UsesOpenCall {
		s.mailOpenCallCuratorInvite(ctx, params, *details)
		return
	}
	s.mailCuratorOTP(ctx, *params.Email)
}

func (s *PortalService) mailOpenCallCuratorInvite(
	ctx context.Context,
	params store.CreateCuratorParams,
	details store.EventDetail,
) {
	if s.mail == nil || params.Email == nil {
		return
	}
	deadline, err := externalSelectionDeadline(details.PhaseSteps)
	if err != nil {
		slog.Error("curator invite deadline", "err", err)
		return
	}
	portalURL := ""
	if s.cfg != nil {
		portalURL = strings.TrimRight(strings.TrimSpace(s.cfg.PublicAppURL), "/")
	}
	err = s.mail.SendExternalCuratorInvite(
		ctx,
		*params.Email,
		deref(params.FirstName),
		deref(params.LastName),
		portalURL,
		deadline,
	)
	if err != nil {
		slog.Error("curator invite", "to", *params.Email, "err", err)
	}
}

func (s *PortalService) mailCuratorOTP(ctx context.Context, email string) {
	if s.auth == nil {
		return
	}
	if err := s.auth.sendPublicOTP(ctx, email, domain.OTPClaim); err != nil {
		slog.Error("curator invite", "err", err)
	}
}

func externalSelectionDeadline(raw json.RawMessage) (string, error) {
	var steps []storedPhaseStep
	if err := json.Unmarshal(raw, &steps); err != nil {
		return "", errPhaseStep
	}
	for i := range steps {
		if steps[i].Phase != phaseExternal {
			continue
		}
		if steps[i].EndsAt == nil {
			return "", errPhaseTime
		}
		return formatJakarta(*steps[i].EndsAt), nil
	}
	return "", errCuratorExternal
}

func formatJakarta(t time.Time) string {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*60*60)
	}
	return t.In(loc).Format("2 January 2006, 15:04 WIB")
}
