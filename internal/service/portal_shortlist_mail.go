package service

import (
	"context"
	"log/slog"
	"strings"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/store"
)

type shortlistMail struct {
	email      string
	artistName string
}

func (s *PortalService) mailShortlisted(ctx context.Context, details store.EventDetail, ids []uuid.UUID) {
	if !details.UsesOpenCall || s.mail == nil {
		return
	}
	items, err := s.openCallItems(ctx, details.EventListID)
	if err != nil {
		slog.Error("shortlist mail list", "event", details.EventListID, "err", err)
		return
	}
	for _, target := range shortlistMailTargets(ids, items) {
		if err := s.mail.SendShortlisted(ctx, target.email, target.artistName); err != nil {
			slog.Error("shortlist mail", "to", target.email, "err", err)
		}
	}
}

func shortlistMailTargets(ids []uuid.UUID, items []OpenCallApplicationView) []shortlistMail {
	byID := make(map[string]OpenCallApplicationView, len(items))
	for _, item := range items {
		byID[item.ID] = item
	}
	out := make([]shortlistMail, 0, len(ids))
	for _, id := range ids {
		item, ok := byID[id.String()]
		if !ok {
			continue
		}
		email := strings.TrimSpace(item.Email)
		if email == "" {
			continue
		}
		out = append(out, shortlistMail{
			email:      email,
			artistName: applicantName(item),
		})
	}
	return out
}
