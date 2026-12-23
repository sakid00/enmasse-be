package service

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/sakid00/enmasse-be/internal/domain"
	"github.com/sakid00/enmasse-be/internal/store"
)

const (
	phaseOpenCall   = "open_call"
	phaseRegistered = "registered_artists"
	phaseInternal   = "internal_curation"
	phaseExternal   = "external_curation"
)

var (
	errPhaseLocked       = domain.NewAppError(http.StatusBadRequest, "validation", "complete the current phase before moving on")
	errPhaseOrder        = domain.NewAppError(http.StatusBadRequest, "validation", "phases must be added in order")
	errPhaseTime         = domain.NewAppError(http.StatusBadRequest, "validation", "phase end must be after its start")
	errPhaseOverlap      = domain.NewAppError(http.StatusBadRequest, "validation", "a phase must start after the previous phase ends")
	errPhaseStep         = domain.NewAppError(http.StatusBadRequest, "validation", "phase step is invalid")
	errPhaseEdit         = domain.NewAppError(http.StatusBadRequest, "validation", "a finished phase cannot be edited")
	errPhaseEarly        = domain.NewAppError(http.StatusBadRequest, "validation", "complete the phase after its end time")
	errPhaseDone         = domain.NewAppError(http.StatusBadRequest, "validation", "this phase is already complete")
	errRegisteredArtists = domain.NewAppError(http.StatusBadRequest, "validation", "select at least one registered artist")
	errUnknownArtist     = domain.NewAppError(http.StatusBadRequest, "validation", "unknown artist")
)

type PhaseStepInput struct {
	Phase     string   `json:"phase"`
	Mode      string   `json:"mode"`
	StartsAt  string   `json:"startsAt"`
	EndsAt    *string  `json:"endsAt"`
	ArtistIDs []string `json:"artistIds"`
}

