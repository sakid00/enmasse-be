package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	ticketSubjectMax = 120
	ticketBodyMax    = 2000
)

type IssueTicketView struct {
	ID         string   `json:"id"`
	EventID    string   `json:"eventId"`
	EventName  string   `json:"eventName"`
	ArtistID   string   `json:"artistId"`
	ArtistName string   `json:"artistName"`
	Email      string   `json:"email"`
	Subject    string   `json:"subject"`
	Body       string   `json:"body"`
	Status     string   `json:"status"`
	OwnerRole  string   `json:"ownerRole"`
	Report     string   `json:"report"`
	CreatedAt  string   `json:"createdAt"`
	UpdatedAt  string   `json:"updatedAt"`
	MyRoles    []string `json:"myRoles,omitempty"`
}

func (s *PortalService) CreateArtistTicket(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, subject, body, requestID, ip string) (*IssueTicketView, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	if err := s.requireTicketManager(ctx, eventID); err != nil {
		return nil, err
	}
	cleanSubject, cleanBody, err := cleanTicketText(subject, body)
	if err != nil {
		return nil, err
	}
	return s.insertArtistTicket(ctx, actor, eventID, cleanSubject, cleanBody, requestID, ip)
}

func (s *PortalService) ListArtistTickets(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, page Page) ([]IssueTicketView, int64, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, 0, err
	}
	return artistTicketPage(ctx, s, eventID, actor.ArtistID, page)
}

