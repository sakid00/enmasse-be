package service

import (
	"strings"
	"testing"
	"time"
)

func TestCleanPhaseSteps(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	raw, phase, open, ids, err := cleanPhaseSteps(nil, now)
	if err != nil || phase != "draft" || open || ids != nil || string(raw) != "[]" {
		t.Fatalf("empty: %s %s %v %v %v", raw, phase, open, ids, err)
	}
	wantErr(t, []PhaseStepInput{{
		Phase:    "registered_artists",
		Mode:     "range",
		StartsAt: "2026-12-16T00:00:00Z",
	}}, now, errPhaseTime)
	end := "2026-12-20T00:00:00Z"
	wantErr(t, []PhaseStepInput{{
		Phase:    "external_curation",
		Mode:     "range",
		StartsAt: "2026-12-16T00:00:00Z",
		EndsAt:   &end,
	}}, now, errPhaseOrder)
	wantErr(t, []PhaseStepInput{{
		Phase:    "internal_curation",
		Mode:     "range",
		StartsAt: "2026-12-16T00:00:00Z",
		EndsAt:   &end,
	}}, now, errPhaseOrder)
}

func TestCurationOrder(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	firstEnd := "2026-12-20T00:00:00Z"
	secondEnd := "2026-12-25T00:00:00Z"
	thirdEnd := "2026-12-30T00:00:00Z"
	intake := PhaseStepInput{
		Phase: "open_call", Mode: "range", StartsAt: "2026-12-16T00:00:00Z", EndsAt: &firstEnd,
	}
	wantPhase(t, []PhaseStepInput{
		intake,
		{Phase: "external_curation", Mode: "range", StartsAt: "2026-12-21T00:00:00Z", EndsAt: &secondEnd},
	}, now, "open_call")
	wantPhase(t, []PhaseStepInput{
		intake,
		{Phase: "internal_curation", Mode: "range", StartsAt: "2026-12-21T00:00:00Z", EndsAt: &secondEnd},
		{Phase: "external_curation", Mode: "range", StartsAt: "2026-12-26T00:00:00Z", EndsAt: &thirdEnd},
	}, now, "open_call")
	wantErr(t, []PhaseStepInput{
		intake,
		{Phase: "external_curation", Mode: "range", StartsAt: "2026-12-21T00:00:00Z", EndsAt: &secondEnd},
		{Phase: "internal_curation", Mode: "range", StartsAt: "2026-12-26T00:00:00Z", EndsAt: &thirdEnd},
	}, now, errPhaseOrder)
	if hasInternalStep([]byte(`[{"phase":"open_call"},{"phase":"external_curation"}]`)) {
		t.Fatal("external only")
	}
	if !hasInternalStep([]byte(`[{"phase":"open_call"},{"phase":"internal_curation"}]`)) {
		t.Fatal("internal step")
	}
}

func TestRegisteredArtists(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	id := "11111111-1111-1111-1111-111111111111"
	end := "2026-12-20T00:00:00Z"
	_, phase, open, ids, err := cleanPhaseSteps([]PhaseStepInput{{
		Phase:     "registered_artists",
		Mode:      "range",
		StartsAt:  "2026-12-16T00:00:00Z",
		EndsAt:    &end,
		ArtistIDs: []string{id, id},
	}}, now)
	if err != nil || phase != "registered_artists" || open || len(ids) != 1 || ids[0].String() != id {
		t.Fatalf("%s %v %v %v", phase, open, ids, err)
	}
	wantErr(t, []PhaseStepInput{{
		Phase:    "registered_artists",
		Mode:     "range",
		StartsAt: "2026-12-16T00:00:00Z",
		EndsAt:   &end,
	}}, now, errRegisteredArtists)
	wantErr(t, []PhaseStepInput{{
		Phase:     "registered_artists",
		Mode:      "range",
		StartsAt:  "2026-12-16T00:00:00Z",
		EndsAt:    &end,
		ArtistIDs: []string{"not-an-id"},
	}}, now, errPhaseStep)
	_, _, open, ids, err = cleanPhaseSteps([]PhaseStepInput{{
		Phase:     "open_call",
		Mode:      "range",
		StartsAt:  "2026-12-16T00:00:00Z",
		EndsAt:    &end,
		ArtistIDs: []string{id},
	}}, now)
	if err != nil || !open || len(ids) != 0 {
		t.Fatalf("open call artists: %v %v %v", open, ids, err)
	}
}

