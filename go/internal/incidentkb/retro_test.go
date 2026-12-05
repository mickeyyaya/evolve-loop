package incidentkb_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
)

var retroWindow = incidentkb.RetroWindow{
	From: time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC),
	To:   time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC),
}

type fakeSource struct {
	name   string
	events []incidentkb.RetroEvent
	err    error
}

func (s fakeSource) Name() string { return s.name }

func (s fakeSource) Events(incidentkb.RetroWindow) ([]incidentkb.RetroEvent, error) {
	return s.events, s.err
}

func eventsOf(source, kind string, n int, first time.Time) []incidentkb.RetroEvent {
	out := make([]incidentkb.RetroEvent, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, incidentkb.RetroEvent{
			ID:        fmt.Sprintf("%s-%02d", source, i+1),
			Source:    source,
			Kind:      kind,
			At:        first.Add(time.Duration(i) * time.Minute),
			KnownThen: true,
		})
	}
	return out
}

func mapEverythingToARecord(ev incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) {
	if ev.Kind == incidentkb.KindSourceUnreadable {
		return incidentkb.RetroMapping{}, false
	}
	return incidentkb.RetroMapping{To: incidentkb.MapRecord, Ref: "2026-11-29-wave-194-host-cache"}, true
}

func waveFixtureSources() []incidentkb.RetroSource {
	at := retroWindow.From.Add(time.Hour)
	return []incidentkb.RetroSource{
		fakeSource{name: "signals", events: eventsOf("signals", "warn", 5, at)},
		fakeSource{name: "gates", events: eventsOf("gates", "gate-refusal", 2, at.Add(time.Hour))},
		fakeSource{name: "floor", events: eventsOf("floor", "floor-retake", 3, at.Add(2*time.Hour))},
		fakeSource{name: "brakes", events: eventsOf("brakes", "brake", 1, at.Add(3*time.Hour))},
	}
}

func readLedgerLines(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
}

func TestRetro_EveryEventOfTheWindowIsInTheScopeLedger(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := waveFixtureSources()
	outside := incidentkb.RetroEvent{ID: "signals-99", Source: "signals", Kind: "warn", At: retroWindow.To.Add(time.Hour), KnownThen: true}
	sources[0] = fakeSource{name: "signals", events: append(eventsOf("signals", "warn", 5, retroWindow.From.Add(time.Hour)), outside)}

	scope, err := incidentkb.CollectRetro(dir, retroWindow, sources, mapEverythingToARecord)
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if len(scope.Rows) != 11 || scope.Events != 11 || scope.Mapped != 11 || scope.Excluded != 0 || scope.Unmapped != 0 {
		t.Fatalf("scope = events %d mapped %d excluded %d unmapped %d rows %d, want 11 events, 11 mapped, 11 rows", scope.Events, scope.Mapped, scope.Excluded, scope.Unmapped, len(scope.Rows))
	}
	if got := scope.Summary(); got != "events=11 mapped=11 excluded=0 unmapped=0" {
		t.Errorf("Summary = %q", got)
	}
	if lines := readLedgerLines(t, filepath.Join(dir, "scope.ndjson")); len(lines) != 11 {
		t.Errorf("scope.ndjson has %d rows, want 11", len(lines))
	}
	timeline := readLedgerLines(t, filepath.Join(dir, "timeline.ndjson"))
	if len(timeline) != 11 {
		t.Fatalf("timeline.ndjson has %d rows, want 11", len(timeline))
	}
	for i, line := range timeline {
		if !strings.Contains(line, `Z"`) || !strings.Contains(line, `"known_then":true`) || strings.Contains(line, "signals-99") {
			t.Errorf("timeline row %d = %s, want a UTC time, known_then and no event outside the window", i, line)
		}
	}
	for _, name := range []string{"scope.ndjson", "timeline.ndjson"} {
		if err := incidentkb.VerifyRetroChain(filepath.Join(dir, name)); err != nil {
			t.Errorf("VerifyRetroChain(%s): %v", name, err)
		}
	}
	reread, err := incidentkb.ReadRetroScope(dir)
	if err != nil || reread.Summary() != scope.Summary() {
		t.Errorf("ReadRetroScope = %q, %v, want %q", reread.Summary(), err, scope.Summary())
	}
}

