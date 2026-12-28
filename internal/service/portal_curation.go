package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

var (
	errNotCurator         = domain.NewAppError(http.StatusForbidden, "forbidden", "you are not assigned to vote in this phase")
	errCurationPhase      = domain.NewAppError(http.StatusBadRequest, "validation", "this curation phase is not open")
	errUnknownApplication = domain.NewAppError(http.StatusBadRequest, "validation", "unknown application")
	errBallotTaken        = domain.NewAppError(http.StatusConflict, "conflict", "ballot already exists")
)

type CurationVoteView struct {
	ID            string `json:"id"`
	CuratorID     string `json:"curatorId"`
	CuratorName   string `json:"curatorName"`
	Kind          string `json:"kind"`
	ApplicationID string `json:"applicationId"`
	Mine          bool   `json:"mine"`
}

type CurationCandidate struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	ApplicationURL *string `json:"applicationUrl"`
	HasPhoto       bool    `json:"hasPhoto"`
}

type VoteToggle struct {
	Voted bool `json:"voted"`
}

type BallotCountView struct {
	ApplicationID string `json:"applicationId"`
	Ballots       int64  `json:"ballots"`
}

type VoteRankView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Ballots int64  `json:"ballots"`
}

type CurationBoard struct {
	Phase           string              `json:"phase"`
	CanScore        bool                `json:"canScore"`
	ScoreHint       string              `json:"scoreHint"`
	MyCuratorID     *string             `json:"myCuratorId"`
	Candidates      []CurationCandidate `json:"candidates"`
	CandidatesTotal int64               `json:"candidatesTotal"`
	VotedNames      []string            `json:"votedNames"`
	Ranking         []VoteRankView      `json:"ranking"`
	Ballots         []BallotCountView   `json:"ballots"`
	Votes           []CurationVoteView  `json:"votes"`
}

func (s *PortalService) CurationBoard(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, page *Page) (*CurationBoard, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	if err := s.rejectUnassignedCurator(ctx, actor, eventID); err != nil {
		return nil, err
	}
	details, curatorID, canScore, err := s.curationContext(ctx, actor, eventID)
	if err != nil {
		return nil, err
	}
	assigned := false
	if curatorID != uuid.Nil {
		assigned, err = s.curatorAssigned(ctx, details.ID, curatorID)
		if err != nil {
			return nil, err
		}
	}
	kind := ballotKind(details.Phase)
	ballots, err := s.ballotCounts(ctx, details.ID, kind)
	if err != nil {
		return nil, err
	}
	votes, err := s.curationVotes(ctx, actor, details.ID, curatorID, kind)
	if err != nil {
		return nil, err
	}
	candidates, err := s.curationCandidates(ctx, details, shortlistOnly(actor, kind, details))
	if err != nil {
		return nil, err
	}
	paged, total := slicePage(candidates, page)
	return &CurationBoard{
		Phase:           details.Phase,
		CanScore:        canScore,
		ScoreHint:       scoreHint(details, actor, curatorID, assigned, canScore),
		MyCuratorID:     uuidText(curatorID),
		Candidates:      paged,
		CandidatesTotal: total,
		VotedNames:      votedCandidateNames(candidates, ballots),
		Ranking:         voteRanking(candidates, ballots),
		Ballots:         ballots,
		Votes:           votes,
	}, nil
}

func votedCandidateNames(candidates []CurationCandidate, ballots []BallotCountView) []string {
	ranking := voteRanking(candidates, ballots)
	names := make([]string, 0, len(ranking))
	for _, row := range ranking {
		names = append(names, row.Name)
	}
	return names
}

func voteRanking(candidates []CurationCandidate, ballots []BallotCountView) []VoteRankView {
	counts := make(map[string]int64, len(ballots))
	for _, row := range ballots {
		counts[row.ApplicationID] = row.Ballots
	}
	ranking := []VoteRankView{}
	for _, item := range candidates {
		n := counts[item.ID]
		if n < 1 {
			continue
		}
		ranking = append(ranking, VoteRankView{
			ID:      item.ID,
			Name:    item.Name,
			Ballots: n,
		})
	}
	sort.SliceStable(ranking, func(i, j int) bool {
		return ranking[i].Ballots > ranking[j].Ballots
	})
	return ranking
}

