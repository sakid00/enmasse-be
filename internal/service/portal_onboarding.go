package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	sourceRegistered = "registered"
	sourceOpenCall   = "open_call"
)

var (
	errOnboardingPhase = domain.NewAppError(http.StatusBadRequest, "validation", "this onboarding confirm is not open")
	errNoRoster        = domain.NewAppError(http.StatusBadRequest, "validation", "the onboarding roster is not ready")
)

type rosterMember struct {
	ArtistID   uuid.UUID
	Source     string
	OpenCallID *uuid.UUID
	ClaimEmail string
}

type EventArtistView struct {
	ID           string `json:"id"`
	ArtistID     string `json:"artistId"`
	FirstName    string `json:"firstName"`
	LastName     string `json:"lastName"`
	ArtistName   string `json:"artistName"`
	Email        string `json:"email"`
	City         string `json:"city"`
	Nationality  string `json:"nationality"`
	Source       string `json:"source"`
	ReviewStatus string `json:"reviewStatus"`
	HasPhoto     bool   `json:"hasPhoto"`
}

func (s *PortalService) VotedOnboardingArtists(ctx context.Context, eventID uuid.UUID) ([]ShortlistArtist, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return nil, err
	}
	if details.Phase != phaseExternal {
		return nil, errOnboardingPhase
	}
	return s.votedArtistsFor(ctx, details, "external")
}

func (s *PortalService) ConfirmOnboarding(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, ids []uuid.UUID, reason, requestID, ip string) error {
	if err := s.requireReady(reason); err != nil {
		return err
	}
	if err := s.allowEventWrite(ctx, actor, eventID, domain.PermEventDetailsUpdate); err != nil {
		return err
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return err
	}
	if details.Phase != phaseExternal {
		return errOnboardingPhase
	}
	if _, _, err := completeCurrentStep(details.PhaseSteps, time.Now()); err != nil {
		return err
	}
	chosen, err := s.chosenVotesFor(ctx, details, ids, "external")
	if err != nil {
		return err
	}
	members, err := s.rosterFromIDs(ctx, details, chosen)
	if err != nil {
		return err
	}
	claims, err := s.finishOnboarding(ctx, actor, details, members, reason, requestID, ip)
	if err != nil {
		return err
	}
	s.mailClaimOTPs(ctx, claims)
	return nil
}

func (s *PortalService) ListEventArtistsFor(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) ([]EventArtistView, error) {
	if err := s.AllowEventRead(ctx, actor, eventID, domain.PermEventListView, eventRoleLeader, eventRoleArtistManager); err != nil {
		return nil, err
	}
	return s.ListEventArtists(ctx, eventID)
}

func (s *PortalService) GetEventArtistFor(ctx context.Context, actor domain.PortalPrincipal, eventID, artistID uuid.UUID) (*EventArtistDetail, error) {
	if err := s.AllowEventRead(ctx, actor, eventID, domain.PermEventListView, eventRoleLeader, eventRoleArtistManager); err != nil {
		return nil, err
	}
	return s.GetEventArtist(ctx, eventID, artistID)
}