func TestLivePhase(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 17, 3, 0, 0, 0, time.UTC)
	artists := []string{"11111111-1111-1111-1111-111111111111"}
	endedAt := "2026-12-10T00:00:00Z"
	wantPhase(t, []PhaseStepInput{{
		Phase:     "registered_artists",
		Mode:      "range",
		StartsAt:  "2026-12-01T00:00:00Z",
		EndsAt:    &endedAt,
		ArtistIDs: artists,
	}}, now, "registered_artists")
	futureEnd := "2026-12-21T00:00:00Z"
	wantPhase(t, []PhaseStepInput{{
		Phase:     "registered_artists",
		Mode:      "range",
		StartsAt:  "2026-12-20T00:00:00Z",
		EndsAt:    &futureEnd,
		ArtistIDs: artists,
	}}, now, "draft")
	firstEnd := "2026-12-05T00:00:00Z"
	secondEnd := "2026-12-30T00:00:00Z"
	wantPhase(t, []PhaseStepInput{
		{Phase: "registered_artists", Mode: "range", StartsAt: "2026-12-01T00:00:00Z", EndsAt: &firstEnd, ArtistIDs: artists},
		{Phase: "internal_curation", Mode: "range", StartsAt: "2026-12-06T00:00:00Z", EndsAt: &secondEnd},
	}, now, "registered_artists")
	overlapEnd := "2026-12-10T00:00:00Z"
	laterEnd := "2026-12-20T00:00:00Z"
	wantErr(t, []PhaseStepInput{
		{Phase: "registered_artists", Mode: "range", StartsAt: "2026-12-01T00:00:00Z", EndsAt: &overlapEnd, ArtistIDs: artists},
		{Phase: "internal_curation", Mode: "range", StartsAt: "2026-12-09T00:00:00Z", EndsAt: &laterEnd},
	}, now, errPhaseOverlap)
	same := "2026-12-10T00:00:00Z"
	wantErr(t, []PhaseStepInput{
		{Phase: "open_call", Mode: "range", StartsAt: "2026-12-01T00:00:00Z", EndsAt: &same},
		{Phase: "internal_curation", Mode: "range", StartsAt: same, EndsAt: &laterEnd},
	}, now, errPhaseOverlap)
}

func TestPhaseReached(t *testing.T) {
	t.Parallel()
	if phaseReached("draft", "open_call", true) {
		t.Fatal("draft has not reached open call")
	}
	if !phaseReached("internal_curation", "open_call", true) {
		t.Fatal("curation has passed open call")
	}
	if phaseReached("draft", "internal_curation", false) {
		t.Fatal("draft curation")
	}
	if phaseReached("registered_artists", "internal_curation", false) {
		t.Fatal("registered artists has not reached curation")
	}
	if !phaseReached("registered_artists", "registered_artists", false) {
		t.Fatal("registered artists is that phase")
	}
	if !phaseReached("internal_curation", "registered_artists", false) {
		t.Fatal("curation has passed registered artists")
	}
	if !phaseReached("external_curation", "registered_artists", false) {
		t.Fatal("external curation has passed registered artists")
	}
	if !curationStarted("external_curation") || curationStarted("registered_artists") {
		t.Fatal("curation start")
	}
}