func (s *PortalService) rejectUnassignedCurator(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) error {
	if actor.CuratorID == uuid.Nil {
		return nil
	}
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return err
	}
	assigned, err := s.curatorAssigned(ctx, details.ID, actor.CuratorID)
	if err != nil {
		return err
	}
	if !assigned {
		return domain.ErrForbidden
	}
	return nil
}

func scoreHint(details store.EventDetail, actor domain.PortalPrincipal, curatorID uuid.UUID, assigned, canScore bool) string {
	if canScore {
		return ""
	}
	if curatorID == uuid.Nil || !assigned {
		return "unassigned"
	}
	kind := "internal"
	if actor.CuratorID != uuid.Nil {
		kind = "external"
	}
	if kind != ballotKind(details.Phase) {
		return "kind"
	}
	if !voteOpen(details) {
		return "closed"
	}
	return ""
}

func (s *PortalService) ToggleVote(ctx context.Context, actor domain.PortalPrincipal, eventID, applicationID uuid.UUID, reason, requestID, ip string) (*VoteToggle, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	details, curatorID, err := s.scorer(ctx, actor, eventID)
	if err != nil {
		return nil, err
	}
	if err := s.eligibleApplication(ctx, details, applicationID); err != nil {
		return nil, err
	}
	return s.toggleVote(ctx, actor, details.ID, curatorID, applicationID, reason, requestID, ip)
}

func shortlistOnly(actor domain.PortalPrincipal, kind string, details store.EventDetail) bool {
	if !hasInternalStep(details.PhaseSteps) {
		return false
	}
	return kind == "external" || actor.CuratorID != uuid.Nil
}

func ballotKind(phase string) string {
	if phase == phaseExternal {
		return "external"
	}
	return "internal"
}

func (s *PortalService) curationContext(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (store.EventDetail, uuid.UUID, bool, error) {
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return store.EventDetail{}, uuid.Nil, false, err
	}
	curatorID, kind, found, err := s.actorCurator(ctx, actor)
	if err != nil || !found {
		return details, uuid.Nil, false, err
	}
	assigned, err := s.curatorAssigned(ctx, details.ID, curatorID)
	if err != nil || !assigned {
		return details, curatorID, false, err
	}
	can := kind == ballotKind(details.Phase) && voteOpen(details) && canCastVote(actor)
	return details, curatorID, can, nil
}

func voteOpen(details store.EventDetail) bool {
	if details.Phase != phaseInternal && details.Phase != phaseExternal {
		return false
	}
	return voteWindowOpen(details.PhaseSteps, details.Phase, time.Now())
}

func canCastVote(actor domain.PortalPrincipal) bool {
	return actor.Allows(domain.PermCurationVotesCreate) || actor.Allows(domain.PermCurationVotesUpdate)
}

func (s *PortalService) scorer(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID) (store.EventDetail, uuid.UUID, error) {
	details, err := s.curationDetail(ctx, eventID)
	if err != nil {
		return store.EventDetail{}, uuid.Nil, err
	}
	curatorID, kind, found, err := s.actorCurator(ctx, actor)
	if err != nil {
		return store.EventDetail{}, uuid.Nil, err
	}
	if !voteOpen(details) {
		return store.EventDetail{}, uuid.Nil, errCurationPhase
	}
	if !found || kind != ballotKind(details.Phase) {
		return store.EventDetail{}, uuid.Nil, errNotCurator
	}
	assigned, err := s.curatorAssigned(ctx, details.ID, curatorID)
	if err != nil {
		return store.EventDetail{}, uuid.Nil, err
	}
	if !assigned {
		return store.EventDetail{}, uuid.Nil, errNotCurator
	}
	return details, curatorID, nil
}

