package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type capacityVerdict struct {
	Admitted          bool     `json:"admitted"`
	Measure           string   `json:"measure"`
	TargetWidth       int      `json:"target_width"`
	CapacityWidth     int      `json:"capacity_width"`
	EnforceFlipChecks []string `json:"enforce_flip_checks"`
}

func (p checkinPlane) capacity(args ...string) (checkinRun, capacityVerdict) {
	p.t.Helper()
	var out, errb bytes.Buffer
	rc := runWaveWith(p.harness.env(p.root), append([]string{"capacity", "--project-root", p.root}, args...), &out, &errb)
	run := checkinRun{rc: rc, stdout: out.String(), stderr: errb.String()}
	var verdict capacityVerdict
	if strings.HasPrefix(strings.TrimSpace(run.stdout), "{") {
		if err := json.Unmarshal([]byte(run.stdout), &verdict); err != nil {
			p.t.Fatalf("decode the JSON verdict: %v\n%s", err, run.stdout)
		}
	}
	return run, verdict
}

func TestWaveCapacity_Wave185DataFailsAtWidthEightNamingTheMeasure(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave185Fixture)
	run, verdict := p.capacity("--width", "8", "--json")
	if run.rc == 0 {
		t.Fatalf("exit = 0, want a refusal\n%s%s", run.stdout, run.stderr)
	}
	if verdict.Admitted || verdict.Measure != policy.MeasureLockTimeoutsPerCycle || verdict.TargetWidth != 8 || verdict.CapacityWidth != 1 {
		t.Errorf("verdict = %+v, want refused on %q for width 8 with capacity 1", verdict, policy.MeasureLockTimeoutsPerCycle)
	}
}

