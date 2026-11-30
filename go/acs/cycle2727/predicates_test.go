//go:build acs

package cycle2727

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/dispatchevents"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

var (
	waveStart = time.Date(2026, 11, 21, 8, 17, 37, 0, time.UTC)
	checkTime = waveStart.Add(3 * time.Hour)
	resumedAt = waveStart.Add(-2 * time.Hour)

	sharedFaultKind = dispatchevents.EventVerifySingleFlightUnavailable
	resumedKind     = dispatchevents.EventStallDetected
)

func snapshot(events []wavehealth.CycleEvent) wavehealth.Snapshot {
	return wavehealth.Snapshot{
		Now:      checkTime,
		Settings: policy.Policy{}.WaveCheckinSettings(),
		Loop:     wavehealth.Have(wavehealth.LoopState{Running: true}),
		Wave:     wavehealth.Have(wavehealth.WaveFacts{Start: waveStart, Started: 8, Shipped: 4, PoolLive: wavehealth.Have(5)}),
		Failures: wavehealth.Have(wavehealth.Failures{Breaker: core.BlockerBreakerConfig{IdenticalFingerprintCeiling: 3, ConsecutiveFailuresCeiling: 3}}),
		Abnormal: wavehealth.Have(events),
		Stalls:   wavehealth.Have([]wavehealth.StallLine{}),
		CI:       wavehealth.Have(wavehealth.CIState{Available: true, Status: "completed", Conclusion: "success", RunID: "9001"}),
		DiskFree: wavehealth.Have(uint64(100_000_000_000)),
	}
}

func warnEvents(kind dispatchevents.EventType, firstCycle, cycles, each int, stamp func(cycle, i int) string) []wavehealth.CycleEvent {
	var out []wavehealth.CycleEvent
	for c := 0; c < cycles; c++ {
		for i := 0; i < each; i++ {
			out = append(out, wavehealth.CycleEvent{Cycle: firstCycle + c, Event: dispatchevents.Event{EventType: kind, Severity: dispatchevents.SeverityWarn, Timestamp: stamp(c, i)}})
		}
	}
	return out
}

func resumedStamp(c, i int) string {
	return resumedAt.Add(time.Duration(c*10+i) * time.Minute).Format(time.RFC3339)
}

func inWaveStamp(c, i int) string {
	return waveStart.Add(time.Duration(c*10+i+1) * time.Minute).Format(time.RFC3339)
}

func unreadableStamp(int, int) string { return "not a time" }

func a4(t *testing.T, s wavehealth.Snapshot) wavehealth.Step {
	t.Helper()
	for _, st := range wavehealth.Evaluate(s).Steps {
		if st.ID == "A4" {
			return st
		}
	}
	t.Fatalf("report has no step A4")
	return wavehealth.Step{}
}

func windowStart() string { return waveStart.UTC().Format(time.RFC3339) }

func TestC2727_001_A4IgnoresEventsAResumedCycleLoggedBeforeTheWaveStart(t *testing.T) {
	s := snapshot(warnEvents(resumedKind, 2600, 5, 6, resumedStamp))
	got := a4(t, s)
	if got.Result != wavehealth.ResultOK {
		t.Errorf("A4 result = %s (%q), want OK: every event is stamped before the wave start", got.Result, got.Reading)
	}
	if strings.Contains(got.Reading, "SHARED FAULT") || strings.Contains(got.Reading, string(resumedKind)) {
		t.Errorf("A4 reading %q counts events of a resumed cycle logged before the wave start", got.Reading)
	}
	if !strings.Contains(got.Reading, "no WARN or ERROR event") {
		t.Errorf("A4 reading %q, want it to say no WARN or ERROR event in the wave", got.Reading)
	}
}

func TestC2727_002_A4CountsOnlyTheEventsOfTheWaveWhenARealKindMixesWithResumedOnes(t *testing.T) {
	events := append(
		warnEvents(resumedKind, 2600, 5, 6, resumedStamp),
		warnEvents(sharedFaultKind, 2610, 3, 5, inWaveStamp)...)
	got := a4(t, snapshot(events))
	want := string(sharedFaultKind) + ": 15 event(s) in 3 cycle(s); SHARED FAULT"
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, want) {
		t.Errorf("A4 = {%s %q}, want BRAKE with %q: the larger resumed kind must not hide the shared fault of the wave", got.Result, got.Reading, want)
	}
	if strings.Contains(got.Reading, string(resumedKind)) {
		t.Errorf("A4 reading %q names the kind of a pre-wave event", got.Reading)
	}
}

func TestC2727_003_AnEventStampedAtTheWaveStartCountsAndOneSecondBeforeDoesNot(t *testing.T) {
	atStart := warnEvents(sharedFaultKind, 2620, 3, 5, func(int, int) string { return waveStart.Format(time.RFC3339) })
	got := a4(t, snapshot(atStart))
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, "15 event(s) in 3 cycle(s)") {
		t.Errorf("events stamped at the wave start = {%s %q}, want them counted (BRAKE, 15 in 3)", got.Result, got.Reading)
	}
	justBefore := warnEvents(sharedFaultKind, 2620, 3, 5, func(int, int) string { return waveStart.Add(-time.Second).Format(time.RFC3339) })
	got = a4(t, snapshot(justBefore))
	if got.Result != wavehealth.ResultOK || strings.Contains(got.Reading, "SHARED FAULT") {
		t.Errorf("events one second before the wave start = {%s %q}, want them not counted", got.Result, got.Reading)
	}
}