func TestRetro_AnUnmappedEventFailsTheCheck(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mapAllButOne := func(ev incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) {
		if ev.ID == "floor-02" {
			return incidentkb.RetroMapping{}, false
		}
		return mapEverythingToARecord(ev)
	}
	scope, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapAllButOne)
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if scope.Unmapped != 1 || scope.Mapped != 10 {
		t.Fatalf("scope = mapped %d unmapped %d, want 10 and 1", scope.Mapped, scope.Unmapped)
	}
	if !slices.Contains(incidentkb.CheckRetro(dir), incidentkb.CodeUnmappedEvent) {
		t.Errorf("CheckRetro = %v, want the code %s", incidentkb.CheckRetro(dir), incidentkb.CodeUnmappedEvent)
	}

	cleanDir := t.TempDir()
	if _, err := incidentkb.CollectRetro(cleanDir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err != nil {
		t.Fatalf("CollectRetro clean: %v", err)
	}
	if got := incidentkb.CheckRetro(cleanDir); len(got) != 0 {
		t.Errorf("CheckRetro of a fully mapped scope = %v, want none", got)
	}
}

func TestRetro_AnExclusionNeedsAReasonFromTheFixedList(t *testing.T) {
	t.Parallel()
	if len(incidentkb.ExclusionReasons) == 0 {
		t.Fatal("ExclusionReasons must hold the fixed list")
	}
	excludeWith := func(reason string) incidentkb.RetroMapper {
		return func(ev incidentkb.RetroEvent) (incidentkb.RetroMapping, bool) {
			return incidentkb.RetroMapping{To: incidentkb.MapExclusion, Reason: reason}, true
		}
	}
	listed, err := incidentkb.CollectRetro(t.TempDir(), retroWindow, waveFixtureSources(), excludeWith(incidentkb.ExclusionReasons[0]))
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if listed.Excluded != 11 || listed.Unmapped != 0 {
		t.Errorf("listed reason: excluded %d unmapped %d, want 11 and 0", listed.Excluded, listed.Unmapped)
	}
	invented, err := incidentkb.CollectRetro(t.TempDir(), retroWindow, waveFixtureSources(), excludeWith("looked unimportant"))
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if invented.Excluded != 0 || invented.Unmapped != 11 {
		t.Errorf("invented reason: excluded %d unmapped %d, want 0 and 11", invented.Excluded, invented.Unmapped)
	}
}

func TestRetro_ASecondRunAppendsAndNeverRewrites(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first := []incidentkb.RetroSource{fakeSource{name: "signals", events: eventsOf("signals", "warn", 3, retroWindow.From.Add(time.Hour))}}
	if _, err := incidentkb.CollectRetro(dir, retroWindow, first, mapEverythingToARecord); err != nil {
		t.Fatalf("first run: %v", err)
	}
	scopePath, timelinePath := filepath.Join(dir, "scope.ndjson"), filepath.Join(dir, "timeline.ndjson")
	scopeBefore, _ := os.ReadFile(scopePath)
	timelineBefore, _ := os.ReadFile(timelinePath)

	second := []incidentkb.RetroSource{fakeSource{name: "signals", events: eventsOf("signals", "warn", 4, retroWindow.From.Add(time.Hour))}}
	scope, err := incidentkb.CollectRetro(dir, retroWindow, second, mapEverythingToARecord)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	scopeAfter, _ := os.ReadFile(scopePath)
	timelineAfter, _ := os.ReadFile(timelinePath)
	if !strings.HasPrefix(string(scopeAfter), string(scopeBefore)) || !strings.HasPrefix(string(timelineAfter), string(timelineBefore)) {
		t.Fatal("the second run changed bytes of the first run")
	}
	if len(readLedgerLines(t, scopePath)) != 4 || len(readLedgerLines(t, timelinePath)) != 4 || scope.Events != 4 {
		t.Errorf("rows = scope %d timeline %d events %d, want 4 each: one new event appends one row and the three known events add none", len(readLedgerLines(t, scopePath)), len(readLedgerLines(t, timelinePath)), scope.Events)
	}
	for _, p := range []string{scopePath, timelinePath} {
		if err := incidentkb.VerifyRetroChain(p); err != nil {
			t.Errorf("VerifyRetroChain(%s) after append: %v", p, err)
		}
	}
}

