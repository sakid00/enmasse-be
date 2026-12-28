package service

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/jicaf"
	"github.com/sakid00/enmasse-be/internal/mail"
	"github.com/sakid00/enmasse-be/internal/store"
)

type recordingMailer struct {
	shortlisted []shortlistMail
	invites     []curatorInviteMail
	otp         int
	err         error
}

type curatorInviteMail struct {
	to                string
	firstName         string
	lastName          string
	portalURL         string
	selectionDeadline string
}

func (m *recordingMailer) SendConsignmentConsent(context.Context, string, mail.ConsentEmail) error {
	return m.err
}

func (m *recordingMailer) SendClaim(context.Context, string, string) error {
	return nil
}

func (m *recordingMailer) SendOTP(context.Context, string, string) error {
	m.otp++
	return m.err
}

func (m *recordingMailer) SendShortlisted(_ context.Context, to, artistName string) error {
	m.shortlisted = append(m.shortlisted, shortlistMail{email: to, artistName: artistName})
	return m.err
}

func (m *recordingMailer) SendExternalCuratorInvite(
	_ context.Context,
	to, firstName, lastName, portalURL, selectionDeadline string,
) error {
	m.invites = append(m.invites, curatorInviteMail{
		to:                to,
		firstName:         firstName,
		lastName:          lastName,
		portalURL:         portalURL,
		selectionDeadline: selectionDeadline,
	})
	return m.err
}

func TestShortlistMailTargetsUsesApplicantEmailAndName(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	got := shortlistMailTargets([]uuid.UUID{id}, []OpenCallApplicationView{{
		ID:         id.String(),
		Email:      " ayu@example.com ",
		ArtistName: "Ayu Draws",
		FirstName:  "Ayu",
		LastName:   "Draws",
	}})
	if len(got) != 1 || got[0].email != "ayu@example.com" || got[0].artistName != "Ayu Draws" {
		t.Fatalf("%+v", got)
	}
}

func TestShortlistMailTargetsFallsBackToLegalName(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	got := shortlistMailTargets([]uuid.UUID{id}, []OpenCallApplicationView{{
		ID:        id.String(),
		Email:     "ayu@example.com",
		FirstName: "Ayu",
		LastName:  "Draws",
	}})
	if len(got) != 1 || got[0].artistName != "Ayu Draws" {
		t.Fatalf("%+v", got)
	}
}

func TestMailShortlistedSendsOpenCallApplicants(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	eventID := uuid.MustParse("27caf027-0000-4000-8000-000000000027")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("eventListId") != eventID.String() {
			t.Errorf("eventListId %s", r.URL.Query().Get("eventListId"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"closed":true,"items":[{"id":"` + id.String() + `","email":"ayu@example.com","artistName":"Ayu Draws"}]}`))
	}))
	t.Cleanup(srv.Close)

	mailer := &recordingMailer{}
	svc := &PortalService{
		mail: mailer,
		jc:   jicaf.New(srv.URL, "test-service-secret-32-bytes-min!!"),
	}
	svc.mailShortlisted(context.Background(), store.EventDetail{
		EventListID:  eventID,
		UsesOpenCall: true,
	}, []uuid.UUID{id})
	if len(mailer.shortlisted) != 1 {
		t.Fatalf("%+v", mailer.shortlisted)
	}
	if mailer.shortlisted[0].email != "ayu@example.com" || mailer.shortlisted[0].artistName != "Ayu Draws" {
		t.Fatalf("%+v", mailer.shortlisted[0])
	}
}

func TestMailShortlistedSkipsRegisteredArtistEvents(t *testing.T) {
	t.Parallel()
	mailer := &recordingMailer{}
	svc := &PortalService{mail: mailer}
	svc.mailShortlisted(context.Background(), store.EventDetail{UsesOpenCall: false}, []uuid.UUID{uuid.New()})
	if len(mailer.shortlisted) != 0 {
		t.Fatalf("%+v", mailer.shortlisted)
	}
}

func TestMailShortlistedIgnoresMailerErrors(t *testing.T) {
	t.Parallel()
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	eventID := uuid.MustParse("27caf027-0000-4000-8000-000000000027")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"closed":true,"items":[{"id":"` + id.String() + `","email":"ayu@example.com","artistName":"Ayu Draws"}]}`))
	}))
	t.Cleanup(srv.Close)

	mailer := &recordingMailer{err: errors.New("resend down")}
	svc := &PortalService{
		mail: mailer,
		jc:   jicaf.New(srv.URL, "test-service-secret-32-bytes-min!!"),
	}
	svc.mailShortlisted(context.Background(), store.EventDetail{
		EventListID:  eventID,
		UsesOpenCall: true,
	}, []uuid.UUID{id})
	if len(mailer.shortlisted) != 1 {
		t.Fatalf("%+v", mailer.shortlisted)
	}
}