func TestC2727_004_TheStallTriggerReadsTheSameWindowAsA4(t *testing.T) {
	events := append(
		warnEvents(resumedKind, 2600, 5, 6, resumedStamp),
		warnEvents(sharedFaultKind, 2610, 3, 5, inWaveStamp)...)
	s := snapshot(events)
	var abnormal []wavehealth.StallTrigger
	for _, f := range wavehealth.StallFindings(s, wavehealth.Evaluate(s)) {
		if f.Trigger == wavehealth.TriggerAbnormal {
			abnormal = append(abnormal, f)
		}
	}
	if len(abnormal) != 1 {
		t.Fatalf("abnormal triggers = %+v, want exactly one", abnormal)
	}
	got := abnormal[0]
	if got.Kind != string(sharedFaultKind) {
		t.Errorf("trigger kind = %q, want %q: the pre-wave kind has more events but belongs to no cycle of the wave", got.Kind, sharedFaultKind)
	}
	if len(got.Cycles) != 3 || got.Cycles[0] != 2610 || got.Cycles[2] != 2612 {
		t.Errorf("trigger cycles = %v, want [2610 2611 2612]", got.Cycles)
	}
}

func TestC2727_005_TheStallTriggerNamesNoKindWhenEveryEventPredatesTheWave(t *testing.T) {
	s := snapshot(warnEvents(resumedKind, 2600, 5, 6, resumedStamp))
	brakingA4 := wavehealth.Report{Steps: []wavehealth.Step{{ID: "A4", Reading: "forced", Result: wavehealth.ResultBrake}}, Outcome: wavehealth.OutcomeBrake}
	for _, f := range wavehealth.StallFindings(s, brakingA4) {
		t.Errorf("trigger %+v built from events that all predate the wave start", f)
	}
}

func TestC2727_006_AnEventWithAnUnreadableTimestampStaysInTheCount(t *testing.T) {
	events := append(
		warnEvents(sharedFaultKind, 2630, 3, 5, unreadableStamp),
		warnEvents(sharedFaultKind, 2640, 4, 5, resumedStamp)...)
	s := snapshot(events)
	got := a4(t, s)
	want := string(sharedFaultKind) + ": 15 event(s) in 3 cycle(s); SHARED FAULT"
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, want) {
		t.Errorf("A4 = {%s %q}, want BRAKE with %q: unreadable stamps count, pre-wave stamps do not", got.Result, got.Reading, want)
	}
	for _, f := range wavehealth.StallFindings(s, wavehealth.Evaluate(s)) {
		if f.Trigger == wavehealth.TriggerAbnormal && (f.Kind != string(sharedFaultKind) || len(f.Cycles) != 3) {
			t.Errorf("abnormal trigger %+v, want kind %s over the 3 cycles of the unreadable stamps", f, sharedFaultKind)
		}
	}
}

func TestC2727_007_AnEmptyTimestampStaysInTheCount(t *testing.T) {
	events := warnEvents(sharedFaultKind, 2650, 3, 5, func(int, int) string { return "" })
	got := a4(t, snapshot(events))
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, "15 event(s) in 3 cycle(s)") {
		t.Errorf("A4 = {%s %q}, want events with an empty stamp counted", got.Result, got.Reading)
	}
}

func TestC2727_008_WithoutAKnownWaveStartNoEventIsCutByTheWindow(t *testing.T) {
	s := snapshot(warnEvents(resumedKind, 2600, 3, 5, resumedStamp))
	s.Wave = wavehealth.Known[wavehealth.WaveFacts]{}
	got := a4(t, s)
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, "15 event(s) in 3 cycle(s)") {
		t.Errorf("A4 = {%s %q}, want every event counted when the wave start is unknown", got.Result, got.Reading)
	}
}

func TestC2727_009_TheA4ReadingNamesTheWindowStart(t *testing.T) {
	cases := map[string][]wavehealth.CycleEvent{
		"only pre-wave events":    warnEvents(resumedKind, 2600, 5, 6, resumedStamp),
		"a shared fault":          warnEvents(sharedFaultKind, 2610, 3, 5, inWaveStamp),
		"no event at all":         nil,
		"pre-wave and wave mixed": append(warnEvents(resumedKind, 2600, 5, 6, resumedStamp), warnEvents(sharedFaultKind, 2610, 2, 1, inWaveStamp)...),
	}
	for name, events := range cases {
		got := a4(t, snapshot(events))
		if !strings.Contains(got.Reading, windowStart()) {
			t.Errorf("%s: A4 reading %q does not name the window start %s", name, got.Reading, windowStart())
		}
	}
}

func TestC2727_010_ChangedFunctionsOfWavehealthStayAtFullCoverage(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "cover.out")
	out, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-coverprofile="+profile, "./internal/wavehealth")
	if code != 0 {
		t.Fatalf("wavehealth tests not green (exit %d, %v):\n%s", code, err, acsassert.OutputTail(out+errOut, 25))
	}
	funcs, errOut, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "tool", "cover", "-func="+profile)
	if code != 0 {
		t.Fatalf("go tool cover failed (exit %d, %v): %s", code, err, errOut)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(funcs, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[0], "internal/wavehealth/") {
			continue
		}
		seen[fields[1]] = true
		if fields[len(fields)-1] != "100.0%" {
			t.Errorf("function %s at %s, want 100.0%%", fields[1], fields[len(fields)-1])
		}
	}
	for _, name := range []string{"abnormalStep", "abnormalTrigger", "tallyKinds"} {
		if !seen[name] {
			t.Errorf("coverage report lists no function %s", name)
		}
	}
}