func TestRetro_ARewrittenRowBreaksTheChain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scope.ndjson")
	raw, _ := os.ReadFile(path)
	tampered := strings.Replace(string(raw), "warn", "info", 1)
	if tampered == string(raw) {
		t.Fatal("the fixture ledger holds no warn row to change")
	}
	if err := os.WriteFile(path, []byte(tampered), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := incidentkb.VerifyRetroChain(path); !errors.Is(err, incidentkb.ErrRetroChain) {
		t.Errorf("VerifyRetroChain = %v, want ErrRetroChain", err)
	}
	if !slices.Contains(incidentkb.CheckRetro(dir), incidentkb.CodeRetroLedgerChain) {
		t.Errorf("CheckRetro = %v, want the code %s", incidentkb.CheckRetro(dir), incidentkb.CodeRetroLedgerChain)
	}
}

func TestRetro_AnUnreadableSourceIsAnEventNotASkip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sources := []incidentkb.RetroSource{
		fakeSource{name: "signals", events: eventsOf("signals", "warn", 2, retroWindow.From.Add(time.Hour))},
		fakeSource{name: "selfheal-store", err: errors.New("permission denied")},
	}
	scope, err := incidentkb.CollectRetro(dir, retroWindow, sources, mapEverythingToARecord)
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if scope.Events != 3 || scope.Unmapped != 1 || scope.Mapped != 2 {
		t.Fatalf("scope = events %d mapped %d unmapped %d, want 3, 2 and 1", scope.Events, scope.Mapped, scope.Unmapped)
	}
	var unreadable []incidentkb.ScopeRow
	for _, row := range scope.Rows {
		if row.Kind == incidentkb.KindSourceUnreadable {
			unreadable = append(unreadable, row)
		}
	}
	if len(unreadable) != 1 || unreadable[0].Source != "selfheal-store" || unreadable[0].Map != incidentkb.MapUnmapped {
		t.Errorf("unreadable rows = %+v, want one unmapped row naming selfheal-store", unreadable)
	}
	if !slices.Contains(incidentkb.CheckRetro(dir), incidentkb.CodeUnmappedEvent) {
		t.Errorf("CheckRetro = %v, want %s for the unreadable store", incidentkb.CheckRetro(dir), incidentkb.CodeUnmappedEvent)
	}
}

func TestRetro_StdoutStderrAndExitCodeAreSeparateEntries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	exit := 3
	run := incidentkb.RetroEvent{
		ID: "floor-run-1", Source: "floor", Kind: "floor-retake", At: retroWindow.From.Add(time.Hour), KnownThen: true,
		Stdout: "PASS: 4 packages", Stderr: "FAIL: go build cache", ExitCode: &exit,
	}
	scope, err := incidentkb.CollectRetro(dir, retroWindow, []incidentkb.RetroSource{fakeSource{name: "floor", events: []incidentkb.RetroEvent{run}}}, mapEverythingToARecord)
	if err != nil {
		t.Fatalf("CollectRetro: %v", err)
	}
	if scope.Events != 1 || len(scope.Rows) != 3 {
		t.Fatalf("events %d rows %d, want 1 event with 3 entry rows", scope.Events, len(scope.Rows))
	}
	want := map[string]string{"floor-run-1/stdout": "PASS: 4 packages", "floor-run-1/stderr": "FAIL: go build cache", "floor-run-1/exit": "3"}
	for _, row := range scope.Rows {
		body, ok := want[row.Entry]
		if !ok {
			t.Errorf("unexpected entry %q", row.Entry)
			continue
		}
		if row.Event != "floor-run-1" || row.Text != body {
			t.Errorf("entry %s = event %q text %q, want event floor-run-1 and text %q", row.Entry, row.Event, row.Text, body)
		}
		delete(want, row.Entry)
	}
	if len(want) != 0 {
		t.Errorf("entries missing: %v", want)
	}
	if got := len(readLedgerLines(t, filepath.Join(dir, "timeline.ndjson"))); got != 3 {
		t.Errorf("timeline rows = %d, want 3, one for each entry", got)
	}
}

func TestRetro_AnEventWithoutRunOutputHasOneEntryNamedByItsID(t *testing.T) {
	t.Parallel()
	scope, err := incidentkb.CollectRetro(t.TempDir(), retroWindow, waveFixtureSources()[:1], mapEverythingToARecord)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range scope.Rows {
		if row.Entry != row.Event {
			t.Errorf("row entry %q != event %q", row.Entry, row.Event)
		}
	}
}

