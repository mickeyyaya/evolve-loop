package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover/lifecycle"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

const (
	inWaveFloor  = 2580
	inWaveNumber = 185
)

var inWaveFaultCycles = []int{2582, 2583, 2584}

type inWaveRig struct {
	b         *loopBatchCoordinator
	root, dir string
	start     time.Time
	ticks     chan time.Time
	stopped   atomic.Bool
	every     atomic.Int64
	console   *lockedBuffer
}

func newInWaveRig(t *testing.T, stageJSON string) *inWaveRig {
	t.Helper()
	b, dir, console := supplyCoordinator(t, t.TempDir())
	rig := &inWaveRig{b: b, root: b.cfg.ProjectRoot, dir: dir, start: time.Now().UTC().Add(-75 * time.Minute).Truncate(time.Second), ticks: make(chan time.Time), console: console}
	if err := os.MkdirAll(filepath.Join(dir, "inbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"failure_policy":{"in_wave_brake":{"stage":"` + stageJSON + `"}}}`
	if err := os.WriteFile(filepath.Join(dir, "policy.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	b.inWaveTicker = func(every time.Duration) (<-chan time.Time, func()) {
		rig.every.Store(int64(every))
		return rig.ticks, func() { rig.stopped.Store(true) }
	}
	rig.record(t, wave.Record{Number: inWaveNumber, RunID: rig.start.Format("20060102T150405Z"), CycleFloor: inWaveFloor, StartedAt: rig.start})
	return rig
}

func (r *inWaveRig) record(t *testing.T, rec wave.Record) {
	t.Helper()
	if err := wave.NewStore(r.dir).Save(rec); err != nil {
		t.Fatal(err)
	}
}

func (r *inWaveRig) cycleWithEvents(t *testing.T, cycle int, kind, severity string, count int) {
	t.Helper()
	ws := paths.RunWorkspace(r.root, cycle)
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "run.json"), []byte(fmt.Sprintf(`{"cycle_id":%d,"phase":"build"}`, cycle)), 0o644); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for i := 0; i < count; i++ {
		at := time.Now().UTC().Add(-20 * time.Minute).Format(time.RFC3339)
		lines = append(lines, fmt.Sprintf(`{"event_type":%q,"timestamp":%q,"source_phase":"acs-suite","severity":%q,"details":"x"}`, kind, at, severity))
	}
	if err := os.WriteFile(filepath.Join(ws, "abnormal-events.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (r *inWaveRig) sharedFault(t *testing.T) {
	t.Helper()
	for _, c := range inWaveFaultCycles {
		r.cycleWithEvents(t, c, "verify-single-flight-unavailable", "WARN", 2)
	}
	for _, lane := range []string{"lane-a", "lane-b"} {
		r.b.deps.Signals.Emit(signalcenter.Event{
			Module: signalcenter.ModuleLoop, Origin: "inWaveRig", Kind: signalcenter.KindLoopWave, Code: orchestrator.CodeLaneStalled,
			Severity: signalcenter.SeverityWarn, Reason: "lane " + lane + " has had no event since " + r.start.Format(time.RFC3339), Fields: map[string]string{"todo": lane},
		})
	}
	r.b.deps.Signals.Flush()
}

func (r *inWaveRig) run(t *testing.T, ticks int) {
	t.Helper()
	stop := r.b.startInWaveBrake(context.Background())
	for i := 0; i < ticks; i++ {
		r.ticks <- time.Now()
	}
	stop()
}

func (r *inWaveRig) trips(t *testing.T) []signalcenter.Event {
	t.Helper()
	return supplyEvents(t, r.b, r.dir, wavehealth.CodeInWaveBrakeTrip)
}

func (r *inWaveRig) inboxItems(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(r.dir, "inbox", "in-wave-brake-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (r *inWaveRig) brakeFile() string { return paths.LoopStopPath(r.dir) }

func TestInWaveBrake_ShadowRecordsOneWouldTripAndTouchesNothing(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "shadow")
	rig.sharedFault(t)
	rig.run(t, 3)
	trips := rig.trips(t)
	if len(trips) != 1 {
		t.Fatalf("trip signals = %d, want exactly 1: %+v", len(trips), trips)
	}
	if f := trips[0].Fields; f["stage"] != "shadow" || f["applied"] != "false" || f["rule"] != wavehealth.RuleSharedFault || f["wave"] != "185" {
		t.Errorf("shadow trip fields = %v", f)
	}
	if _, err := os.Stat(rig.brakeFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("shadow engaged the brake: %v", err)
	}
	if items := rig.inboxItems(t); len(items) != 0 {
		t.Errorf("shadow filed %v", items)
	}
	if rig.b.poolHalted() {
		t.Error("the pool is halted at shadow")
	}
}

func TestInWaveBrake_EnforceEngagesTheBrakeFilesOneItemRoutesItAndNamesTheFaultOnce(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	rig.run(t, 3)
	trips := rig.trips(t)
	if len(trips) != 1 {
		t.Fatalf("trip signals = %d, want exactly 1: %+v", len(trips), trips)
	}
	f := trips[0].Fields
	if f["applied"] != "true" || f["stage"] != "enforce" || f["kind"] != "verify-single-flight-unavailable" || f["cycles"] != "2582,2583,2584" || f["lanes"] != "lane-a,lane-b" || f["item"] == "" {
		t.Errorf("enforce trip fields = %v", f)
	}
	if _, err := os.Stat(rig.brakeFile()); err != nil {
		t.Errorf("the brake file is missing: %v", err)
	}
	if !rig.b.poolHalted() {
		t.Error("poolHalted is false after the brake engaged")
	}
	items := rig.inboxItems(t)
	if len(items) != 1 || filepath.Base(items[0]) != f["item"]+".json" {
		t.Fatalf("inbox items = %v, want exactly the item %s", items, f["item"])
	}
	body, err := os.ReadFile(items[0])
	if err != nil {
		t.Fatal(err)
	}
	var item map[string]any
	if err := json.Unmarshal(body, &item); err != nil {
		t.Fatal(err)
	}
	if item["route"] != lifecycle.RouteConsoleValue || !strings.Contains(fmt.Sprint(item["summary"]), "verify-single-flight-unavailable") {
		t.Errorf("item route %v summary %v", item["route"], item["summary"])
	}
	if routed := supplyEvents(t, rig.b, rig.dir, lifecycle.CodeItemRoutedConsole); len(routed) != 1 {
		t.Errorf("INBOX_ITEM_ROUTED_CONSOLE events = %d, want 1", len(routed))
	}
}

func TestInWaveBrake_AReleasedBrakeDoesNotRetripTheSameWaveButANewWaveCan(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	rig.run(t, 1)
	if err := os.Remove(rig.brakeFile()); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 2)
	if _, err := os.Stat(rig.brakeFile()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the same wave tripped twice: %v", err)
	}
	next := rig.start.Add(time.Minute)
	rig.record(t, wave.Record{Number: inWaveNumber + 1, RunID: next.Format("20060102T150405Z"), CycleFloor: inWaveFloor, StartedAt: next})
	rig.run(t, 1)
	if _, err := os.Stat(rig.brakeFile()); err != nil {
		t.Fatalf("a new wave did not trip: %v", err)
	}
}

func TestInWaveBrake_AFailedEngageIsNotLatchedAndRetriesOnTheNextTick(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	if err := os.Mkdir(rig.brakeFile(), 0o755); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 1)
	if got := rig.trips(t); len(got) != 0 || len(rig.inboxItems(t)) != 0 {
		t.Fatalf("a failed engage still announced %v and filed %v", got, rig.inboxItems(t))
	}
	if !strings.Contains(rig.console.String(), "in-wave brake") {
		t.Errorf("the failed engage was not reported: %q", rig.console.String())
	}
	if err := os.Remove(rig.brakeFile()); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 1)
	if got := rig.trips(t); len(got) != 1 {
		t.Fatalf("the retry announced %d trips, want 1", len(got))
	}
}

func TestInWaveBrake_AFailedItemWriteKeepsTheBrakeAndRetries(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	inbox := filepath.Join(rig.dir, "inbox")
	if err := os.Remove(inbox); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inbox, []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 1)
	if _, err := os.Stat(rig.brakeFile()); err != nil {
		t.Errorf("the brake must hold even when the item cannot be written: %v", err)
	}
	if got := rig.trips(t); len(got) != 0 {
		t.Fatalf("a failed item write announced %v", got)
	}
}

