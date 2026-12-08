package lanetime

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestCallerGate_IsTheWordTheSignalCenterGivesTheGateClass(t *testing.T) {
	t.Parallel()
	if CallerGate != string(signalcenter.LockCallerGate) {
		t.Errorf("CallerGate = %q, want %q", CallerGate, signalcenter.LockCallerGate)
	}
}

func TestLockWaitIsGate_OnlyAnEmptyCallerAndTheGateCountAsTheGateClass(t *testing.T) {
	t.Parallel()
	for caller, want := range map[string]bool{"": true, "gate": true, "seat": false, "before-close": false, "console": false} {
		if got := (LockWait{Caller: caller}).IsGate(); got != want {
			t.Errorf("caller %q: IsGate = %t, want %t", caller, got, want)
		}
	}
	for _, caller := range []signalcenter.LockCaller{signalcenter.LockCallerGate, signalcenter.LockCallerBeforeClose, signalcenter.LockCallerSeat, signalcenter.LockCallerConsole, ""} {
		if (LockWait{Caller: string(caller)}).IsGate() != caller.IsGate() {
			t.Errorf("caller %q: lanetime and signalcenter disagree on the gate class", caller)
		}
	}
}

func TestReadCycles_AWaitKeepsItsCallerAndAnAbandonedOrUnserializedWaitStillCounts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := filepath.Join(dir, "runs", "cycle-5")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"ts":"2026-10-19T10:15:00Z","kind":"loop.warning","code":"` + CodeHostVerifyLockWait + `","fields":{"wait_ms":"600000","caller":"seat","outcome":"acquired"}}` + "\n" +
		`{"ts":"2026-10-19T10:16:00Z","kind":"loop.warning","code":"` + CodeHostVerifyLockWait + `","fields":{"wait_ms":"60000","caller":"gate","outcome":"abandoned"}}` + "\n" +
		`{"ts":"2026-10-19T10:17:00Z","kind":"loop.warning","code":"` + CodeHostVerifyLockWait + `","fields":{"wait_ms":"1000","outcome":"unserialized"}}` + "\n"
	if err := os.WriteFile(filepath.Join(run, "signals.ndjson"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	cycles, _, err := ReadCycles(dir, 0, 100)
	if err != nil || len(cycles) != 1 {
		t.Fatalf("cycles %+v err %v, want one cycle", cycles, err)
	}
	want := []LockWait{
		{At: at("10:15"), Wait: 10 * time.Minute, Caller: "seat"},
		{At: at("10:16"), Wait: time.Minute, Caller: "gate"},
		{At: at("10:17"), Wait: time.Second},
	}
	if !reflect.DeepEqual(cycles[0].LockWaits, want) {
		t.Errorf("LockWaits = %+v, want %+v", cycles[0].LockWaits, want)
	}
}

func TestReadCycles_ExcludesBuildFloorRetakeRows(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	run := filepath.Join(dir, "runs", "cycle-6")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"ts":"2026-10-19T10:15:00Z","kind":"loop.warning","code":"` + CodeHostVerifyLockWait + `","fields":{"source":"build-floor","wait_ms":"1000","outcome":"acquired"}}` + "\n" +
		`{"ts":"2026-10-19T10:16:00Z","kind":"loop.warning","code":"` + CodeHostVerifyLockWait + `","fields":{"source":"build-floor-retake","wait_ms":"480000","outcome":"acquired"}}` + "\n" +
		`{"ts":"2026-10-19T10:17:00Z","kind":"loop.warning","code":"HOST_TIER_LOCK_WAIT","fields":{"source":"build-floor-retake","wait_ms":"960000","outcome":"acquired"}}` + "\n"
	if err := os.WriteFile(filepath.Join(run, "signals.ndjson"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}

	cycles, _, err := ReadCycles(dir, 0, 100)
	if err != nil || len(cycles) != 1 {
		t.Fatalf("cycles %+v err %v, want one cycle", cycles, err)
	}
	want := []LockWait{{At: at("10:15"), Wait: time.Second}}
	if !reflect.DeepEqual(cycles[0].LockWaits, want) {
		t.Errorf("LockWaits = %+v, want %+v", cycles[0].LockWaits, want)
	}
}

