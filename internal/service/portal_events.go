package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const eventDateLayout = "2006-01-02"

type phaseActivity struct {
	Phase string `json:"phase"`
}

var eventColor = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

var (
	errEventStatus     = domain.NewAppError(http.StatusBadRequest, "validation", "status must be planned, running, or done")
	errEventName       = domain.NewAppError(http.StatusBadRequest, "validation", "event name is required")
	errEventNameTaken  = domain.NewAppError(http.StatusConflict, "conflict", "event name already exists")
	errDetailsForDone  = domain.NewAppError(http.StatusBadRequest, "validation", "event details are not stored for a done event")
	errDetailsRequired = domain.NewAppError(http.StatusBadRequest, "validation", "event details are required")
	errEventDates      = domain.NewAppError(http.StatusBadRequest, "validation", "ends on must be on or after starts on")
	errEventDate       = domain.NewAppError(http.StatusBadRequest, "validation", "dates must be YYYY-MM-DD")
	errEventColor      = domain.NewAppError(http.StatusBadRequest, "validation", "primary color must be a hex color")
	errEventIcon       = domain.NewAppError(http.StatusBadRequest, "validation", "icon must be a 20×20 PNG")
	errEventPercent    = domain.NewAppError(http.StatusBadRequest, "validation", "commission percents must be between 0 and 100 and sum to 100")
	errShortlist       = domain.NewAppError(http.StatusBadRequest, "validation", "confirm the voted artists before ending internal curation")
	errOnboarding      = domain.NewAppError(http.StatusBadRequest, "validation", "confirm the voted artists before ending external curation")
)

type EventDetailInput struct {
	StartsOn       string           `json:"startsOn"`
	EndsOn         string           `json:"endsOn"`
	Address        string           `json:"address"`
	Province       string           `json:"province"`
	ProvinceCode   string           `json:"provinceCode"`
	City           string           `json:"city"`
	CityCode       string           `json:"cityCode"`
	District       string           `json:"district"`
	DistrictCode   string           `json:"districtCode"`
	PrimaryColor   string           `json:"primaryColor"`
	EnmassePercent int32            `json:"enmassePercent"`
	ArtistPercent  int32            `json:"artistPercent"`
	UsesOpenCall   bool             `json:"usesOpenCall"`
	PhaseSteps     []PhaseStepInput `json:"phaseSteps"`
	IconPng        string           `json:"iconPng"`
}

type EventDetailView struct {
	ID              string          `json:"id"`
	StartsOn        string          `json:"startsOn"`
	EndsOn          string          `json:"endsOn"`
	Address         string          `json:"address"`
	Province        string          `json:"province"`
	ProvinceCode    string          `json:"provinceCode"`
	City            string          `json:"city"`
	CityCode        string          `json:"cityCode"`
	District        string          `json:"district"`
	DistrictCode    string          `json:"districtCode"`
	PrimaryColor    string          `json:"primaryColor"`
	EnmassePercent  int32           `json:"enmassePercent"`
	ArtistPercent   int32           `json:"artistPercent"`
	UsesOpenCall    bool            `json:"usesOpenCall"`
	Phase           string          `json:"phase"`
	PhaseSteps      []PhaseStepView `json:"phaseSteps"`
	IconPng         string          `json:"iconPng"`
	HasTradingTerms bool            `json:"hasTradingTerms"`
}

type EventView struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Status     string           `json:"status"`
	HasDetails bool             `json:"hasDetails"`
	Phase      string           `json:"phase"`
	Details    *EventDetailView `json:"details"`
	CreatedAt  string           `json:"createdAt"`
	UpdatedAt  string           `json:"updatedAt"`
	MyRoles    []string         `json:"myRoles"`
}

type EventGroupView struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	UsesOpenCall bool     `json:"usesOpenCall"`
	HasCuration  bool     `json:"hasCuration"`
	HasArtists   bool     `json:"hasArtists"`
	Phase        string   `json:"phase"`
	IconPng      string   `json:"iconPng"`
	PrimaryColor string   `json:"primaryColor"`
	MyRoles      []string `json:"myRoles"`
}