type PhaseStepView struct {
	Phase       string     `json:"phase"`
	Mode        string     `json:"mode"`
	StartsAt    time.Time  `json:"startsAt"`
	EndsAt      *time.Time `json:"endsAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
	ArtistIDs   []string   `json:"artistIds,omitempty"`
}

type storedPhaseStep struct {
	Phase       string      `json:"phase"`
	Mode        string      `json:"mode"`
	StartsAt    time.Time   `json:"startsAt"`
	EndsAt      *time.Time  `json:"endsAt"`
	CompletedAt *time.Time  `json:"completedAt,omitempty"`
	ArtistIDs   []uuid.UUID `json:"artistIds,omitempty"`
}

func phaseSteps(openCall bool) []string {
	if !openCall {
		return []string{"draft", phaseRegistered, phaseInternal, phaseExternal}
	}
	return []string{"draft", phaseOpenCall, phaseInternal, phaseExternal}
}

func phaseReached(phase, target string, openCall bool) bool {
	steps := phaseSteps(openCall || phase == "open_call")
	at, want := -1, -1
	for i, step := range steps {
		if step == phase {
			at = i
		}
		if step == target {
			want = i
		}
	}
	return at >= 0 && want >= 0 && at >= want
}

func requirePhase(phase, target string, openCall bool) error {
	if phaseReached(phase, target, openCall) {
		return nil
	}
	return errPhaseLocked
}

func curationStarted(phase string) bool {
	return phase == phaseInternal || phase == phaseExternal
}

func requireCuration(raw json.RawMessage) error {
	if hasCurationStep(raw) {
		return nil
	}
	return errPhaseLocked
}

func hasCurationStep(raw json.RawMessage) bool {
	var steps []storedPhaseStep
	if json.Unmarshal(raw, &steps) != nil {
		return false
	}
	for i := range steps {
		if steps[i].Phase == phaseInternal || steps[i].Phase == phaseExternal {
			return true
		}
	}
	return false
}

func openCallClosed(raw json.RawMessage, now time.Time) bool {
	var steps []storedPhaseStep
	if json.Unmarshal(raw, &steps) != nil {
		return false
	}
	for i := range steps {
		if steps[i].Phase != phaseOpenCall {
			continue
		}
		if steps[i].CompletedAt != nil {
			return true
		}
		return steps[i].EndsAt != nil && !steps[i].EndsAt.After(now)
	}
	return false
}

func cleanPhaseSteps(raw []PhaseStepInput, now time.Time) (json.RawMessage, string, bool, []uuid.UUID, error) {
	if len(raw) == 0 {
		return json.RawMessage("[]"), "draft", false, nil, nil
	}
	steps, err := parsePhaseSteps(raw)
	if err != nil {
		return nil, "", false, nil, err
	}
	buf, err := json.Marshal(steps)
	if err != nil {
		return nil, "", false, nil, err
	}
	return buf, livePhase(steps, now), openCallChosen(steps), stepArtistIDs(steps), nil
}

func parsePhaseSteps(raw []PhaseStepInput) ([]storedPhaseStep, error) {
	if len(raw) > 3 {
		return nil, errPhaseOrder
	}
	steps := make([]storedPhaseStep, 0, len(raw))
	for i := range raw {
		step, err := onePhaseStep(raw[i], i, lastPhase(steps))
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func onePhaseStep(item PhaseStepInput, index int, previous *storedPhaseStep) (storedPhaseStep, error) {
	prevPhase := ""
	if previous != nil {
		prevPhase = previous.Phase
	}
	if err := phaseAt(item.Phase, index, prevPhase); err != nil {
		return storedPhaseStep{}, err
	}
	step, err := cleanOneStep(item)
	if err != nil {
		return storedPhaseStep{}, err
	}
	if previous != nil && previous.EndsAt != nil && !step.StartsAt.After(*previous.EndsAt) {
		return storedPhaseStep{}, errPhaseOverlap
	}
	ids, err := stepArtists(item)
	if err != nil {
		return storedPhaseStep{}, err
	}
	step.ArtistIDs = ids
	return step, nil
}

func phaseAt(phase string, index int, previous string) error {
	switch index {
	case 0:
		if phase == phaseOpenCall || phase == phaseRegistered {
			return nil
		}
	case 1:
		if phase == phaseInternal || phase == phaseExternal {
			return nil
		}
	case 2:
		if previous == phaseInternal && phase == phaseExternal {
			return nil
		}
	}
	return errPhaseOrder
}

func stepArtists(item PhaseStepInput) ([]uuid.UUID, error) {
	if item.Phase != phaseRegistered {
		return nil, nil
	}
	return cleanArtistIDs(item.ArtistIDs)
}

func cleanArtistIDs(raw []string) ([]uuid.UUID, error) {
	if len(raw) == 0 {
		return nil, errRegisteredArtists
	}
	parsed := make([]uuid.UUID, 0, len(raw))
	for _, id := range raw {
		item, err := uuid.Parse(strings.TrimSpace(id))
		if err != nil {
			return nil, errPhaseStep
		}
		parsed = append(parsed, item)
	}
	return uniqueIDs(parsed), nil
}

func openCallChosen(steps []storedPhaseStep) bool {
	for i := range steps {
		if steps[i].Phase == phaseOpenCall {
			return true
		}
	}
	return false
}

func preserveFinished(stored []PhaseStepView, incoming json.RawMessage, now time.Time) (json.RawMessage, string, error) {
	var steps []storedPhaseStep
	if err := json.Unmarshal(incoming, &steps); err != nil {
		return nil, "", errPhaseStep
	}
	for i := range stored {
		if err := keepStoredStep(stored[i], steps, i, now); err != nil {
			return nil, "", err
		}
		if i < len(steps) {
			steps[i].CompletedAt = stored[i].CompletedAt
		}
	}
	buf, err := json.Marshal(steps)
	if err != nil {
		return nil, "", err
	}
	return buf, livePhase(steps, now), nil
}

func keepStoredStep(stored PhaseStepView, steps []storedPhaseStep, index int, now time.Time) error {
	if index >= len(steps) {
		if viewFinished(stored, now) {
			return errPhaseEdit
		}
		return nil
	}
	if stored.CompletedAt != nil && !sameSchedule(stored, steps[index]) {
		return errPhaseEdit
	}
	if stored.CompletedAt == nil && viewFinished(stored, now) && !sameIntake(stored, steps[index]) {
		return errPhaseEdit
	}
	return nil
}

func viewFinished(step PhaseStepView, now time.Time) bool {
	if step.CompletedAt != nil {
		return true
	}
	return step.EndsAt != nil && !step.EndsAt.After(now)
}

func sameSchedule(stored PhaseStepView, next storedPhaseStep) bool {
	return sameIntake(stored, next) && stored.StartsAt.Equal(next.StartsAt) && sameInstant(stored.EndsAt, next.EndsAt)
}

func sameIntake(stored PhaseStepView, next storedPhaseStep) bool {
	if stored.Phase != next.Phase || len(stored.ArtistIDs) != len(next.ArtistIDs) {
		return false
	}
	for i := range stored.ArtistIDs {
		if stored.ArtistIDs[i] != next.ArtistIDs[i].String() {
			return false
		}
	}
	return true
}

func sameInstant(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func completeCurrentStep(raw json.RawMessage, now time.Time) (json.RawMessage, string, error) {
	var steps []storedPhaseStep
	if err := json.Unmarshal(raw, &steps); err != nil || len(steps) == 0 {
		return nil, "", errPhaseStep
	}
	phase := livePhase(steps, now)
	for i := range steps {
		if steps[i].Phase != phase {
			continue
		}
		if steps[i].CompletedAt != nil {
			return nil, "", errPhaseDone
		}
		if steps[i].EndsAt == nil || steps[i].EndsAt.After(now) {
			return nil, "", errPhaseEarly
		}
		done := now
		steps[i].CompletedAt = &done
		buf, err := json.Marshal(steps)
		if err != nil {
			return nil, "", err
		}
		return buf, livePhase(steps, now), nil
	}
	return nil, "", errPhaseEarly
}

func hasInternalStep(raw json.RawMessage) bool {
	var steps []storedPhaseStep
	if json.Unmarshal(raw, &steps) != nil {
		return false
	}
	for i := range steps {
		if steps[i].Phase == phaseInternal {
			return true
		}
	}
	return false
}

func hasExternalStep(raw json.RawMessage) bool {
	var steps []storedPhaseStep
	if json.Unmarshal(raw, &steps) != nil {
		return false
	}
	for i := range steps {
		if steps[i].Phase == phaseExternal {
			return true
		}
	}
	return false
}

func voteWindowOpen(raw json.RawMessage, phase string, now time.Time) bool {
	var steps []storedPhaseStep
	if json.Unmarshal(raw, &steps) != nil {
		return false
	}
	for i := range steps {
		if steps[i].Phase != phase {
			continue
		}
		return steps[i].CompletedAt == nil && steps[i].EndsAt != nil && steps[i].EndsAt.After(now)
	}
	return false
}

func stepArtistIDs(steps []storedPhaseStep) []uuid.UUID {
	var ids []uuid.UUID
	for i := range steps {
		ids = append(ids, steps[i].ArtistIDs...)
	}
	return ids
}

func cleanOneStep(item PhaseStepInput) (storedPhaseStep, error) {
	starts, err := parseStepTime(item.StartsAt)
	if err != nil {
		return storedPhaseStep{}, err
	}
	ends, err := stepEnd(item.EndsAt)
	if err != nil {
		return storedPhaseStep{}, err
	}
	if strings.TrimSpace(item.Mode) != "range" {
		return storedPhaseStep{}, errPhaseStep
	}
	if ends == nil || !ends.After(starts) {
		return storedPhaseStep{}, errPhaseTime
	}
	return storedPhaseStep{Phase: item.Phase, Mode: "range", StartsAt: starts, EndsAt: ends}, nil
}

func lastPhase(steps []storedPhaseStep) *storedPhaseStep {
	if len(steps) == 0 {
		return nil
	}
	step := steps[len(steps)-1]
	return &step
}

func livePhase(steps []storedPhaseStep, now time.Time) string {
	live := "draft"
	for i := range steps {
		if steps[i].StartsAt.After(now) {
			break
		}
		if i > 0 && steps[i-1].CompletedAt == nil {
			break
		}
		live = steps[i].Phase
		if steps[i].CompletedAt == nil {
			break
		}
	}
	return live
}

func currentPhase(raw json.RawMessage, stored string, now time.Time) string {
	var steps []storedPhaseStep
	if len(raw) == 0 || json.Unmarshal(raw, &steps) != nil || len(steps) == 0 {
		if stored != "" {
			return stored
		}
		return "draft"
	}
	return livePhase(steps, now)
}

func withCurrentPhase(detail store.EventDetail) store.EventDetail {
	detail.Phase = currentPhase(detail.PhaseSteps, detail.Phase, time.Now())
	return detail
}

func parseStepTime(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, errPhaseTime
	}
	if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return parsed, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, errPhaseTime
	}
	return parsed, nil
}

func stepEnd(raw *string) (*time.Time, error) {
	if raw == nil {
		return nil, nil
	}
	return optionalStepTime(*raw)
}

func optionalStepTime(raw string) (*time.Time, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parsed, err := parseStepTime(raw)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}

func phaseStepViews(raw json.RawMessage) []PhaseStepView {
	if len(raw) == 0 {
		return []PhaseStepView{}
	}
	var steps []PhaseStepView
	if err := json.Unmarshal(raw, &steps); err != nil || steps == nil {
		return []PhaseStepView{}
	}
	return steps
}