func TestRetroDue_EachTriggerLogsItsInputs(t *testing.T) {
	t.Parallel()
	cfg := incidentkb.RetroDueConfig{RepeatRecords: 2, ShareTrigger: 0.20}
	byKind := func(in incidentkb.RetroDueInputs) map[string]incidentkb.RetroDueTrigger {
		t.Helper()
		got := incidentkb.RetroDue(in, cfg)
		if len(got) != 4 {
			t.Fatalf("RetroDue returned %d triggers, want 4", len(got))
		}
		out := map[string]incidentkb.RetroDueTrigger{}
		for _, tr := range got {
			out[tr.Kind] = tr
		}
		for _, kind := range []string{incidentkb.TriggerBrake, incidentkb.TriggerRepeat, incidentkb.TriggerShare, incidentkb.TriggerOperator} {
			tr, ok := out[kind]
			if !ok || len(tr.Inputs) == 0 {
				t.Fatalf("trigger %q = %+v, want it present with its inputs logged", kind, tr)
			}
		}
		return out
	}

	quiet := byKind(incidentkb.RetroDueInputs{WaveCycles: 35, Classes: map[string]incidentkb.RetroClassCount{"host-state-test": {Records: 1, Cycles: 6}}})
	for kind, tr := range quiet {
		if tr.Fired {
			t.Errorf("trigger %s fired on a quiet wave", kind)
		}
	}

	if !byKind(incidentkb.RetroDueInputs{Brake: true, WaveCycles: 35})[incidentkb.TriggerBrake].Fired {
		t.Error("brake did not fire when the wave engaged the brake")
	}
	if !byKind(incidentkb.RetroDueInputs{Operator: true, WaveCycles: 35})[incidentkb.TriggerOperator].Fired {
		t.Error("operator did not fire when the operator asked")
	}

	repeat := byKind(incidentkb.RetroDueInputs{WaveCycles: 35, Classes: map[string]incidentkb.RetroClassCount{"host-state-test": {Records: 2, Cycles: 3}}})[incidentkb.TriggerRepeat]
	if !repeat.Fired || !mapHasValue(repeat.Inputs, "host-state-test") {
		t.Errorf("repeat = %+v, want fired at 2 records of one class and the class named in its inputs", repeat)
	}

	atShare := byKind(incidentkb.RetroDueInputs{WaveCycles: 35, Classes: map[string]incidentkb.RetroClassCount{"retry-amplification": {Records: 1, Cycles: 7}}})[incidentkb.TriggerShare]
	if !atShare.Fired {
		t.Errorf("share = %+v, want fired at 7 of 35 cycles, which is 20%%", atShare)
	}
	belowShare := byKind(incidentkb.RetroDueInputs{WaveCycles: 35, Classes: map[string]incidentkb.RetroClassCount{"retry-amplification": {Records: 1, Cycles: 6}}})[incidentkb.TriggerShare]
	if belowShare.Fired {
		t.Errorf("share = %+v, want not fired at 6 of 35 cycles", belowShare)
	}
}

func TestRetroDue_AZeroCycleWaveNeverFiresTheShareTrigger(t *testing.T) {
	t.Parallel()
	got := incidentkb.RetroDue(incidentkb.RetroDueInputs{WaveCycles: 0, Classes: map[string]incidentkb.RetroClassCount{"x": {Records: 1, Cycles: 1}}}, incidentkb.RetroDueConfig{RepeatRecords: 2, ShareTrigger: 0.20})
	for _, tr := range got {
		if tr.Kind == incidentkb.TriggerShare && tr.Fired {
			t.Errorf("share fired on a wave of 0 cycles: %+v", tr)
		}
	}
}

func TestRetroState_EachCheckMovesTheRecordOneStateAndOnlyThatCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		from  string
		facts incidentkb.RetroFacts
		want  string
	}{
		{"scoped with 0 unmapped and resolving rows", "scoped", incidentkb.RetroFacts{TimelineRowsResolve: true}, "timeline-frozen"},
		{"timeline-frozen with cited themes and a signed verifier", "timeline-frozen", incidentkb.RetroFacts{ThemesCited: true, VerifierSigned: true}, "analyzed"},
		{"analyzed with causes whose actions pass D33", "analyzed", incidentkb.RetroFacts{ActionsPassStrength: true}, "actions-filed"},
		{"actions-filed with the restart gate passed", "actions-filed", incidentkb.RetroFacts{RestartGatePassed: true}, "restart-gated"},
		{"actions-filed with no brake engaged", "actions-filed", incidentkb.RetroFacts{NoBrakeEngaged: true}, "restart-gated"},
		{"restart-gated with effective classes and verified records", "restart-gated", incidentkb.RetroFacts{ClassesEffective: true, RecordsVerified: true}, "verified"},
		{"verified closed by the operator", "verified", incidentkb.RetroFacts{OperatorClosed: true}, "closed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := incidentkb.NextRetroState(tc.from, tc.facts)
			if err != nil || got.To != tc.want || got.From != tc.from || got.Amendment {
				t.Errorf("NextRetroState = %+v, %v, want %s -> %s with no amendment", got, err, tc.from, tc.want)
			}
		})
	}
}