func (s *PortalService) ListEventArtists(ctx context.Context, eventID uuid.UUID) ([]EventArtistView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.requireRoster(ctx, eventID); err != nil {
		return nil, err
	}
	rows, err := s.db.Queries.ListEventArtists(ctx, eventID)
	if err != nil {
		return nil, err
	}
	out := make([]EventArtistView, 0, len(rows))
	for _, row := range rows {
		out = append(out, eventArtistView(row))
	}
	if err := s.attachReviewStatus(ctx, eventID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *PortalService) GetEventArtist(ctx context.Context, eventID, artistID uuid.UUID) (*EventArtistDetail, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.requireRoster(ctx, eventID); err != nil {
		return nil, err
	}
	row, err := s.db.Queries.GetLiveEventArtist(ctx, store.GetLiveEventArtistParams{
		EventListID: eventID,
		ArtistID:    artistID,
	})
	if err != nil {
		return nil, mapNoRows(err, "portal event artist")
	}
	artist, err := s.GetArtist(ctx, artistID)
	if err != nil {
		return nil, err
	}
	items, err := s.listStockItems(ctx, eventID, artistID)
	if err != nil {
		return nil, err
	}
	status, _, err := s.reviewStatusFor(ctx, eventID, artistID)
	if err != nil {
		return nil, err
	}
	return &EventArtistDetail{
		EventArtist: EventArtistView{
			ID:           row.ID.String(),
			ArtistID:     artist.ID,
			FirstName:    artist.FirstName,
			LastName:     artist.LastName,
			ArtistName:   artist.ArtistName,
			Email:        artist.Email,
			City:         artist.City,
			Nationality:  artist.Nationality,
			Source:       row.Source,
			ReviewStatus: status,
			HasPhoto:     artist.PhotoURL != "",
		},
		Products: items,
	}, nil
}

type EventArtistDetail struct {
	EventArtist EventArtistView `json:"artist"`
	Products    []StockItemView `json:"products"`
}

func (s *PortalService) intakeRosterIfLast(ctx context.Context, details store.EventDetail) ([]rosterMember, error) {
	if hasCurationStep(details.PhaseSteps) {
		return nil, nil
	}
	if details.Phase != phaseOpenCall && details.Phase != phaseRegistered {
		return nil, nil
	}
	return s.intakeRoster(ctx, details)
}

func (s *PortalService) intakeRoster(ctx context.Context, details store.EventDetail) ([]rosterMember, error) {
	if details.UsesOpenCall {
		return s.openCallRoster(ctx, details, nil)
	}
	ids, err := registeredArtistIDs(details.PhaseSteps)
	if err != nil {
		return nil, err
	}
	return s.registeredRoster(ids), nil
}

func (s *PortalService) rosterFromIDs(ctx context.Context, details store.EventDetail, ids []uuid.UUID) ([]rosterMember, error) {
	if details.UsesOpenCall {
		return s.openCallRoster(ctx, details, ids)
	}
	return s.registeredRoster(ids), nil
}

func (s *PortalService) registeredRoster(ids []uuid.UUID) []rosterMember {
	out := make([]rosterMember, 0, len(ids))
	for _, id := range ids {
		out = append(out, rosterMember{ArtistID: id, Source: sourceRegistered})
	}
	return out
}

func (s *PortalService) openCallRoster(ctx context.Context, details store.EventDetail, ids []uuid.UUID) ([]rosterMember, error) {
	items, err := s.openCallItems(ctx, details.EventListID)
	if err != nil {
		return nil, err
	}
	byID := map[string]OpenCallApplicationView{}
	for _, item := range items {
		byID[item.ID] = item
	}
	chosen := items
	if ids != nil {
		chosen = make([]OpenCallApplicationView, 0, len(ids))
		for _, id := range ids {
			item, ok := byID[id.String()]
			if !ok {
				return nil, errUnknownApplication
			}
			chosen = append(chosen, item)
		}
	}
	out := make([]rosterMember, 0, len(chosen))
	for _, item := range chosen {
		member, err := s.linkOpenCallArtist(ctx, item)
		if err != nil {
			return nil, err
		}
		out = append(out, member)
	}
	return out, nil
}

func (s *PortalService) linkOpenCallArtist(ctx context.Context, item OpenCallApplicationView) (rosterMember, error) {
	email := domain.CanonicalEmail(item.Email)
	openID, err := uuid.Parse(item.ID)
	if err != nil {
		return rosterMember{}, errUnknownApplication
	}
	user, err := s.db.Queries.GetUserByEmail(ctx, email)
	if err == nil {
		return s.reuseOpenCallUser(ctx, user, item, openID)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return rosterMember{}, fmt.Errorf("portal open call user: %w", err)
	}
	return s.createOpenCallArtist(ctx, item, email, openID)
}

func (s *PortalService) reuseOpenCallUser(ctx context.Context, user store.User, item OpenCallApplicationView, openID uuid.UUID) (rosterMember, error) {
	if user.Role != "artist" {
		return rosterMember{}, domain.NewAppError(http.StatusBadRequest, "validation", "email belongs to a staff or vendor account: "+user.Email)
	}
	artist, err := s.db.Queries.GetArtistByUserID(ctx, user.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		created, cerr := s.insertArtistForUser(ctx, s.db.Queries, user.ID, item)
		if cerr != nil {
			return rosterMember{}, cerr
		}
		artist = created
	} else if err != nil {
		return rosterMember{}, err
	}
	return rosterMember{
		ArtistID:   artist.ID,
		Source:     sourceOpenCall,
		OpenCallID: &openID,
		ClaimEmail: claimEmail(user),
	}, nil
}

func (s *PortalService) createOpenCallArtist(ctx context.Context, item OpenCallApplicationView, email string, openID uuid.UUID) (rosterMember, error) {
	handle, err := s.uniqueArtistHandle(ctx, s.db.Queries, email)
	if err != nil {
		return rosterMember{}, err
	}
	user, err := s.db.Queries.CreateUser(ctx, store.CreateUserParams{
		Email:              email,
		PasswordHash:       nil,
		Role:               "artist",
		Handle:             handle,
		MustChangePassword: false,
	})
	if err != nil {
		return rosterMember{}, fmt.Errorf("portal open call create user: %w", err)
	}
	artist, err := s.insertArtistForUser(ctx, s.db.Queries, user.ID, item)
	if err != nil {
		return rosterMember{}, err
	}
	return rosterMember{
		ArtistID:   artist.ID,
		Source:     sourceOpenCall,
		OpenCallID: &openID,
		ClaimEmail: email,
	}, nil
}

func (s *PortalService) insertArtistForUser(ctx context.Context, q *store.Queries, userID uuid.UUID, item OpenCallApplicationView) (store.Artist, error) {
	name := strings.TrimSpace(item.ArtistName)
	if name == "" {
		name = strings.TrimSpace(item.FirstName + " " + item.LastName)
	}
	artist, err := q.CreateArtist(ctx, store.CreateArtistParams{
		UserID:      userID,
		FirstName:   strings.TrimSpace(item.FirstName),
		LastName:    strings.TrimSpace(item.LastName),
		ArtistName:  name,
		Nationality: strPtr(strings.TrimSpace(item.Country)),
	})
	if err != nil {
		return store.Artist{}, fmt.Errorf("portal open call create artist: %w", err)
	}
	return artist, nil
}

func (s *PortalService) uniqueArtistHandle(ctx context.Context, q *store.Queries, email string) (string, error) {
	base := domain.HandleFromEmail(email)
	if !domain.ValidHandle(base) {
		base = "artist"
	}
	for i := 0; i < 1000; i++ {
		handle := suffixedHandle(base, i)
		_, err := q.GetUserByHandle(ctx, handle)
		if errors.Is(err, pgx.ErrNoRows) {
			return handle, nil
		}
		if err != nil {
			return "", err
		}
	}
	return "", domain.ErrHandleTaken
}

func suffixedHandle(base string, i int) string {
	if i == 0 {
		return base
	}
	suffix := fmt.Sprintf("%d", i)
	if len(base)+len(suffix) > 32 {
		return base[:32-len(suffix)] + suffix
	}
	return base + suffix
}

func claimEmail(user store.User) string {
	if user.PasswordHash != nil {
		return ""
	}
	return user.Email
}

func (s *PortalService) finishOnboarding(
	ctx context.Context,
	actor domain.PortalPrincipal,
	details store.EventDetail,
	members []rosterMember,
	reason, requestID, ip string,
) ([]string, error) {
	steps, phase, err := completeCurrentStep(details.PhaseSteps, time.Now())
	if err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal onboarding shortlist")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.UpdateEventPhase(ctx, store.UpdateEventPhaseParams{
		ID:         details.ID,
		Phase:      phase,
		PhaseSteps: steps,
	}); err != nil {
		return nil, err
	}
	claims, err := s.writeRoster(ctx, q, details.EventListID, members)
	if err != nil {
		return nil, err
	}
	if err := s.ensureRosterReviews(ctx, q, details.EventListID, members); err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_details", details.ID, reason, requestID, ip, nil, phaseActivity{Phase: phase}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return claims, nil
}