func TestWaveCapacity_Wave184DataPassesAtWidthFive(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	run, verdict := p.capacity("--width", "5", "--json")
	if run.rc != 0 || !verdict.Admitted || verdict.TargetWidth != 5 {
		t.Errorf("exit = %d, verdict = %+v, want admitted at width 5\n%s%s", run.rc, verdict, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_Wave184DataRefusesOneLaneOverItsCapacity(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	if run, verdict := p.capacity("--width", "16", "--json"); run.rc != 0 || !verdict.Admitted {
		t.Errorf("width 16: exit = %d, verdict = %+v, want admitted", run.rc, verdict)
	}
	run, verdict := p.capacity("--width", "17", "--json")
	if run.rc == 0 || verdict.Admitted || verdict.Measure != policy.MeasureLockTimeoutsPerCycle || verdict.CapacityWidth != 16 {
		t.Errorf("width 17: exit = %d, verdict = %+v, want refused on %q with capacity 16", run.rc, verdict, policy.MeasureLockTimeoutsPerCycle)
	}
}

func TestWaveCapacity_TheBoundComesFromThePolicyFile(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave185Fixture)
	p.write(".evolve/policy.json", `{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_timeouts_per_cycle_max":20}}}}`)
	if run, verdict := p.capacity("--width", "8", "--json"); run.rc != 0 || !verdict.Admitted {
		t.Errorf("bound 20: exit = %d, verdict = %+v, want admitted on wave 185 data\n%s%s", run.rc, verdict, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_TheFlipOfTheHostWindowAtTwelveNamesTheCapacityCheck(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	_, twelve := p.capacity("--width", "12", "--json")
	if !slices.Contains(twelve.EnforceFlipChecks, policy.CheckCapacity) {
		t.Errorf("width 12: enforce_flip_checks = %v, want it to hold %q", twelve.EnforceFlipChecks, policy.CheckCapacity)
	}
	_, four := p.capacity("--width", "4", "--json")
	if len(four.EnforceFlipChecks) != 0 {
		t.Errorf("width 4: enforce_flip_checks = %v, want none", four.EnforceFlipChecks)
	}
}

func TestWaveCapacity_TheTextReportNamesTheRefusedMeasure(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave185Fixture)
	run, _ := p.capacity("--width", "8")
	if run.rc == 0 || !strings.Contains(run.stdout+run.stderr, policy.MeasureLockTimeoutsPerCycle) {
		t.Errorf("exit = %d, want a refusal whose text names %q\n%s%s", run.rc, policy.MeasureLockTimeoutsPerCycle, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_UsageErrorsExitWithTheUsageCode(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	for name, args := range map[string][]string{
		"no width":             {},
		"a zero width":         {"--width", "0"},
		"a non-numeric width":  {"--width", "wide"},
		"a stray operand":      {"--width", "5", "extra"},
		"a negative width":     {"--width", strconv.Itoa(-3)},
		"a width without text": {"--width"},
	} {
		if run, _ := p.capacity(args...); run.rc != exitUsage {
			t.Errorf("%s: exit = %d, want exitUsage %d\n%s%s", name, run.rc, exitUsage, run.stdout, run.stderr)
		}
	}
}

func TestWaveCapacity_TheTextReportAdmitsAWidthWithinTheMeasure(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	run, _ := p.capacity("--width", "5")
	if run.rc != 0 || !strings.Contains(run.stdout, capacityVerdictAdmit) {
		t.Errorf("exit = %d, want an admission\n%s%s", run.rc, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_ARootWithoutAnEvolveDirectoryExitsWithTheRootCode(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var out, errb bytes.Buffer
	if rc := runWaveWith(newWaveHarness().env(root), []string{"capacity", "--project-root", root, "--width", "5"}, &out, &errb); rc != 2 {
		t.Errorf("exit = %d, want 2\n%s", rc, errb.String())
	}
}

func TestWaveCapacity_AnUnresolvableRootExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	h := newWaveHarness()
	h.rootErr = errors.New("no root")
	var out, errb bytes.Buffer
	if rc := runWaveWith(h.env(t.TempDir()), []string{"capacity", "--width", "5"}, &out, &errb); rc != exitIO {
		t.Errorf("exit = %d, want exitIO %d\n%s", rc, exitIO, errb.String())
	}
}

func TestWaveCapacity_AWaveStoreWithoutRecordsHasNoMeasureAndRefuses(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if rc := runWaveWith(newWaveHarness().env(root), []string{"capacity", "--project-root", root, "--width", "5"}, &out, &errb); rc != capacityExitRefused {
		t.Errorf("exit = %d, want capacityExitRefused %d\n%s%s", rc, capacityExitRefused, out.String(), errb.String())
	}
}

func TestWaveCapacity_ACorruptWaveRecordExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	p.write(".evolve/waves/wave-184.json", "{not json")
	if run, _ := p.capacity("--width", "5"); run.rc != exitIO {
		t.Errorf("exit = %d, want exitIO %d\n%s%s", run.rc, exitIO, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_ACorruptEventLogExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	logs, _ := filepath.Glob(filepath.Join(p.evolveDir(), "runs", "cycle-*"))
	for _, dir := range logs {
		if err := os.WriteFile(filepath.Join(dir, "abnormal-events.jsonl"), []byte("{not json\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if run, _ := p.capacity("--width", "5"); run.rc != exitIO {
		t.Errorf("exit = %d, want exitIO %d\n%s%s", run.rc, exitIO, run.stdout, run.stderr)
	}
}

func TestWaveCapacity_AFailedJSONWriteExitsWithTheIOCode(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	var errb bytes.Buffer
	rc := runWaveWith(p.harness.env(p.root), []string{"capacity", "--project-root", p.root, "--width", "5", "--json"}, &failingWriter{}, &errb)
	if rc != exitIO {
		t.Errorf("exit = %d, want exitIO %d\n%s", rc, exitIO, errb.String())
	}
}

func TestWaveCapacity_TheTextReportListsTheFlipPreconditionAtTwelveLanes(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave184Fixture)
	run, _ := p.capacity("--width", "12")
	if !strings.Contains(run.stdout, "enforce flip precondition: "+policy.CheckCapacity) {
		t.Errorf("want the flip precondition line naming %q\n%s%s", policy.CheckCapacity, run.stdout, run.stderr)
	}
}
