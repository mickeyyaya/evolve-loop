package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func classedWait(pid int, seq uint64, cycle int, at time.Time, waitMS, caller, outcome string) signalcenter.Event {
	e := lockWaitEvent(pid, seq, cycle, at, waitMS)
	e.Fields["caller"], e.Fields["outcome"] = caller, outcome
	return e
}

func writeClassedWaits(t *testing.T, evolveDir string, cycle int, events ...signalcenter.Event) {
	t.Helper()
	dir := filepath.Join(evolveDir, "runs", fmt.Sprintf("cycle-%d", cycle))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	center.Subscribe(center.NDJSONSink(func(int) string { return filepath.Join(dir, "signals.ndjson") }))
	for _, e := range events {
		e.Cycle = cycle
		e.Module, e.Origin, e.Kind, e.Severity, e.Reason = signalcenter.ModuleHost, "verifylock.Observer", signalcenter.KindLoopWarning, signalcenter.SeverityInfo, "w"
		center.Emit(e)
	}
}

func TestBuildWaveStatus_TheReportCarriesTheAllClassWaitTheGateClassWaitAndTheOutcomes(t *testing.T) {
	t.Parallel()
	p, rec := rwResumedShipPlane(t)
	writeClassedWaits(t, p.evolveDir(), 12,
		classedWait(0, 0, 12, waveTestClock.Add(time.Minute), "3000", "gate", "acquired"),
		classedWait(0, 0, 12, waveTestClock.Add(time.Minute), "70000", "seat", "abandoned"),
		classedWait(0, 0, 12, waveTestClock.Add(time.Minute), "90000", "before-close", "acquired"),
	)

	report := buildWaveStatus(newWaveHarness().env(p.root), rwPlaneDirs(p), []wave.Record{rec})

	if report.LockWaitMS != 163000 || report.LockGateMS != 3000 {
		t.Errorf("lock wait = all %d, gate %d, want 163000 and 3000", report.LockWaitMS, report.LockGateMS)
	}
	if want := map[string]int{"acquired": 2, "abandoned": 1}; !reflect.DeepEqual(report.LockOutcomes, want) {
		t.Errorf("lock outcomes = %v, want %v", report.LockOutcomes, want)
	}
}

func TestLockWaitTally_SplitsTheGateClassFromAllClassesAndCountsEveryOutcome(t *testing.T) {
	t.Parallel()
	at := hostBase
	var tally lockWaitTally
	for _, e := range []signalcenter.Event{
		classedWait(1, 1, 1, at, "1000", "gate", "acquired"),
		classedWait(1, 2, 1, at, "2000", "", "acquired"),
		classedWait(1, 3, 1, at, "4000", "seat", "acquired"),
		classedWait(1, 4, 1, at, "8000", "before-close", "abandoned"),
		classedWait(1, 5, 1, at, "16000", "console", "unserialized"),
		classedWait(1, 6, 1, at, "0", "seat", "abandoned"),
		classedWait(1, 7, 1, at, "bad", "gate", ""),
		{Code: signalcenter.CodeHostVerifyLockHeld, Fields: map[string]string{"wait_ms": "999999"}},
	} {
		tally.add(e)
	}

	if tally.allMS != 31000 || tally.gateMS != 3000 {
		t.Errorf("tally = all %d, gate %d, want 31000 and 3000", tally.allMS, tally.gateMS)
	}
	want := map[string]int{"acquired": 3, "abandoned": 2, "unserialized": 1}
	if !reflect.DeepEqual(tally.outcomes, want) {
		t.Errorf("outcomes = %v, want %v: a zero-wait abandon is still a claim", tally.outcomes, want)
	}
}

func TestSumWindowLockWait_ASeatAndABeforeCloseWaitStillCountInTheHostPressureWindow(t *testing.T) {
	t.Parallel()
	evolveDir := t.TempDir()
	gate := classedWait(0, 0, 6, hostBase, "3000", "gate", "acquired")
	gate.Fields["source"] = "build-floor"
	writeClassedWaits(t, evolveDir, 6,
		gate,
		classedWait(0, 0, 6, hostBase, "70000", "seat", "acquired"),
		classedWait(0, 0, 6, hostBase, "90000", "before-close", "acquired"),
	)

	got := sumWindowLockWait(evolveDir, time.Hour, time.Now().Add(time.Minute))

	if got != 163*time.Second {
		t.Errorf("sumWindowLockWait = %v, want 163s: the host pressure window sums every class, as before the class split", got)
	}
}

func TestWaveLockTally_ReportsTheGateClassBesideAllClassesAndTheOutcomes(t *testing.T) {
	t.Parallel()
	evolveDir := t.TempDir()
	start := hostBase
	end := start.Add(4 * time.Hour)
	cur := wave.Record{Number: 1, RunID: "r1", CycleFloor: 5, StartedAt: start, EndedAt: &end}
	global := []signalcenter.Event{
		classedWait(1, 1, 7, start.Add(time.Minute), "1000", "gate", "acquired"),
		classedWait(1, 1, 7, start.Add(time.Minute), "1000", "gate", "acquired"),
		classedWait(1, 2, 7, start.Add(time.Minute), "5000", "seat", "abandoned"),
		classedWait(1, 3, 0, start.Add(time.Minute), "7000", "console", "acquired"),
	}

	got := waveLockTally(evolveDir, cur, global)

	if got.allMS != 13000 || got.gateMS != 1000 || got.outcomes["abandoned"] != 1 || got.outcomes["acquired"] != 2 {
		t.Errorf("tally = %+v, want all 13000, gate 1000, 2 acquired and 1 abandoned (one repeated event counted once)", got)
	}
}