func TestInWaveBrake_AFailedRouteIsReportedAndTheTripStillCountsOnce(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	errRoute := errors.New("route refused")
	rig.b.inWavePark = func(string, string) error { return errRoute }
	rig.run(t, 2)
	if got := rig.trips(t); len(got) != 1 || len(rig.inboxItems(t)) != 1 {
		t.Fatalf("trips %d items %d; want 1 and 1", len(got), len(rig.inboxItems(t)))
	}
	if !strings.Contains(rig.console.String(), "route refused") {
		t.Errorf("the route failure was swallowed: %q", rig.console.String())
	}
}

func TestInWaveBrake_NoTripWithoutAnOpenWaveRecordOrWithAShip(t *testing.T) {
	t.Parallel()
	ended := newInWaveRig(t, "enforce")
	ended.sharedFault(t)
	done := ended.start.Add(time.Hour)
	ended.record(t, wave.Record{Number: inWaveNumber, RunID: ended.start.Format("20060102T150405Z"), CycleFloor: inWaveFloor, StartedAt: ended.start, EndedAt: &done})
	ended.run(t, 2)
	if got := ended.trips(t); len(got) != 0 {
		t.Errorf("an ended wave tripped: %v", got)
	}
	none := newInWaveRig(t, "enforce")
	if err := os.RemoveAll(filepath.Join(none.dir, "waves")); err != nil {
		t.Fatal(err)
	}
	none.sharedFault(t)
	none.run(t, 2)
	if got := none.trips(t); len(got) != 0 {
		t.Errorf("no wave record tripped: %v", got)
	}
}