type cleanedDetail struct {
	StartsOn       time.Time
	EndsOn         time.Time
	Address        *string
	Province       *string
	ProvinceCode   *string
	City           *string
	CityCode       *string
	District       *string
	DistrictCode   *string
	PrimaryColor   string
	EnmassePercent int32
	ArtistPercent  int32
	UsesOpenCall   bool
	Phase          string
	PhaseSteps     json.RawMessage
	ArtistIDs      []uuid.UUID
	IconPng        []byte
}

func (s *PortalService) ListEvents(ctx context.Context, page Page) ([]EventView, int64, error) {
	if err := s.requireDB(); err != nil {
		return nil, 0, err
	}
	total, err := s.db.Queries.CountEventList(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Queries.ListEventList(ctx, store.ListEventListParams{
		PageLimit:  page.Limit,
		PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]EventView, 0, len(rows))
	for _, row := range rows {
		out = append(out, eventListItem(row))
	}
	return out, total, nil
}

func (s *PortalService) ListEventGroups(ctx context.Context, actor domain.PortalPrincipal) ([]EventGroupView, error) {
	if err := staffActor(actor); err != nil {
		return nil, err
	}
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	roles, err := s.staffRolesByEvent(ctx, actor)
	if err != nil {
		return nil, err
	}
	if actor.Bypass || actor.Allows(domain.PermEventListView) {
		return s.allEventGroups(ctx, roles)
	}
	return s.assignedEventGroups(ctx, actor, roles)
}

func (s *PortalService) GetEvent(ctx context.Context, id uuid.UUID) (*EventView, error) {
	if err := s.requireDB(); err != nil {
		return nil, err
	}
	return s.eventByID(ctx, s.db.Queries, id)
}

func (s *PortalService) GetEventFor(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID) (*EventView, error) {
	if err := s.AllowEventRead(ctx, actor, id, domain.PermEventListView, eventRoleLeader, eventRoleArtistManager); err != nil {
		return nil, err
	}
	return s.eventViewAfterWrite(ctx, actor, id)
}

func (s *PortalService) eventViewAfterWrite(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID) (*EventView, error) {
	view, err := s.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	roles, err := s.eventStaffRoles(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	view.MyRoles = roles
	return view, nil
}

func (s *PortalService) CreateEvent(ctx context.Context, actor domain.PortalPrincipal, name, status, reason, requestID, ip string, details *EventDetailInput) (*EventView, error) {
	prepared, err := s.prepareCreate(actor, name, status, reason, details)
	if err != nil {
		return nil, err
	}
	return s.insertEvent(ctx, actor, prepared, reason, requestID, ip)
}

func (s *PortalService) PatchEvent(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, name, status, reason, requestID, ip string, details *EventDetailInput) (*EventView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := s.allowEventWrite(ctx, actor, id, domain.PermEventListUpdate); err != nil {
		return nil, err
	}
	cur, err := s.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	cleanName, cleanStatus, err := cleanEventIdentity(name, status)
	if err != nil {
		return nil, err
	}
	if err := s.patchEventRow(ctx, actor, id, cur, cleanName, cleanStatus, reason, requestID, ip, details); err != nil {
		return nil, err
	}
	return s.eventViewAfterWrite(ctx, actor, id)
}

func (s *PortalService) PatchEventDetails(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string, details EventDetailInput) (*EventView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := s.allowEventWrite(ctx, actor, id, domain.PermEventDetailsUpdate); err != nil {
		return nil, err
	}
	cur, err := s.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	if cur.Status == "done" && cur.Details == nil {
		return nil, errDetailsForDone
	}
	clean, err := cleanEventDetails(&details)
	if err != nil {
		return nil, err
	}
	if err := s.saveDetails(ctx, actor, id, cur, clean, reason, requestID, ip); err != nil {
		return nil, err
	}
	return s.eventViewAfterWrite(ctx, actor, id)
}

func (s *PortalService) SoftDeleteEvent(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, reason, requestID, ip string) (*EventView, error) {
	if err := s.requireReady(reason); err != nil {
		return nil, err
	}
	if err := allow(actor, domain.PermEventListDelete); err != nil {
		return nil, err
	}
	cur, err := s.GetEvent(ctx, id)
	if err != nil {
		return nil, err
	}
	tx, q, err := s.begin(ctx, "portal event delete")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	if err := q.SoftDeleteEventDetailsByListID(ctx, id); err != nil {
		return nil, err
	}
	if err := q.SoftDeleteEventList(ctx, id); err != nil {
		return nil, err
	}
	if err := mutationLog(ctx, q, actor.UserID, "delete", "event_list", id, reason, requestID, ip, cur, nil); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return cur, nil
}

type preparedEvent struct {
	name    string
	status  string
	details *cleanedDetail
}

func (s *PortalService) prepareCreate(actor domain.PortalPrincipal, name, status, reason string, details *EventDetailInput) (preparedEvent, error) {
	if err := s.requireReady(reason); err != nil {
		return preparedEvent{}, err
	}
	if err := allow(actor, domain.PermEventListCreate); err != nil {
		return preparedEvent{}, err
	}
	cleanName, cleanStatus, err := cleanEventIdentity(name, status)
	if err != nil {
		return preparedEvent{}, err
	}
	detail, err := detailsForCreate(actor, cleanStatus, details)
	if err != nil {
		return preparedEvent{}, err
	}
	return preparedEvent{name: cleanName, status: cleanStatus, details: detail}, nil
}

func detailsForCreate(actor domain.PortalPrincipal, status string, details *EventDetailInput) (*cleanedDetail, error) {
	if status == "done" {
		if details != nil {
			return nil, errDetailsForDone
		}
		return nil, nil
	}
	if details == nil {
		return nil, errDetailsRequired
	}
	if err := allow(actor, domain.PermEventDetailsCreate); err != nil {
		return nil, err
	}
	return cleanEventDetails(details)
}

func (s *PortalService) insertEvent(ctx context.Context, actor domain.PortalPrincipal, prepared preparedEvent, reason, requestID, ip string) (*EventView, error) {
	tx, q, err := s.begin(ctx, "portal event create")
	if err != nil {
		return nil, err
	}
	defer rollback(ctx, tx)
	row, err := q.CreateEventList(ctx, store.CreateEventListParams{Name: prepared.name, Status: prepared.status})
	if err != nil {
		return nil, mapEventWrite(err)
	}
	if err := mutationLog(ctx, q, actor.UserID, "create", "event_list", row.ID, reason, requestID, ip, nil, row); err != nil {
		return nil, err
	}
	if err := insertDetails(ctx, q, actor, row.ID, prepared.details, reason, requestID, ip); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetEvent(ctx, row.ID)
}

func insertDetails(ctx context.Context, q *store.Queries, actor domain.PortalPrincipal, listID uuid.UUID, details *cleanedDetail, reason, requestID, ip string) error {
	if details == nil {
		return nil
	}
	if err := requireStepArtists(ctx, q, details.ArtistIDs); err != nil {
		return err
	}
	row, err := q.CreateEventDetails(ctx, detailParams(listID, details))
	if err != nil {
		return err
	}
	return mutationLog(ctx, q, actor.UserID, "create", "event_details", row.ID, reason, requestID, ip, nil, row)
}

func (s *PortalService) patchEventRow(ctx context.Context, actor domain.PortalPrincipal, id uuid.UUID, cur *EventView, name, status, reason, requestID, ip string, details *EventDetailInput) error {
	if status == "done" && details != nil {
		return errDetailsForDone
	}
	if status != "done" && cur.Details == nil && details == nil {
		return errDetailsRequired
	}
	tx, q, err := s.begin(ctx, "portal event patch")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	row, err := q.UpdateEventList(ctx, store.UpdateEventListParams{ID: id, Name: name, Status: status})
	if err != nil {
		return mapEventWrite(err)
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_list", id, reason, requestID, ip, cur, row); err != nil {
		return err
	}
	if err := s.addDetailsOnPatch(ctx, q, actor, id, status, cur, details, reason, requestID, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PortalService) addDetailsOnPatch(ctx context.Context, q *store.Queries, actor domain.PortalPrincipal, id uuid.UUID, status string, cur *EventView, details *EventDetailInput, reason, requestID, ip string) error {
	if status == "done" || cur.Details != nil || details == nil {
		return nil
	}
	if err := s.allowDetailsCreate(ctx, actor, id); err != nil {
		return err
	}
	clean, err := cleanEventDetails(details)
	if err != nil {
		return err
	}
	return insertDetails(ctx, q, actor, id, clean, reason, requestID, ip)
}

func (s *PortalService) saveDetails(ctx context.Context, actor domain.PortalPrincipal, listID uuid.UUID, cur *EventView, clean *cleanedDetail, reason, requestID, ip string) error {
	tx, q, err := s.begin(ctx, "portal event details")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if cur.Details == nil {
		if err := s.allowDetailsCreate(ctx, actor, listID); err != nil {
			return err
		}
		if err := insertDetails(ctx, q, actor, listID, clean, reason, requestID, ip); err != nil {
			return err
		}
	} else if err := updateDetails(ctx, q, actor, cur, clean, reason, requestID, ip); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PortalService) CompletePhase(ctx context.Context, actor domain.PortalPrincipal, eventID uuid.UUID, reason, requestID, ip string) error {
	if err := s.requireReady(reason); err != nil {
		return err
	}
	if err := s.allowEventWrite(ctx, actor, eventID, domain.PermEventDetailsUpdate); err != nil {
		return err
	}
	details, err := s.db.Queries.GetEventDetailsByListID(ctx, eventID)
	if err != nil {
		return mapNoRows(err, "portal event details")
	}
	details = withCurrentPhase(details)
	if details.Phase == phaseInternal {
		return errShortlist
	}
	if details.Phase == phaseExternal {
		return errOnboarding
	}
	steps, phase, err := completeCurrentStep(details.PhaseSteps, time.Now())
	if err != nil {
		return err
	}
	members, err := s.intakeRosterIfLast(ctx, details)
	if err != nil {
		return err
	}
	return s.writeCompletePhase(ctx, actor, details, members, steps, phase, reason, requestID, ip)
}

func (s *PortalService) writeCompletePhase(
	ctx context.Context,
	actor domain.PortalPrincipal,
	details store.EventDetail,
	members []rosterMember,
	steps json.RawMessage,
	phase, reason, requestID, ip string,
) error {
	tx, q, err := s.begin(ctx, "portal phase complete")
	if err != nil {
		return err
	}
	defer rollback(ctx, tx)
	if err := q.UpdateEventPhase(ctx, store.UpdateEventPhaseParams{
		ID:         details.ID,
		Phase:      phase,
		PhaseSteps: steps,
	}); err != nil {
		return err
	}
	claims, err := s.writeRoster(ctx, q, details.EventListID, members)
	if err != nil {
		return err
	}
	if err := s.ensureRosterReviews(ctx, q, details.EventListID, members); err != nil {
		return err
	}
	if err := mutationLog(ctx, q, actor.UserID, "update", "event_details", details.ID, reason, requestID, ip, nil, phaseActivity{Phase: phase}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.mailClaimOTPs(ctx, claims)
	return nil
}

func requireStepArtists(ctx context.Context, q *store.Queries, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	n, err := q.CountArtistsByIDs(ctx, ids)
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return errUnknownArtist
	}
	return nil
}

func updateDetails(ctx context.Context, q *store.Queries, actor domain.PortalPrincipal, cur *EventView, clean *cleanedDetail, reason, requestID, ip string) error {
	if err := requireStepArtists(ctx, q, clean.ArtistIDs); err != nil {
		return err
	}
	steps, phase, err := preserveFinished(cur.Details.PhaseSteps, clean.PhaseSteps, time.Now())
	if err != nil {
		return err
	}
	clean.PhaseSteps = steps
	clean.Phase = phase
	detailID, err := uuid.Parse(cur.Details.ID)
	if err != nil {
		return err
	}
	row, err := q.UpdateEventDetails(ctx, updateDetailParams(detailID, clean))
	if err != nil {
		return err
	}
	return mutationLog(ctx, q, actor.UserID, "update", "event_details", row.ID, reason, requestID, ip, cur.Details, row)
}

func (s *PortalService) eventByID(ctx context.Context, q *store.Queries, id uuid.UUID) (*EventView, error) {
	row, err := q.GetEventList(ctx, id)
	if err != nil {
		return nil, mapNoRows(err, "portal event")
	}
	view := eventFromRow(row, nil)
	detail, err := q.GetEventDetailsByListID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return &view, nil
	}
	if err != nil {
		return nil, err
	}
	shown := detailView(detail)
	view.HasDetails = true
	view.Phase = shown.Phase
	view.Details = &shown
	return &view, nil
}

func eventListItem(row store.ListEventListRow) EventView {
	item := EventView{
		ID:         row.ID.String(),
		Name:       row.Name,
		Status:     row.Status,
		HasDetails: row.DetailID != nil,
		CreatedAt:  stamp(row.CreatedAt),
		UpdatedAt:  stamp(row.UpdatedAt),
	}
	if row.DetailID == nil {
		return item
	}
	phase := ""
	if row.Phase != nil {
		phase = *row.Phase
	}
	steps := json.RawMessage{}
	if row.PhaseSteps != nil {
		steps = *row.PhaseSteps
	}
	item.Phase = currentPhase(steps, phase, time.Now())
	return item
}

func eventFromRow(row store.GetEventListRow, details *EventDetailView) EventView {
	return EventView{
		ID:         row.ID.String(),
		Name:       row.Name,
		Status:     row.Status,
		HasDetails: details != nil,
		Details:    details,
		CreatedAt:  stamp(row.CreatedAt),
		UpdatedAt:  stamp(row.UpdatedAt),
	}
}

func detailView(row store.EventDetail) EventDetailView {
	return EventDetailView{
		ID:              row.ID.String(),
		StartsOn:        row.StartsOn.Format(eventDateLayout),
		EndsOn:          row.EndsOn.Format(eventDateLayout),
		Address:         deref(row.Address),
		Province:        deref(row.Province),
		ProvinceCode:    deref(row.ProvinceCode),
		City:            deref(row.City),
		CityCode:        deref(row.CityCode),
		District:        deref(row.District),
		DistrictCode:    deref(row.DistrictCode),
		PrimaryColor:    row.PrimaryColor,
		EnmassePercent:  row.EnmassePercent,
		ArtistPercent:   row.ArtistPercent,
		UsesOpenCall:    row.UsesOpenCall,
		Phase:           currentPhase(row.PhaseSteps, row.Phase, time.Now()),
		PhaseSteps:      phaseStepViews(row.PhaseSteps),
		IconPng:         encodeIcon(row.IconPng),
		HasTradingTerms: strings.TrimSpace(row.TradingTermsKey) != "",
	}
}

func detailParams(listID uuid.UUID, in *cleanedDetail) store.CreateEventDetailsParams {
	return store.CreateEventDetailsParams{
		EventListID:    listID,
		StartsOn:       in.StartsOn,
		EndsOn:         in.EndsOn,
		Address:        in.Address,
		Province:       in.Province,
		ProvinceCode:   in.ProvinceCode,
		City:           in.City,
		CityCode:       in.CityCode,
		District:       in.District,
		DistrictCode:   in.DistrictCode,
		PrimaryColor:   in.PrimaryColor,
		EnmassePercent: in.EnmassePercent,
		ArtistPercent:  in.ArtistPercent,
		UsesOpenCall:   in.UsesOpenCall,
		Phase:          in.Phase,
		PhaseSteps:     in.PhaseSteps,
		IconPng:        in.IconPng,
	}
}

func updateDetailParams(id uuid.UUID, in *cleanedDetail) store.UpdateEventDetailsParams {
	created := detailParams(uuid.Nil, in)
	return store.UpdateEventDetailsParams{
		ID:             id,
		StartsOn:       created.StartsOn,
		EndsOn:         created.EndsOn,
		Address:        created.Address,
		Province:       created.Province,
		ProvinceCode:   created.ProvinceCode,
		City:           created.City,
		CityCode:       created.CityCode,
		District:       created.District,
		DistrictCode:   created.DistrictCode,
		PrimaryColor:   created.PrimaryColor,
		EnmassePercent: created.EnmassePercent,
		ArtistPercent:  created.ArtistPercent,
		UsesOpenCall:   created.UsesOpenCall,
		Phase:          created.Phase,
		PhaseSteps:     created.PhaseSteps,
		IconPng:        created.IconPng,
	}
}

func cleanEventIdentity(name, status string) (string, string, error) {
	if strings.TrimSpace(name) == "" {
		return "", "", errEventName
	}
	name, err := cleanPortalText(name, portalEventNameMax, true, "event name is required")
	if err != nil {
		return "", "", err
	}
	status = strings.TrimSpace(status)
	switch status {
	case "planned", "running", "done":
		return name, status, nil
	default:
		return "", "", errEventStatus
	}
}

func cleanEventDetails(in *EventDetailInput) (*cleanedDetail, error) {
	starts, ends, err := eventDates(in.StartsOn, in.EndsOn)
	if err != nil {
		return nil, err
	}
	color, err := eventHex(in.PrimaryColor)
	if err != nil {
		return nil, err
	}
	if err := eventPercents(in.EnmassePercent, in.ArtistPercent); err != nil {
		return nil, err
	}
	steps, phase, openCall, artistIDs, err := cleanPhaseSteps(in.PhaseSteps, time.Now())
	if err != nil {
		return nil, err
	}
	icon, err := cleanEventIcon(in.IconPng)
	if err != nil {
		return nil, err
	}
	place, err := cleanEventPlace(in)
	if err != nil {
		return nil, err
	}
	return &cleanedDetail{
		StartsOn:       starts,
		EndsOn:         ends,
		Address:        place.Address,
		Province:       place.Province,
		ProvinceCode:   strPtr(strings.TrimSpace(in.ProvinceCode)),
		City:           place.City,
		CityCode:       strPtr(strings.TrimSpace(in.CityCode)),
		District:       place.District,
		DistrictCode:   strPtr(strings.TrimSpace(in.DistrictCode)),
		PrimaryColor:   color,
		EnmassePercent: in.EnmassePercent,
		ArtistPercent:  in.ArtistPercent,
		UsesOpenCall:   openCall,
		Phase:          phase,
		PhaseSteps:     steps,
		ArtistIDs:      artistIDs,
		IconPng:        icon,
	}, nil
}

type eventPlace struct {
	Address  *string
	Province *string
	City     *string
	District *string
}

func cleanEventPlace(in *EventDetailInput) (eventPlace, error) {
	address, err := cleanPortalText(in.Address, portalAddressMax, false, "")
	if err != nil {
		return eventPlace{}, err
	}
	province, err := cleanPortalText(in.Province, portalPlaceMax, false, "")
	if err != nil {
		return eventPlace{}, err
	}
	city, err := cleanPortalText(in.City, portalPlaceMax, false, "")
	if err != nil {
		return eventPlace{}, err
	}
	district, err := cleanPortalText(in.District, portalPlaceMax, false, "")
	if err != nil {
		return eventPlace{}, err
	}
	return eventPlace{
		Address:  strPtr(address),
		Province: strPtr(province),
		City:     strPtr(city),
		District: strPtr(district),
	}, nil
}

func eventDates(startsOn, endsOn string) (time.Time, time.Time, error) {
	starts, err := time.Parse(eventDateLayout, strings.TrimSpace(startsOn))
	if err != nil {
		return time.Time{}, time.Time{}, errEventDate
	}
	ends, err := time.Parse(eventDateLayout, strings.TrimSpace(endsOn))
	if err != nil {
		return time.Time{}, time.Time{}, errEventDate
	}
	if ends.Before(starts) {
		return time.Time{}, time.Time{}, errEventDates
	}
	return starts, ends, nil
}

func eventHex(raw string) (string, error) {
	color := strings.TrimSpace(raw)
	if !eventColor.MatchString(color) {
		return "", errEventColor
	}
	return color, nil
}

func eventPercents(enmasse, artist int32) error {
	if enmasse < 0 || enmasse > 100 || artist < 0 || artist > 100 {
		return errEventPercent
	}
	if enmasse+artist != 100 {
		return errEventPercent
	}
	return nil
}

func allow(actor domain.PortalPrincipal, slug string) error {
	if actor.Allows(slug) {
		return nil
	}
	return domain.ErrForbidden
}

func mapEventWrite(err error) error {
	if isUniqueViolation(err) {
		return errEventNameTaken
	}
	return err
}

func stamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05Z07:00")
}
