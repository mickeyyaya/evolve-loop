package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

func a2Step(t *testing.T, run checkinRun) wavehealth.Step {
	t.Helper()
	for _, s := range run.report(t).Steps {
		if s.ID == "A2" {
			return s
		}
	}
	t.Fatalf("the report has no step A2:\n%s", run.stdout)
	return wavehealth.Step{}
}

func TestWaveCheckin_A2DroughtIsReadFromTheShipJournalOfTheWave(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)

	early := a2Step(t, p.run(at(t, "2026-11-21T03:30:00Z"), checkinGreenCI, "--json"))
	if early.Result != wavehealth.ResultOK || strings.Contains(early.Reading, "STALL") || !strings.Contains(early.Reading, "last ship") {
		t.Errorf("70 min after the last ship (02:20Z) A2 must be OK and read the last ship: %+v", early)
	}

	stalled := a2Step(t, p.run(at(t, "2026-11-21T04:00:00Z"), checkinGreenCI, "--json"))
	if stalled.Result != wavehealth.ResultBrake || !strings.Contains(stalled.Reading, "STALL") || strings.Contains(stalled.Reading, "BRAKE") {
		t.Errorf("100 min after the last ship with 1 live lane A2 must read STALL and not BRAKE: %+v", stalled)
	}

	stillStalled := a2Step(t, p.run(at(t, "2026-11-21T05:00:00Z"), checkinGreenCI, "--json"))
	if !strings.Contains(stillStalled.Reading, "STALL") || strings.Contains(stillStalled.Reading, "BRAKE") {
		t.Errorf("160 min after the last ship A2 must still read STALL: %+v", stillStalled)
	}

	braked := a2Step(t, p.run(at(t, "2026-11-21T05:25:00Z"), checkinGreenCI, "--json"))
	if braked.Result != wavehealth.ResultBrake || !strings.Contains(braked.Reading, "BRAKE") {
		t.Errorf("185 min after the last ship A2 must read BRAKE: %+v", braked)
	}
}

func TestWaveCheckin_A2DroughtNamesTheIdleCauseOfTheWaveSupply(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	supply := orchestrator.Supply{
		At:     at(t, "2026-11-21T03:55:00Z"),
		Window: 4,
		Counts: map[string]int{orchestrator.ClassAdmissible: 0, orchestrator.ClassWaitingCell: 4, orchestrator.ClassConsoleProtected: 1},
	}
	if err := orchestrator.AppendSupply(filepath.Join(p.evolveDir(), "waves", orchestrator.SupplyFile), supply); err != nil {
		t.Fatal(err)
	}
	got := a2Step(t, p.run(at(t, "2026-11-21T04:00:00Z"), checkinGreenCI, "--json"))
	if !strings.Contains(got.Reading, "STALL") || !strings.Contains(got.Reading, orchestrator.ClassWaitingCell) {
		t.Errorf("A2 must name the class that holds the supply (%s): %+v", orchestrator.ClassWaitingCell, got)
	}
}

func TestWaveCheckin_A2DroughtWithoutAWaveSupplyRecordStillStalls(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	got := a2Step(t, p.run(at(t, "2026-11-21T04:00:00Z"), checkinGreenCI, "--json"))
	if got.Result != wavehealth.ResultBrake || !strings.Contains(got.Reading, "STALL") {
		t.Errorf("a missing supply record must not hide a drought with a live lane: %+v", got)
	}
}

func writeSupply(t *testing.T, dir string, entries ...orchestrator.Supply) {
	t.Helper()
	for _, e := range entries {
		if err := orchestrator.AppendSupply(waveSupplyPath(dir), e); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSupplyFactsOf_ReadsTheLatestSupplyOfTheWave(t *testing.T) {
	t.Parallel()
	from := at(t, "2026-11-21T00:00:00Z")
	later := at(t, "2026-11-21T01:00:00Z")

	empty := t.TempDir()
	if got := supplyFactsOf(empty, from); got.Known {
		t.Errorf("no supply record must be unknown: %+v", got)
	}

	before := t.TempDir()
	writeSupply(t, before, orchestrator.Supply{At: from.Add(-time.Hour), Counts: map[string]int{orchestrator.ClassAdmissible: 3}})
	if got := supplyFactsOf(before, from); got.Known {
		t.Errorf("a supply record older than the wave must be unknown: %+v", got)
	}

	admissible := t.TempDir()
	writeSupply(t, admissible, orchestrator.Supply{At: later, Counts: map[string]int{orchestrator.ClassAdmissible: 2, orchestrator.ClassWaitingCell: 4}})
	got := supplyFactsOf(admissible, from)
	if !got.Known || got.Value.Admissible != 2 || got.Value.IdleCause != "" {
		t.Errorf("admissible supply must carry no idle cause: %+v", got)
	}

	held := t.TempDir()
	writeSupply(t, held, orchestrator.Supply{At: later, Counts: map[string]int{orchestrator.ClassWaitingDeps: 2, orchestrator.ClassWaitingCell: 2, orchestrator.ClassConsoleKind: 1}})
	got = supplyFactsOf(held, from)
	if !got.Known || got.Value.Admissible != 0 || !strings.HasPrefix(got.Value.IdleCause, orchestrator.ClassWaitingCell+": 2 of 5") {
		t.Errorf("held supply must name its largest class, ties by name: %+v", got)
	}

	none := t.TempDir()
	writeSupply(t, none, orchestrator.Supply{At: later, Counts: map[string]int{}})
	got = supplyFactsOf(none, from)
	if !got.Known || got.Value.IdleCause != "" {
		t.Errorf("an empty supply must be known without a cause: %+v", got)
	}
}

func TestSupplyFactsOf_UnreadableRecordIsUnknown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(waveSupplyPath(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := supplyFactsOf(dir, time.Time{}); got.Known {
		t.Errorf("an unreadable supply record must be unknown: %+v", got)
	}
}