func TestHasCurationStep(t *testing.T) {
	t.Parallel()
	if hasCurationStep([]byte(`[{"phase":"open_call"}]`)) {
		t.Fatal("intake only")
	}
	if !hasCurationStep([]byte(`[{"phase":"open_call"},{"phase":"internal_curation"}]`)) {
		t.Fatal("internal step")
	}
	if err := requireCuration([]byte(`[{"phase":"registered_artists"}]`)); err == nil {
		t.Fatal("assignment needs a curation step")
	}
	if err := requireCuration([]byte(`[{"phase":"open_call"},{"phase":"external_curation"}]`)); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCallClosed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	open := []byte(`[{"phase":"open_call","endsAt":"2026-12-31T16:59:59Z"}]`)
	if openCallClosed(open, now) {
		t.Fatal("still open")
	}
	ended := []byte(`[{"phase":"open_call","endsAt":"2026-12-20T00:00:00Z"}]`)
	if !openCallClosed(ended, now) {
		t.Fatal("end passed")
	}
	done := []byte(`[{"phase":"open_call","endsAt":"2026-12-31T16:59:59Z","completedAt":"2026-12-21T00:00:00Z"}]`)
	if !openCallClosed(done, now) {
		t.Fatal("completed")
	}
}

func TestCompleteKeepsSchedule(t *testing.T) {
	t.Parallel()
	raw := []byte(`[{"phase":"open_call","mode":"range","startsAt":"2026-11-01T00:00:00Z","endsAt":"2026-11-30T00:00:00Z","completedAt":"2026-12-01T00:00:00Z"},{"phase":"internal_curation","mode":"range","startsAt":"2026-12-01T00:00:00Z","endsAt":"2026-12-15T00:00:00Z"},{"phase":"external_curation","mode":"range","startsAt":"2026-12-16T00:00:00Z","endsAt":"2026-12-31T00:00:00Z"}]`)
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	if currentPhase(raw, "", now) != "internal_curation" {
		t.Fatal(currentPhase(raw, "", now))
	}
	steps, phase, err := completeCurrentStep(raw, now)
	if err != nil || phase != "external_curation" || !strings.Contains(string(steps), `"endsAt":"2026-12-15T00:00:00Z"`) {
		t.Fatalf("%s %s %v", steps, phase, err)
	}
	early := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	if _, _, err := completeCurrentStep(raw, early); err != errPhaseEarly {
		t.Fatalf("early: %v", err)
	}
	waiting := []byte(`[{"phase":"open_call","mode":"range","startsAt":"2026-11-01T00:00:00Z","endsAt":"2026-11-30T00:00:00Z"},{"phase":"internal_curation","mode":"range","startsAt":"2026-12-20T00:00:00Z","endsAt":"2026-12-31T00:00:00Z"}]`)
	done, phase, err := completeCurrentStep(waiting, now)
	if err != nil || phase != "open_call" || !strings.Contains(string(done), `"completedAt"`) {
		t.Fatalf("waiting: %s %s %v", done, phase, err)
	}
}

func TestExtendEndedPhase(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	stored := []PhaseStepView{{Phase: "open_call", Mode: "range", StartsAt: start, EndsAt: &end}}
	later := "2026-12-25T00:00:00Z"
	raw, _, _, _, err := cleanPhaseSteps([]PhaseStepInput{{
		Phase: "open_call", Mode: "range", StartsAt: "2026-12-01T00:00:00Z", EndsAt: &later,
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	steps, phase, err := preserveFinished(stored, raw, now)
	if err != nil || phase != "open_call" || !strings.Contains(string(steps), later) {
		t.Fatalf("%s %s %v", steps, phase, err)
	}
	done := now
	stored[0].CompletedAt = &done
	if _, _, err := preserveFinished(stored, raw, now); err != errPhaseEdit {
		t.Fatalf("completed: %v", err)
	}
}

func wantPhase(t *testing.T, raw []PhaseStepInput, now time.Time, phase string) {
	t.Helper()
	_, got, _, _, err := cleanPhaseSteps(raw, now)
	if err != nil || got != phase {
		t.Fatalf("%s: got %s %v", phase, got, err)
	}
}

func wantErr(t *testing.T, raw []PhaseStepInput, now time.Time, target error) {
	t.Helper()
	if _, _, _, _, err := cleanPhaseSteps(raw, now); err != target {
		t.Fatalf("%v", err)
	}
}