func (s *PortalService) actorCurator(ctx context.Context, actor domain.PortalPrincipal) (uuid.UUID, string, bool, error) {
	if actor.CuratorID != uuid.Nil {
		return actor.CuratorID, "external", true, nil
	}
	if actor.UserInternalID == uuid.Nil {
		return uuid.Nil, "", false, nil
	}
	id, found, err := s.internalCuratorID(ctx, actor.UserInternalID)
	return id, "internal", found, err
}

func (s *PortalService) internalCuratorID(ctx context.Context, userID uuid.UUID) (uuid.UUID, bool, error) {
	id, err := s.db.Queries.GetInternalCuratorID(ctx, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, true, nil
}

func (s *PortalService) curatorAssigned(ctx context.Context, detailID, curatorID uuid.UUID) (bool, error) {
	_, err := s.db.Queries.EventCuratorLive(ctx, store.EventCuratorLiveParams{
		EventDetailID: detailID,
		CuratorID:     curatorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *PortalService) knownApplication(ctx context.Context, eventListID, applicationID uuid.UUID) error {
	if s.jc == nil {
		return domain.ErrUnavailable
	}
	list, err := s.jc.ListOpenCall(ctx, eventListID.String())
	if err != nil {
		return err
	}
	want := applicationID.String()
	for _, item := range list.Items {
		if item.ID == want {
			return nil
		}
	}
	return errUnknownApplication
}

func (s *PortalService) ballotCounts(ctx context.Context, detailID uuid.UUID, kind string) ([]BallotCountView, error) {
	rows, err := s.db.Queries.CountCurationBallots(ctx, store.CountCurationBallotsParams{
		EventDetailID: detailID,
		Kind:          kind,
	})
	if err != nil {
		return nil, err
	}
	out := make([]BallotCountView, 0, len(rows))
	for _, row := range rows {
		out = append(out, BallotCountView{ApplicationID: row.ApplicationID.String(), Ballots: row.Ballots})
	}
	return out, nil
}

func (s *PortalService) curationVotes(ctx context.Context, actor domain.PortalPrincipal, detailID, mine uuid.UUID, kind string) ([]CurationVoteView, error) {
	rows, err := s.db.Queries.ListCurationVotes(ctx, detailID)
	if err != nil {
		return nil, err
	}
	seeAll := actor.Allows(domain.PermCurationVotesView)
	out := make([]CurationVoteView, 0, len(rows))
	for _, row := range rows {
		if row.Kind != kind {
			continue
		}
		view := voteFromRow(row, mine)
		if seeAll || view.Mine {
			out = append(out, view)
		}
	}
	return out, nil
}

func uuidText(id uuid.UUID) *string {
	if id == uuid.Nil {
		return nil
	}
	text := id.String()
	return &text
}

func (s *PortalService) eligibleApplication(ctx context.Context, details store.EventDetail, applicationID uuid.UUID) error {
	if err := s.knownCandidate(ctx, details, applicationID); err != nil {
		return err
	}
	if details.Phase != phaseExternal || !hasInternalStep(details.PhaseSteps) {
		return nil
	}
	return s.onShortlist(ctx, details.ID, applicationID)
}

func (s *PortalService) onShortlist(ctx context.Context, detailID, applicationID uuid.UUID) error {
	ids, err := s.db.Queries.ListLiveShortlist(ctx, detailID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == applicationID {
			return nil
		}
	}
	return errUnknownApplication
}

func (s *PortalService) curationCandidates(ctx context.Context, details store.EventDetail, shortlistOnly bool) ([]CurationCandidate, error) {
	items, err := s.intakeCandidates(ctx, details)
	if err != nil {
		return nil, err
	}
	if !shortlistOnly {
		return items, nil
	}
	return s.onlyShortlist(ctx, details.ID, items)
}

func (s *PortalService) curationDetail(ctx context.Context, id uuid.UUID) (store.EventDetail, error) {
	if _, err := s.db.Queries.GetEventList(ctx, id); err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal curation event")
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, id)
	if err != nil {
		return store.EventDetail{}, mapNoRows(err, "portal curation details")
	}
	details = withCurrentPhase(details)
	if details.UsesOpenCall {
		return details, requirePhase(details.Phase, phaseOpenCall, true)
	}
	return details, requirePhase(details.Phase, phaseRegistered, false)
}

func (s *PortalService) knownCandidate(ctx context.Context, details store.EventDetail, applicationID uuid.UUID) error {
	if details.UsesOpenCall {
		return s.knownApplication(ctx, details.EventListID, applicationID)
	}
	return knownRegistered(details.PhaseSteps, applicationID)
}

func knownRegistered(raw json.RawMessage, applicationID uuid.UUID) error {
	ids, err := registeredArtistIDs(raw)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == applicationID {
			return nil
		}
	}
	return errUnknownApplication
}

func (s *PortalService) intakeCandidates(ctx context.Context, details store.EventDetail) ([]CurationCandidate, error) {
	if !details.UsesOpenCall {
		return s.registeredIntake(ctx, details)
	}
	items, err := s.openCallItems(ctx, details.EventListID)
	if err != nil {
		return nil, err
	}
	out := make([]CurationCandidate, 0, len(items))
	for _, item := range items {
		out = append(out, CurationCandidate{
			ID:             item.ID,
			Name:           applicantName(item),
			ApplicationURL: item.ApplicationURL,
		})
	}
	return out, nil
}

func (s *PortalService) registeredIntake(ctx context.Context, details store.EventDetail) ([]CurationCandidate, error) {
	ids, err := registeredArtistIDs(details.PhaseSteps)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return []CurationCandidate{}, nil
	}
	rows, err := s.db.Queries.ListArtistsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list registered artists: %w", err)
	}
	artists := orderRegistered(ids, rows)
	out := make([]CurationCandidate, 0, len(artists))
	for _, item := range artists {
		out = append(out, CurationCandidate{
			ID:       item.ID,
			Name:     registeredArtistName(item),
			HasPhoto: item.HasPhoto,
		})
	}
	return out, nil
}