func TestRetroState_AFailedCheckLeavesTheStateAndDoesNotSkipAhead(t *testing.T) {
	t.Parallel()
	everythingTrue := incidentkb.RetroFacts{
		TimelineRowsResolve: true, ThemesCited: true, VerifierSigned: true, ActionsPassStrength: true,
		RestartGatePassed: true, NoBrakeEngaged: true, ClassesEffective: true, RecordsVerified: true, OperatorClosed: true,
	}
	next, err := incidentkb.NextRetroState("scoped", everythingTrue)
	if err != nil || next.To != "timeline-frozen" {
		t.Errorf("scoped with every fact true = %+v, %v, want exactly one step to timeline-frozen", next, err)
	}

	unmapped := incidentkb.RetroFacts{Unmapped: 1, TimelineRowsResolve: true}
	stay, err := incidentkb.NextRetroState("scoped", unmapped)
	if !errors.Is(err, incidentkb.ErrRetroCheckFailed) || stay.To != "scoped" {
		t.Errorf("scoped with 1 unmapped event = %+v, %v, want to stay at scoped with ErrRetroCheckFailed", stay, err)
	}

	unsigned := incidentkb.RetroFacts{ThemesCited: true}
	stay, err = incidentkb.NextRetroState("timeline-frozen", unsigned)
	if !errors.Is(err, incidentkb.ErrRetroCheckFailed) || stay.To != "timeline-frozen" {
		t.Errorf("timeline-frozen without a signed verifier = %+v, %v, want to stay", stay, err)
	}

	if _, err := incidentkb.NextRetroState("closed", everythingTrue); !errors.Is(err, incidentkb.ErrRetroCheckFailed) {
		t.Errorf("closed has no next state, err = %v", err)
	}
	if _, err := incidentkb.NextRetroState("drafted", everythingTrue); !errors.Is(err, incidentkb.ErrRetroUnknownState) {
		t.Errorf("an unknown state, err = %v, want ErrRetroUnknownState", err)
	}
}

func TestRetroState_ANewEventAfterAnalyzedMovesTheRecordBackToScopedWithAnAmendmentRow(t *testing.T) {
	t.Parallel()
	for _, from := range []string{"analyzed", "actions-filed", "restart-gated", "verified", "closed"} {
		got, err := incidentkb.NextRetroState(from, incidentkb.RetroFacts{NewEventInWindow: true})
		if err != nil || got.To != "scoped" || !got.Amendment || got.From != from {
			t.Errorf("%s with a new event = %+v, %v, want scoped with an amendment", from, got, err)
		}
	}
	recurs, err := incidentkb.NextRetroState("verified", incidentkb.RetroFacts{ClassRecurs: true})
	if err != nil || recurs.To != "scoped" || !recurs.Amendment {
		t.Errorf("verified with a recurring class = %+v, %v, want scoped with an amendment", recurs, err)
	}
	for _, from := range []string{"scoped", "timeline-frozen"} {
		got, _ := incidentkb.NextRetroState(from, incidentkb.RetroFacts{NewEventInWindow: true})
		if got.Amendment {
			t.Errorf("%s with a new event = %+v, want no amendment before analyzed", from, got)
		}
	}

	dir := t.TempDir()
	if _, err := incidentkb.CollectRetro(dir, retroWindow, waveFixtureSources(), mapEverythingToARecord); err != nil {
		t.Fatal(err)
	}
	back, _ := incidentkb.NextRetroState("analyzed", incidentkb.RetroFacts{NewEventInWindow: true})
	if err := incidentkb.AppendRetroAmendment(dir, back, retroWindow.To); err != nil {
		t.Fatalf("AppendRetroAmendment: %v", err)
	}
	lines := readLedgerLines(t, filepath.Join(dir, "timeline.ndjson"))
	last := lines[len(lines)-1]
	if len(lines) != 12 || !strings.Contains(last, `"kind":"amendment"`) || !strings.Contains(last, "analyzed") || !strings.Contains(last, "scoped") {
		t.Errorf("last timeline row of %d = %s, want an amendment row from analyzed to scoped after the 11 event rows", len(lines), last)
	}
	if err := incidentkb.VerifyRetroChain(filepath.Join(dir, "timeline.ndjson")); err != nil {
		t.Errorf("VerifyRetroChain after the amendment: %v", err)
	}
	if err := incidentkb.AppendRetroAmendment(dir, incidentkb.RetroTransition{From: "scoped", To: "timeline-frozen"}, retroWindow.To); err == nil {
		t.Error("AppendRetroAmendment accepted a transition that is not an amendment")
	}
}

