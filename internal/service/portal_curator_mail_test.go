package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/config"
	"github.com/sakid00/enmasse-be/internal/store"
)

func TestMailCuratorInviteOpenCallSendsTemplate(t *testing.T) {
	t.Parallel()
	email := "ada@example.com"
	first := "Ada"
	last := "Lovelace"
	end := time.Date(2026, 12, 31, 16, 59, 0, 0, time.UTC)
	mailer := &recordingMailer{}
	svc := &PortalService{
		cfg:  &config.Config{PublicAppURL: "http://localhost:8000/"},
		mail: mailer,
	}
	svc.mailCuratorInvite(context.Background(), store.CreateCuratorParams{
		Kind:      "external",
		Email:     &email,
		FirstName: &first,
		LastName:  &last,
	}, &store.EventDetail{
		UsesOpenCall: true,
		PhaseSteps:   []byte(`[{"phase":"external_curation","endsAt":"` + end.Format(time.RFC3339) + `"}]`),
	})
	if mailer.otp != 0 {
		t.Fatalf("otp sends = %d", mailer.otp)
	}
	if len(mailer.invites) != 1 {
		t.Fatalf("%+v", mailer.invites)
	}
	got := mailer.invites[0]
	if got.to != email || got.firstName != first || got.lastName != last {
		t.Fatalf("%+v", got)
	}
	if got.portalURL != "http://localhost:8000" {
		t.Fatalf("portalUrl %q", got.portalURL)
	}
	if got.selectionDeadline != "31 December 2026, 23:59 WIB" {
		t.Fatalf("deadline %q", got.selectionDeadline)
	}
}

func TestMailCuratorInviteRegisteredArtistSkipsTemplate(t *testing.T) {
	t.Parallel()
	email := "ada@example.com"
	mailer := &recordingMailer{}
	svc := &PortalService{mail: mailer}
	svc.mailCuratorInvite(context.Background(), store.CreateCuratorParams{
		Kind:  "external",
		Email: &email,
	}, &store.EventDetail{UsesOpenCall: false})
	if len(mailer.invites) != 0 {
		t.Fatalf("%+v", mailer.invites)
	}
}

func TestCuratorInviteEventRequiresEventForExternal(t *testing.T) {
	t.Parallel()
	svc := &PortalService{}
	if _, err := svc.curatorInviteEvent(context.Background(), "external", nil); err != errCuratorEvent {
		t.Fatalf("%v", err)
	}
	id := uuid.Nil
	if _, err := svc.curatorInviteEvent(context.Background(), "external", &id); err != errCuratorEvent {
		t.Fatalf("%v", err)
	}
	if details, err := svc.curatorInviteEvent(context.Background(), "internal", nil); err != nil || details != nil {
		t.Fatalf("%v %+v", err, details)
	}
}

func TestExternalSelectionDeadlineFormatsJakarta(t *testing.T) {
	t.Parallel()
	got, err := externalSelectionDeadline([]byte(`[{"phase":"external_curation","endsAt":"2026-12-31T16:59:00Z"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got != "31 December 2026, 23:59 WIB" {
		t.Fatalf("%q", got)
	}
}