func TestInWaveBrake_AnUnreadableWaveRecordsDirIsReportedAndNeverTrips(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	waves := filepath.Join(rig.dir, "waves")
	if err := os.RemoveAll(waves); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(waves, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 1)
	if got := rig.trips(t); len(got) != 0 {
		t.Errorf("tripped on unreadable records: %v", got)
	}
	if !strings.Contains(rig.console.String(), "in-wave brake") {
		t.Errorf("the unreadable records were not reported: %q", rig.console.String())
	}
}

func TestInWaveBrake_AnUnreadableShipJournalNeverTripsBecauseItUndercountsShips(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	if err := os.Mkdir(filepath.Join(rig.dir, "ship-journal.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 2)
	if got := rig.trips(t); len(got) != 0 {
		t.Fatalf("tripped with an unreadable ship source: %v", got)
	}
	if _, err := os.Stat(rig.brakeFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("engaged the brake on a data gap: %v", err)
	}
	if !strings.Contains(rig.console.String(), "no verdict this tick") {
		t.Errorf("the ship source fault was not reported: %q", rig.console.String())
	}
}

func TestInWaveBrake_AnUnreadableCycleFileIsReportedAndNeverTrips(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	bad := filepath.Join(paths.RunWorkspace(rig.root, 2582), "abnormal-events.jsonl")
	if err := os.WriteFile(bad, []byte("{not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 2)
	if got := rig.trips(t); len(got) != 0 {
		t.Fatalf("tripped on an unreadable cycle file: %v", got)
	}
	if _, err := os.Stat(rig.brakeFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("engaged the brake on a data gap: %v", err)
	}
	if !strings.Contains(rig.console.String(), "in-wave brake") {
		t.Errorf("the data gap was not reported: %q", rig.console.String())
	}
}

func TestInWaveBrake_AnUnknownStageIsReportedAndRunsAtShadow(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "loud")
	rig.sharedFault(t)
	rig.run(t, 1)
	if !strings.Contains(rig.console.String(), "in-wave brake") {
		t.Errorf("the bad stage was not reported: %q", rig.console.String())
	}
	got := rig.trips(t)
	if len(got) != 1 || got[0].Fields["applied"] != "false" {
		t.Fatalf("a bad stage must record at shadow: %+v", got)
	}
}

func TestInWaveBrake_AnUnreadableFailurePolicyUsesTheCompiledBounds(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "shadow")
	body := `{"failure_policy":{"in_wave_brake":{"stage":"shadow"},"categories":{"bad":{"level":"nope","action":"x"}}}}`
	if err := os.WriteFile(filepath.Join(rig.dir, "policy.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.sharedFault(t)
	rig.run(t, 1)
	if len(rig.trips(t)) != 1 {
		t.Fatalf("compiled bounds did not trip: %q", rig.console.String())
	}
	if !strings.Contains(rig.console.String(), "in-wave brake") {
		t.Errorf("the policy fault was not reported: %q", rig.console.String())
	}
}

func TestInWaveBrake_TheTickIntervalComesFromTheThresholds(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "shadow")
	rig.run(t, 0)
	if got := time.Duration(rig.every.Load()); got != 120*time.Second {
		t.Errorf("default interval = %s, want 2m0s", got)
	}
	body := `{"failure_policy":{"thresholds":{"in_wave_check_interval_seconds":30}}}`
	if err := os.WriteFile(filepath.Join(rig.dir, "policy.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.run(t, 0)
	if got := time.Duration(rig.every.Load()); got != 30*time.Second {
		t.Errorf("configured interval = %s, want 30s", got)
	}
}

func TestInWaveBrake_TheDefaultTickerStartsAndTheStopFunctionReturnsBeforeTheDeadline(t *testing.T) {
	t.Parallel()
	b, _, _ := supplyCoordinator(t, t.TempDir())
	stop := b.startInWaveBrake(context.Background())
	stopped := make(chan struct{})
	go func() {
		stop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the stop function did not return: the seat goroutine ignores its context")
	}
}

func TestInWaveBrake_AReadWarningGivesNoVerdictAndIsReported(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	stop := rig.b.startInWaveBrake(context.Background())
	if err := os.WriteFile(filepath.Join(rig.dir, "policy.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.ticks <- time.Now()
	rig.ticks <- time.Now()
	stop()
	if got := rig.trips(t); len(got) != 0 {
		t.Fatalf("tripped with a read warning: %v", got)
	}
	if _, err := os.Stat(rig.brakeFile()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("engaged the brake on a read warning: %v", err)
	}
	if !strings.Contains(rig.console.String(), "no verdict this tick") {
		t.Errorf("the read warning was swallowed: %q", rig.console.String())
	}
}

func TestDispatchPool_StartsAndStopsTheInWaveSeatAroundThePool(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "shadow")
	rig.b.cfg.GoalHash = "inwave-cuj"
	rig.b.deps.Storage = &erroringReadStorage{}
	rig.b.dispatchPool(1, poolPreflightFleet, rig.b.cycleLaunch("/nonexistent-binary", 0))
	if got := time.Duration(rig.every.Load()); got != 120*time.Second {
		t.Fatalf("the seat never started: interval %s", got)
	}
	if !rig.stopped.Load() {
		t.Fatal("the seat outlived the pool dispatch")
	}
}

func TestPool_ASharedFaultEngagesTheBrakeMidWaveAndNoNewLaneLaunches(t *testing.T) {
	t.Parallel()
	rig := newInWaveRig(t, "enforce")
	rig.sharedFault(t)
	stop := rig.b.startInWaveBrake(context.Background())
	defer stop()
	fc := policy.FleetConfig{Count: 1, Concurrency: 1, PlanSource: "triage"}
	launched := make(chan string, 8)
	release := make(chan struct{})
	launch := func(_ context.Context, spec fleet.CycleSpec) (int, error) {
		launched <- spec.Scope[0]
		<-release
		return 0, nil
	}
	run, _ := rig.b.poolRunner(fc, launch, 2)
	done := make(chan []fleet.Result, 1)
	go func() {
		done <- run(context.Background(), []fleet.Todo{{ID: "A"}, {ID: "B"}, {ID: "C"}}, noResupply)
	}()
	if first := <-launched; first != "A" {
		t.Fatalf("first lane = %s", first)
	}
	rig.ticks <- time.Now()
	rig.ticks <- time.Now()
	if !rig.b.poolHalted() {
		t.Fatal("the brake never engaged mid-wave")
	}
	close(release)
	results := <-done
	select {
	case id := <-launched:
		t.Fatalf("lane %s launched after the brake engaged", id)
	default:
	}
	if len(results) != 3 || results[1].Err != fleet.ErrNeverLaunched || results[2].Err != fleet.ErrNeverLaunched {
		t.Fatalf("results = %+v; want B and C never launched", results)
	}
}