func registeredArtistName(item RegisteredArtistView) string {
	if strings.TrimSpace(item.ArtistName) != "" {
		return item.ArtistName
	}
	name := strings.TrimSpace(item.FirstName + " " + item.LastName)
	if name != "" {
		return name
	}
	return item.Email
}

func (s *PortalService) openCallItems(ctx context.Context, eventListID uuid.UUID) ([]OpenCallApplicationView, error) {
	if s.jc == nil {
		return nil, domain.ErrUnavailable
	}
	list, err := s.jc.ListOpenCall(ctx, eventListID.String())
	if err != nil {
		return nil, err
	}
	return openCallViews(list.Items), nil
}

func (s *PortalService) onlyShortlist(ctx context.Context, detailID uuid.UUID, items []CurationCandidate) ([]CurationCandidate, error) {
	ids, err := s.db.Queries.ListLiveShortlist(ctx, detailID)
	if err != nil {
		return nil, err
	}
	kept := map[string]struct{}{}
	for _, id := range ids {
		kept[id.String()] = struct{}{}
	}
	out := make([]CurationCandidate, 0, len(ids))
	for _, item := range items {
		if _, ok := kept[item.ID]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

func applicantName(item OpenCallApplicationView) string {
	if strings.TrimSpace(item.ArtistName) != "" {
		return item.ArtistName
	}
	return strings.TrimSpace(item.FirstName + " " + item.LastName)
}

func voteFromRow(row store.ListCurationVotesRow, mine uuid.UUID) CurationVoteView {
	return CurationVoteView{
		ID:            row.ID.String(),
		CuratorID:     row.CuratorID.String(),
		CuratorName:   row.CuratorName,
		Kind:          row.Kind,
		ApplicationID: row.ApplicationID.String(),
		Mine:          mine != uuid.Nil && row.CuratorID == mine,
	}
}