const retroFixtureDoc = `---
schema: incident-retro/1
id: 2026-11-29-wave-194-retrospective
title: wave 194 stopped on a shared verify-lock fault
wave: 194
window: {from: "2026-11-29T08:00:00Z", to: "2026-11-29T20:00:00Z"}
trigger: {kind: brake, step: A4, ev: src-01}
status: scoped
records: [2026-11-29-wave-194-host-cache]
scope: {events: 11, mapped: 9, excluded: 2, unmapped: 0}
---

# wave 194 stopped on a shared verify-lock fault
`

func TestRetro_TheRecordTypeParsesAndTheSameCheckReadsIt(t *testing.T) {
	t.Parallel()
	got, err := incidentkb.ParseRetro([]byte(retroFixtureDoc))
	if err != nil {
		t.Fatalf("ParseRetro: %v", err)
	}
	if got.Schema != incidentkb.RetroSchema || got.ID != "2026-11-29-wave-194-retrospective" || got.Wave != 194 || got.Status != "scoped" ||
		got.Trigger.Kind != incidentkb.TriggerBrake || len(got.Records) != 1 ||
		got.Scope.Events != 11 || got.Scope.Mapped != 9 || got.Scope.Excluded != 2 || got.Scope.Unmapped != 0 {
		t.Errorf("ParseRetro = %+v", got)
	}
	if probs := incidentkb.CheckRetroBytes("2026-11-29-wave-194-retrospective", []byte(retroFixtureDoc)); len(probs) != 0 {
		t.Errorf("CheckRetroBytes of a valid record = %v, want none", probs)
	}
	badStatus := strings.Replace(retroFixtureDoc, "status: scoped", "status: drafted", 1)
	if probs := incidentkb.CheckRetroBytes("2026-11-29-wave-194-retrospective", []byte(badStatus)); !anyContains(probs, "status") {
		t.Errorf("CheckRetroBytes with an unknown status = %v, want a problem naming status", probs)
	}
	if probs := incidentkb.CheckRetroBytes("2026-11-29-wave-185-retrospective", []byte(retroFixtureDoc)); !anyContains(probs, "id") {
		t.Errorf("CheckRetroBytes with an id that differs from the file name = %v, want a problem naming id", probs)
	}
	badTrigger := strings.Replace(retroFixtureDoc, "kind: brake", "kind: whim", 1)
	if probs := incidentkb.CheckRetroBytes("2026-11-29-wave-194-retrospective", []byte(badTrigger)); !anyContains(probs, "trigger") {
		t.Errorf("CheckRetroBytes with an unknown trigger kind = %v, want a problem naming trigger", probs)
	}
	for _, state := range incidentkb.RetroStates {
		if state == "" {
			t.Fatal("RetroStates holds an empty state")
		}
	}
	if len(incidentkb.RetroStates) != 7 {
		t.Errorf("RetroStates = %v, want the seven states of plan section 6.4", incidentkb.RetroStates)
	}
}

func TestRetro_CheckAllReadsARetrospectiveInTheIncidentDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	dir := filepath.Join(root, incidentkb.RelDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "2026-11-29-wave-194-retrospective.md"), []byte(retroFixtureDoc), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := incidentkb.CheckAll(root)
	if err != nil {
		t.Fatalf("CheckAll: %v", err)
	}
	if got := report.Problems["2026-11-29-wave-194-retrospective"]; len(got) != 0 {
		t.Errorf("CheckAll problems for the retrospective = %v, want none", got)
	}
	if !slices.Contains(report.Records, "2026-11-29-wave-194-retrospective") {
		t.Errorf("CheckAll records = %v, want the retrospective listed as a checked record", report.Records)
	}
}

func anyContains(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}

func mapHasValue(m map[string]string, want string) bool {
	for k, v := range m {
		if strings.Contains(k, want) || strings.Contains(v, want) {
			return true
		}
	}
	return false
}
