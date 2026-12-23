package service

import (
	"testing"

	"github.com/google/uuid"
)

func TestTrimEventNames(t *testing.T) {
	t.Parallel()
	got := trimEventNames([]string{" JICAF ", "jicaf", "", "  ", "Other"})
	if len(got) != 2 || got[0] != "JICAF" || got[1] != "Other" {
		t.Fatalf("%#v", got)
	}
}

func TestCuratorInsertExternalRequiresEmail(t *testing.T) {
	t.Parallel()
	if _, err := curatorInsert("external", nil, "not-an-email", "Ada", "Lovelace", nil); err != errCuratorEmail {
		t.Fatalf("got %v", err)
	}
}

func TestCuratorInsertInternalRequiresUser(t *testing.T) {
	t.Parallel()
	if _, err := curatorInsert("internal", nil, "", "", "", []string{"JICAF 2024"}); err != errCuratorUser {
		t.Fatalf("got %v", err)
	}
	id := uuid.New()
	got, err := curatorInsert("internal", &id, "ignored@example.com", "Ada", "Lovelace", []string{" JICAF 2024 "})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "internal" || got.Email != nil || got.InvitedAt.Valid {
		t.Fatalf("internal row must not store an invite: %+v", got)
	}
	if len(got.ParticipatedEvents) != 1 || got.ParticipatedEvents[0] != "JICAF 2024" {
		t.Fatalf("%#v", got.ParticipatedEvents)
	}
}

func TestCuratorInsertExternalInvite(t *testing.T) {
	t.Parallel()
	got, err := curatorInsert("external", nil, "ada@example.com", "Ada", "Lovelace", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.UserInternalID != nil || got.Email == nil || *got.Email != "ada@example.com" || !got.InvitedAt.Valid {
		t.Fatalf("%+v", got)
	}
}