func TestSamplesOf_EveryWaitIsClampedToTheHostShareAndTheGateWaitKeepsItsOwnClamp(t *testing.T) {
	t.Parallel()
	cycle := Cycle{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:40")}},
		Calls: []Call{{Phase: "build", Start: at("10:00"), End: at("10:10")}},
		LockWaits: []LockWait{
			{At: at("10:15"), Wait: 3 * time.Minute, Caller: "gate"},
			{At: at("10:20"), Wait: 50 * time.Minute, Caller: "seat"},
		},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases[0]

	if got.LockWait != 30*time.Minute || got.LockWaitGate != 3*time.Minute {
		t.Errorf("waits = all %v, gate %v, want all 30m (the host share) and gate 3m", got.LockWait, got.LockWaitGate)
	}
}

func TestSamplesOf_ASeatWaitAddsToTheWaitAndNotToTheGateClassWait(t *testing.T) {
	t.Parallel()
	cycle := Cycle{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:40")}},
		Calls: []Call{{Phase: "build", Start: at("10:00"), End: at("10:10")}},
		LockWaits: []LockWait{
			{At: at("10:15"), Wait: 3 * time.Minute, Caller: "gate"},
			{At: at("10:20"), Wait: 5 * time.Minute, Caller: "seat"},
			{At: at("10:25"), Wait: 2 * time.Minute},
		},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases[0]

	if got.LockWait != 10*time.Minute || got.LockWaitGate != 5*time.Minute {
		t.Errorf("waits = all %v, gate %v, want all 10m and gate 5m (a gate and an unnamed caller)", got.LockWait, got.LockWaitGate)
	}
}

func TestSamplesOf_ASeatOnlyWaitIsNeverAboveTheHostTimeAndLeavesTheGateWaitAtZero(t *testing.T) {
	t.Parallel()
	cycle := Cycle{
		ID:        1,
		Spans:     []Span{{Phase: "build", Start: at("10:00"), End: at("10:30")}},
		LockWaits: []LockWait{{At: at("10:10"), Wait: 50 * time.Minute, Caller: "seat"}},
	}

	got := SamplesOf([]Cycle{cycle})[0].Phases[0]

	if got.LockWait != 30*time.Minute || got.LockWaitGate != 0 {
		t.Errorf("waits = all %v, gate %v, want all clamped to the 30m host time and gate 0", got.LockWait, got.LockWaitGate)
	}
}

func TestPhases_TheStatSumsBothWaitClasses(t *testing.T) {
	t.Parallel()
	cycle := Cycle{
		ID:    1,
		Spans: []Span{{Phase: "build", Start: at("10:00"), End: at("10:40")}},
		LockWaits: []LockWait{
			{At: at("10:15"), Wait: 3 * time.Minute, Caller: "gate"},
			{At: at("10:20"), Wait: 5 * time.Minute, Caller: "seat"},
		},
	}

	stat := Phases([]Cycle{cycle}).Phases[0]

	if stat.LockWait != 8*time.Minute || stat.LockWaitGate != 3*time.Minute {
		t.Errorf("stat waits = all %v, gate %v, want 8m and 3m", stat.LockWait, stat.LockWaitGate)
	}
}

func TestCheck_ASeatWaitKeepsLockWaitShareAtTheOldAllClassNumberAndOnlyTheGatePartIsTheGateShare(t *testing.T) {
	t.Parallel()
	base := checkWave(4, 4, 40)
	base.Cycles[0].LockWaits = []LockWait{{At: at("11:00"), Wait: 45 * time.Minute, Caller: "gate"}}
	seated := checkWave(4, 4, 40)
	seated.Cycles[0].LockWaits = []LockWait{
		{At: at("11:00"), Wait: 45 * time.Minute, Caller: "gate"},
		{At: at("11:05"), Wait: 30 * time.Minute, Caller: "seat"},
	}

	before, after := Check(base, checkBounds), Check(seated, checkBounds)

	untagged := checkWave(4, 4, 40)
	untagged.Cycles[0].LockWaits = []LockWait{
		{At: at("11:00"), Wait: 45 * time.Minute},
		{At: at("11:05"), Wait: 30 * time.Minute},
	}
	old := Check(untagged, checkBounds)

	if after.LockWaitShare != old.LockWaitShare || after.LockWaitShare <= before.LockWaitShare {
		t.Errorf("lock_wait_share = %v, want the old every-wait number %v (above the gate-only %v)", after.LockWaitShare, old.LockWaitShare, before.LockWaitShare)
	}
	if after.GateShare != old.GateShare || after.Status != old.Status {
		t.Errorf("the gate share and verdict changed with the class: %+v against the old %+v", after, old)
	}
	if after.LockWaitGateShare != before.LockWaitShare || after.LockWaitGateShare >= after.LockWaitShare {
		t.Errorf("lock_wait_gate_share = %v, want the gate part only (%v) below lock_wait_share %v", after.LockWaitGateShare, before.LockWaitShare, after.LockWaitShare)
	}
}