func artistTicketPage(ctx context.Context, s *PortalService, eventID, artistID uuid.UUID, page Page) ([]IssueTicketView, int64, error) {
	rows, err := s.db.Queries.ListArtistIssueTickets(ctx, store.ListArtistIssueTicketsParams{
		EventListID: eventID,
		ArtistID:    artistID,
		PageLimit:   page.Limit,
		PageOffset:  page.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.db.Queries.CountArtistIssueTickets(ctx, store.CountArtistIssueTicketsParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]IssueTicketView, 0, len(rows))
	for _, row := range rows {
		out = append(out, artistTicketView(row))
	}
	return out, total, nil
}

func (s *PortalService) GetArtistTicket(ctx context.Context, actor domain.PortalPrincipal, eventID, ticketID uuid.UUID) (*IssueTicketView, error) {
	if err := s.requireArtistEvent(ctx, actor, eventID); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetIssueTicketDetail(ctx, ticketID)
	if err != nil {
		return nil, mapNoRows(err, "portal artist ticket")
	}
	if row.EventListID != eventID || row.ArtistID != actor.ArtistID {
		return nil, domain.ErrNotFound
	}
	view := ticketDetailView(row)
	return &view, nil
}

func (s *PortalService) ListIssueTickets(ctx context.Context, actor domain.PortalPrincipal, page Page) ([]IssueTicketView, int64, error) {
	if err := staffActor(actor); err != nil {
		return nil, 0, err
	}
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	if actor.Bypass {
		return s.listAllIssueTickets(ctx, page)
	}
	return s.listStaffIssueTickets(ctx, actor, page)
}

func (s *PortalService) GetIssueTicket(ctx context.Context, actor domain.PortalPrincipal, ticketID uuid.UUID) (*IssueTicketView, error) {
	row, err := s.ticketForStaff(ctx, actor, ticketID)
	if err != nil {
		return nil, err
	}
	view := ticketDetailView(row)
	roles, err := s.eventStaffRoles(ctx, actor, row.EventListID)
	if err != nil {
		return nil, err
	}
	view.MyRoles = roles
	return &view, nil
}

func (s *PortalService) FixIssueTicket(ctx context.Context, actor domain.PortalPrincipal, ticketID uuid.UUID, report, reason, requestID, ip string) (*IssueTicketView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	clean, err := cleanPortalText(report, ticketBodyMax, true, "report is required")
	if err != nil {
		return nil, err
	}
	row, err := s.ticketForStaff(ctx, actor, ticketID)
	if err != nil {
		return nil, err
	}
	if err := s.allowTicketFix(ctx, actor, row); err != nil {
		return nil, err
	}
	return s.writeTicketFix(ctx, actor, row, clean, reason, requestID, ip)
}

func (s *PortalService) EscalateIssueTicket(ctx context.Context, actor domain.PortalPrincipal, ticketID uuid.UUID, reason, requestID, ip string) (*IssueTicketView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	row, err := s.ticketForStaff(ctx, actor, ticketID)
	if err != nil {
		return nil, err
	}
	if err := s.allowTicketEscalate(ctx, actor, row); err != nil {
		return nil, err
	}
	return s.writeTicketEscalate(ctx, actor, row, reason, requestID, ip)
}

func (s *PortalService) requireTicketManager(ctx context.Context, eventID uuid.UUID) error {
	n, err := s.db.Queries.CountEventStaffRole(ctx, store.CountEventStaffRoleParams{
		EventListID: eventID,
		Role:        eventRoleArtistManager,
	})
	if err != nil {
		return err
	}
	if n < 1 {
		return errNoArtistManager
	}
	return nil
}

func (s *PortalService) insertArtistTicket(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, subject, body, requestID, ip string) (*IssueTicketView, error) {
	tx, q, err := s.begin(ctx, "portal artist ticket")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreateIssueTicket(ctx, store.CreateIssueTicketParams{
		EventListID: eventID,
		ArtistID:    actor.ArtistID,
		Subject:     subject,
		Body:        body,
		CreatedBy:   actor.UserID,
	})
	if err != nil {
		return nil, err
	}
	view := artistTicketView(row)
	if err := mutationLog(ctx, q, actor.UserID, "create", "issue_tickets", row.ID, artistSelfReason, requestID, ip, nil, view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal artist ticket"); err != nil {
		return nil, err
	}
	return s.GetArtistTicket(ctx, actor, eventID, row.ID)
}

func (s *PortalService) listAllIssueTickets(ctx context.Context, page Page) ([]IssueTicketView, int64, error) {
	total, err := s.db.Queries.CountIssueTicketsAll(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Queries.ListIssueTicketsAll(ctx, store.ListIssueTicketsAllParams{
		PageLimit:  page.Limit,
		PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]IssueTicketView, 0, len(rows))
	for _, row := range rows {
		out = append(out, ticketAllView(row))
	}
	return out, total, nil
}

func (s *PortalService) listStaffIssueTickets(ctx context.Context, actor domain.PortalPrincipal, page Page) ([]IssueTicketView, int64, error) {
	total, err := s.db.Queries.CountIssueTicketsForStaff(ctx, actor.UserInternalID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Queries.ListIssueTicketsForStaff(ctx, store.ListIssueTicketsForStaffParams{
		UserInternalID: actor.UserInternalID,
		PageLimit:      page.Limit,
		PageOffset:     page.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]IssueTicketView, 0, len(rows))
	for _, row := range rows {
		out = append(out, ticketStaffView(row))
	}
	return out, total, nil
}

func (s *PortalService) ticketForStaff(ctx context.Context, actor domain.PortalPrincipal, ticketID uuid.UUID) (store.GetIssueTicketDetailRow, error) {
	if err := staffActor(actor); err != nil {
		return store.GetIssueTicketDetailRow{}, err
	}
	if err := s.requireDB(); err != nil {
		return store.GetIssueTicketDetailRow{}, err
	}
	row, err := s.db.Queries.GetIssueTicketDetail(ctx, ticketID)
	if err != nil {
		return store.GetIssueTicketDetailRow{}, mapNoRows(err, "portal issue ticket")
	}
	if actor.Bypass {
		return row, nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, row.EventListID)
	if err != nil {
		return store.GetIssueTicketDetailRow{}, err
	}
	if hasEventRole(roles, eventRoleArtistManager) {
		return row, nil
	}
	if hasEventRole(roles, eventRoleLeader) && row.OwnerRole == eventRoleLeader {
		return row, nil
	}
	return store.GetIssueTicketDetailRow{}, domain.ErrForbidden
}

func (s *PortalService) allowTicketFix(ctx context.Context, actor domain.PortalPrincipal, row store.GetIssueTicketDetailRow) error {
	if row.Status != ticketInProgress {
		return errTicketFixed
	}
	if actor.Bypass {
		return nil
	}
	roles, err := s.eventStaffRoles(ctx, actor, row.EventListID)
	if err != nil {
		return err
	}
	if row.OwnerRole == eventRoleArtistManager && hasEventRole(roles, eventRoleArtistManager) {
		return nil
	}
	if row.OwnerRole == eventRoleLeader && hasEventRole(roles, eventRoleLeader) {
		return nil
	}
	return errTicketOwner
}

func (s *PortalService) allowTicketEscalate(ctx context.Context, actor domain.PortalPrincipal, row store.GetIssueTicketDetailRow) error {
	if row.Status != ticketInProgress {
		return errTicketFixed
	}
	if row.OwnerRole != eventRoleArtistManager {
		return errTicketOwner
	}
	if err := s.requireArtistManager(ctx, actor, row.EventListID); err != nil {
		return err
	}
	n, err := s.db.Queries.CountEventStaffRole(ctx, store.CountEventStaffRoleParams{
		EventListID: row.EventListID,
		Role:        eventRoleLeader,
	})
	if err != nil {
		return err
	}
	if n < 1 {
		return errNoEventLeader
	}
	return nil
}

func (s *PortalService) writeTicketFix(ctx context.Context, actor domain.PortalPrincipal, before store.GetIssueTicketDetailRow, report, reason, requestID, ip string) (*IssueTicketView, error) {
	tx, q, err := s.begin(ctx, "portal issue ticket fix")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	after, err := q.FixIssueTicket(ctx, store.FixIssueTicketParams{ID: before.ID, Report: report})
	if err != nil {
		return nil, ticketWriteErr(err)
	}
	view := artistTicketView(after)
	view.EventName = before.EventName
	view.ArtistName = ticketArtistName(before.ArtistName, before.FirstName, before.LastName, before.Email)
	view.Email = before.Email
	if err := mutationLog(ctx, q, actor.UserID, "update", "issue_tickets", before.ID, reason, requestID, ip, ticketDetailView(before), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal issue ticket fix"); err != nil {
		return nil, err
	}
	return s.GetIssueTicket(ctx, actor, before.ID)
}

func (s *PortalService) writeTicketEscalate(ctx context.Context, actor domain.PortalPrincipal, before store.GetIssueTicketDetailRow, reason, requestID, ip string) (*IssueTicketView, error) {
	tx, q, err := s.begin(ctx, "portal issue ticket escalate")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	after, err := q.EscalateIssueTicket(ctx, before.ID)
	if err != nil {
		return nil, ticketWriteErr(err)
	}
	view := artistTicketView(after)
	if err := mutationLog(ctx, q, actor.UserID, "update", "issue_tickets", before.ID, reason, requestID, ip, ticketDetailView(before), view); err != nil {
		return nil, err
	}
	if err := commit(ctx, tx, "portal issue ticket escalate"); err != nil {
		return nil, err
	}
	return s.GetIssueTicket(ctx, actor, before.ID)
}

func cleanTicketText(subject, body string) (string, string, error) {
	cleanSubject, err := cleanPortalText(subject, ticketSubjectMax, true, "subject is required")
	if err != nil {
		return "", "", err
	}
	cleanBody, err := cleanPortalText(body, ticketBodyMax, true, "body is required")
	if err != nil {
		return "", "", err
	}
	return cleanSubject, cleanBody, nil
}

func ticketWriteErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errTicketFixed
	}
	return err
}

func artistTicketView(row store.IssueTicket) IssueTicketView {
	return IssueTicketView{
		ID:        row.ID.String(),
		EventID:   row.EventListID.String(),
		ArtistID:  row.ArtistID.String(),
		Subject:   row.Subject,
		Body:      row.Body,
		Status:    row.Status,
		OwnerRole: row.OwnerRole,
		Report:    row.Report,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: row.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func ticketDetailView(row store.GetIssueTicketDetailRow) IssueTicketView {
	view := artistTicketView(store.IssueTicket{
		ID:          row.ID,
		EventListID: row.EventListID,
		ArtistID:    row.ArtistID,
		Subject:     row.Subject,
		Body:        row.Body,
		Status:      row.Status,
		OwnerRole:   row.OwnerRole,
		Report:      row.Report,
		CreatedBy:   row.CreatedBy,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	})
	view.EventName = row.EventName
	view.ArtistName = ticketArtistName(row.ArtistName, row.FirstName, row.LastName, row.Email)
	view.Email = row.Email
	return view
}

func ticketAllView(row store.ListIssueTicketsAllRow) IssueTicketView {
	return ticketDetailView(store.GetIssueTicketDetailRow(row))
}

func ticketStaffView(row store.ListIssueTicketsForStaffRow) IssueTicketView {
	return ticketDetailView(store.GetIssueTicketDetailRow(row))
}

func ticketArtistName(artistName, first, last, email string) string {
	if artistName != "" {
		return artistName
	}
	name := first + " " + last
	if name != " " {
		return name
	}
	return email
}