func (s *PortalService) writeRoster(ctx context.Context, q *store.Queries, eventID uuid.UUID, members []rosterMember) ([]string, error) {
	if len(members) == 0 {
		return nil, nil
	}
	if err := q.SoftDeleteEventArtists(ctx, eventID); err != nil {
		return nil, err
	}
	claims := make([]string, 0)
	for _, member := range members {
		if err := s.writeRosterMember(ctx, q, eventID, member); err != nil {
			return nil, err
		}
		if member.ClaimEmail != "" {
			claims = append(claims, member.ClaimEmail)
		}
	}
	return claims, nil
}

func (s *PortalService) writeRosterMember(ctx context.Context, q *store.Queries, eventID uuid.UUID, member rosterMember) error {
	if _, err := q.CreateEventArtist(ctx, store.CreateEventArtistParams{
		EventListID: eventID,
		ArtistID:    member.ArtistID,
		Source:      member.Source,
		OpenCallID:  member.OpenCallID,
	}); err != nil {
		return err
	}
	_, err := q.GetLiveArtistEvent(ctx, store.GetLiveArtistEventParams{
		ArtistID:    member.ArtistID,
		EventListID: eventID,
	})
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = q.CreateArtistEvent(ctx, store.CreateArtistEventParams{
		ArtistID:    member.ArtistID,
		EventListID: eventID,
	})
	return err
}

func (s *PortalService) mailClaimOTPs(ctx context.Context, emails []string) {
	if s.auth == nil {
		return
	}
	for _, email := range emails {
		if err := s.auth.issueOTP(ctx, email, domain.OTPClaim); err != nil {
			slog.Error("portal claim otp", "email", email, "err", err)
		}
	}
}

func (s *PortalService) requireRoster(ctx context.Context, eventID uuid.UUID) error {
	if _, err := s.db.Queries.GetEventList(ctx, eventID); err != nil {
		return mapNoRows(err, "portal event artists")
	}
	n, err := s.db.Queries.CountLiveEventArtistsByEvent(ctx, eventID)
	if err != nil {
		return err
	}
	if n < 1 {
		return errNoRoster
	}
	return nil
}

func eventArtistView(row store.ListEventArtistsRow) EventArtistView {
	return EventArtistView{
		ID:          row.ID.String(),
		ArtistID:    row.ArtistID.String(),
		FirstName:   row.FirstName,
		LastName:    row.LastName,
		ArtistName:  row.ArtistName,
		Email:       row.Email,
		City:        deref(row.City),
		Nationality: deref(row.Nationality),
		Source:      row.Source,
	}
}
