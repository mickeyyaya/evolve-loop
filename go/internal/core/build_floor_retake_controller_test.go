package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/coversplit"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/hostpressure"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	codeFloorRetakeSkipped = "BUILD_FLOOR_RETAKE_SKIPPED"
	classDeterministic     = "deterministic"
	classBudgetExhausted   = "budget_exhausted"
	classHostLoad          = "host_load"
)

func redFloorOutput(test string) string {
	return fmt.Sprintf("=== RUN   %[1]s\n--- FAIL: %[1]s (0.01s)\n    q_test.go:9: boom\nFAIL\texample.com/m/q\t0.2s\nFAIL\n", test)
}

func scriptedUnitRunner(t *testing.T, outs ...string) *[]string {
	t.Helper()
	var calls []string
	prev := buildSelfCheckRunner
	buildSelfCheckRunner = func(_ context.Context, _, pkg string) (string, bool) {
		out := outs[min(len(calls), len(outs)-1)]
		calls = append(calls, pkg)
		return out, strings.HasPrefix(out, "ok")
	}
	t.Cleanup(func() { buildSelfCheckRunner = prev })
	return &calls
}

func redOnFirstRunAtATreeRunner(t *testing.T, in ReviewInput) *[]string {
	t.Helper()
	var calls []string
	var lastTree string
	prev := buildSelfCheckRunner
	buildSelfCheckRunner = func(_ context.Context, _, pkg string) (string, bool) {
		tree, err := os.ReadFile(filepath.Join(in.Worktree, "go", "q", "q.go"))
		if err != nil {
			t.Errorf("read tree: %v", err)
		}
		calls = append(calls, pkg)
		if string(tree) == lastTree {
			return "ok\n", true
		}
		lastTree = string(tree)
		return redFloorOutput(fmt.Sprintf("TestReplayRun%d", len(calls))), false
	}
	t.Cleanup(func() { buildSelfCheckRunner = prev })
	return &calls
}

func stubFloorHostPressure(t *testing.T, r hostpressure.Reading, err error) {
	t.Helper()
	prev := floorHostPressure
	floorHostPressure = func() (hostpressure.Reading, error) { return r, err }
	t.Cleanup(func() { floorHostPressure = prev })
}

func calmFloorHost(t *testing.T) {
	t.Helper()
	stubFloorHostPressure(t, hostpressure.Reading{Load1: 0.1, CPUs: 8}, nil)
}

func writeFloorPolicy(t *testing.T, root, gates string) {
	t.Helper()
	writeFile(t, filepath.Join(root, ".evolve", "policy.json"), `{"gates":{`+gates+`}}`)
}

func changeFloorTree(t *testing.T, in ReviewInput, n int) {
	t.Helper()
	writeFile(t, filepath.Join(in.Worktree, "go", "q", "q.go"), fmt.Sprintf("package q\n\nfunc F() int { return %d }\n", n))
}

func floorRetakeSignals(c *signalcenter.Center) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if strings.HasPrefix(string(e.Code), "BUILD_FLOOR_RETAKE_") {
			out = append(out, e)
		}
	}
	return out
}

func runUnitFloor(in ReviewInput) string {
	return strings.Join(changedPackageFloorChecks(context.Background(), in, []string{"go/q/q.go"}), "\n")
}

func floorStderr(in ReviewInput) string { return in.Stderr.(*strings.Builder).String() }

func TestFloorRetake_RepeatedFailureAtOneTreeGetsNoThirdRun(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9101
	calmFloorHost(t)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"))

	first := runUnitFloor(in)

	if !strings.Contains(first, "./q: unit tests FAIL") || !strings.Contains(first, "--- FAIL: TestFlaky") {
		t.Fatalf("floor = %q, want the ./q red that names TestFlaky", first)
	}
	if len(*calls) != 2 {
		t.Fatalf("runs = %v, want the first run and one retake", *calls)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 1 || events[0].Code != CodeBuildFloorRetakeRed || events[0].Fields["class"] != classDeterministic {
		t.Fatalf("signals = %+v, want one %s that names class %s", events, CodeBuildFloorRetakeRed, classDeterministic)
	}

	second := runUnitFloor(in)

	if !strings.Contains(second, "--- FAIL: TestFlaky") {
		t.Fatalf("second floor = %q, want the same red kept", second)
	}
	if len(*calls) != 3 {
		t.Fatalf("runs = %v, want one first run and no retake at a tree that already gave the same failure lines twice", *calls)
	}
	events = floorRetakeSignals(signals)
	if len(events) != 2 || string(events[1].Code) != codeFloorRetakeSkipped || events[1].Fields["class"] != classDeterministic {
		t.Fatalf("signals = %+v, want a second one, %s, that names class %s", events, codeFloorRetakeSkipped, classDeterministic)
	}
}

func TestFloorRetake_RepeatedFailureAfterATreeChangeIsRetakenAgain(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9102
	calmFloorHost(t)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"))

	runUnitFloor(in)
	changeFloorTree(t, in, 2)
	runUnitFloor(in)

	if len(*calls) != 4 {
		t.Fatalf("runs = %v, want a first run and a retake at each of the two trees", *calls)
	}
	for _, e := range floorRetakeSignals(signals) {
		if string(e.Code) == codeFloorRetakeSkipped {
			t.Errorf("signal = %+v, want no skip: the tree changed", e)
		}
	}
}

func TestFloorRetake_RepeatedFailureWithDifferentLinesIsNotDeterministic(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9103
	calmFloorHost(t)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"), redFloorOutput("TestOther"))

	out := runUnitFloor(in)

	if len(*calls) != 2 || !strings.Contains(out, "--- FAIL: TestOther") {
		t.Fatalf("runs = %v, floor = %q, want the retake run and the retake red kept", *calls, out)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 1 || events[0].Code != CodeBuildFloorRetakeRed || events[0].Fields["class"] == classDeterministic {
		t.Fatalf("signals = %+v, want one %s that is not class %s: the two runs name different tests", events, CodeBuildFloorRetakeRed, classDeterministic)
	}
}

func TestFloorRetake_RepeatedFailureIsClassifiedThroughTheExportedJudge(t *testing.T) {
	repo := gittest.Fixture(t)
	writeFile(t, filepath.Join(repo.Dir, "go", "go.mod"), "module example.com/m\n\ngo 1.23\n")
	writeFile(t, filepath.Join(repo.Dir, "go", "q", "q.go"), "package q\n\nfunc F() int { return 1 }\n")
	writeFile(t, filepath.Join(repo.Dir, "go", "q", "q_test.go"), "package q\n\nimport \"testing\"\n\nfunc TestFlaky(t *testing.T) { _ = F() }\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-q", "-m", "base")
	base := repo.Git("rev-parse", "HEAD")
	signals := signalcenter.New()
	in := ReviewInput{Phase: string(PhaseBuild), Worktree: repo.Dir, ProjectRoot: t.TempDir(), WorktreeBaseSHA: base, Cycle: 9104, Signals: signals, Stderr: &strings.Builder{}}
	writeFile(t, filepath.Join(repo.Dir, "go", "q", "q.go"), "package q\n\nfunc F() int { return 2 }\n")
	calmFloorHost(t)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"))

	for range 2 {
		lines, err := UnitTestFloorJudge(context.Background(), in)
		if err != nil || len(lines) != 1 || !strings.Contains(lines[0], "--- FAIL: TestFlaky") {
			t.Fatalf("judge = %v, %v, want the one ./q red", lines, err)
		}
	}

	if len(*calls) != 3 {
		t.Fatalf("runs = %v, want two runs at the first call and one at the second", *calls)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 2 || events[0].Fields["class"] != classDeterministic || events[1].Fields["class"] != classDeterministic {
		t.Fatalf("signals = %+v, want both to name class %s", events, classDeterministic)
	}
}

func TestFloorRetake_BudgetStopsTheRetakesOfACycle(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9105
	calmFloorHost(t)
	writeFloorPolicy(t, in.ProjectRoot, `"floor_retake_budget":2`)
	calls := scriptedUnitRunner(t, redFloorOutput("TestA"), "ok\n", redFloorOutput("TestB"), "ok\n", redFloorOutput("TestC"))

	runUnitFloor(in)
	changeFloorTree(t, in, 2)
	runUnitFloor(in)
	changeFloorTree(t, in, 3)
	third := runUnitFloor(in)

	if len(*calls) != 5 {
		t.Fatalf("runs = %v, want three first runs and only the two retakes that the budget grants", *calls)
	}
	if !strings.Contains(third, "--- FAIL: TestC") {
		t.Fatalf("third floor = %q, want the red kept when the budget is spent", third)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 3 || string(events[2].Code) != codeFloorRetakeSkipped || events[2].Fields["class"] != classBudgetExhausted || events[2].Fields["budget"] != "2" {
		t.Fatalf("signals = %+v, want the third to be %s with class %s and budget 2", events, codeFloorRetakeSkipped, classBudgetExhausted)
	}
}

func TestFloorRetake_BudgetZeroRunsNoRetakeAndNamesTheBudget(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9106
	calmFloorHost(t)
	writeFloorPolicy(t, in.ProjectRoot, `"floor_retake_budget":0`)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"))

	out := runUnitFloor(in)

	if len(*calls) != 1 || !strings.Contains(out, "--- FAIL: TestFlaky") {
		t.Fatalf("runs = %v, floor = %q, want the first run alone and its red kept", *calls, out)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 1 || events[0].Fields["class"] != classBudgetExhausted || events[0].Fields["budget"] != "0" {
		t.Fatalf("signals = %+v, want one that names class %s and budget 0", events, classBudgetExhausted)
	}
	if !strings.Contains(floorStderr(in), "budget") {
		t.Errorf("stderr = %q, want the budget named", floorStderr(in))
	}
}

func TestFloorRetake_BudgetIsCountedForEachCycle(t *testing.T) {
	in, _ := retakeRepo(t)
	calmFloorHost(t)
	writeFloorPolicy(t, in.ProjectRoot, `"floor_retake_budget":1`)
	calls := scriptedUnitRunner(t, redFloorOutput("TestA"), "ok\n", redFloorOutput("TestB"), "ok\n", redFloorOutput("TestC"), redFloorOutput("TestD"))

	in.Cycle = 9107
	runUnitFloor(in)
	changeFloorTree(t, in, 2)
	in.Cycle = 9108
	runUnitFloor(in)
	changeFloorTree(t, in, 3)
	in.Cycle = 9107
	runUnitFloor(in)

	if len(*calls) != 5 {
		t.Fatalf("runs = %v, want one retake for each cycle and none for the second red of cycle 9107", *calls)
	}
}

func TestFloorRetake_BudgetDefaultComesFromPolicyData(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9109
	calmFloorHost(t)
	budget := policy.Policy{}.GatesConfig().FloorRetakeBudget
	if budget < 1 {
		t.Fatalf("default floor retake budget = %d, want at least one retake", budget)
	}
	outs := make([]string, 0, 2*budget+1)
	for i := range budget {
		outs = append(outs, redFloorOutput(fmt.Sprintf("TestRound%d", i)), "ok\n")
	}
	outs = append(outs, redFloorOutput("TestLast"))
	calls := scriptedUnitRunner(t, outs...)

	for i := 0; i <= budget; i++ {
		changeFloorTree(t, in, i+2)
		runUnitFloor(in)
	}

	if len(*calls) != 2*budget+1 {
		t.Fatalf("runs = %d, want %d first runs and %d retakes", len(*calls), budget+1, budget)
	}
	events := floorRetakeSignals(signals)
	last := events[len(events)-1]
	if string(last.Code) != codeFloorRetakeSkipped || last.Fields["budget"] != fmt.Sprint(budget) {
		t.Fatalf("last signal = %+v, want a skip that names budget %d", last, budget)
	}
}

func TestFloorRetake_BudgetBindsTheCoverFloorRetake(t *testing.T) {
	signals := signalcenter.New()
	root := t.TempDir()
	writeFloorPolicy(t, root, `"floor_retake_budget":0`)
	calmFloorHost(t)
	passes := 0
	prev := coverPass
	coverPass = func(context.Context, int, string, string, []string, []string) (string, int) {
		passes++
		return "", coverStatusOK
	}
	t.Cleanup(func() { coverPass = prev })
	in := ReviewInput{ProjectRoot: root, Cycle: 9110, Signals: signals, Stderr: &strings.Builder{}}
	plan := coverPlan{in: in, moduleDir: t.TempDir(), profile: filepath.Join(t.TempDir(), "cover.out"), label: "./p", pkgs: []string{"./p"}, runs: []coversplit.Run{{Packages: []string{"./p"}}}}

	red, status := plan.retake(context.Background(), coverRed{out: retakeRedOutput})

	if passes != 0 || status != coverStatusTestsFailed || !strings.Contains(red.out, "--- FAIL: TestFlaky") {
		t.Fatalf("passes = %d, status = %d, red = %q, want no retake pass and the first red kept", passes, status, red.out)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 1 || events[0].Fields["class"] != classBudgetExhausted {
		t.Fatalf("signals = %+v, want one that names class %s", events, classBudgetExhausted)
	}
}

func TestFloorRetake_HostLoadOverThresholdSkipsTheRetake(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9111
	writeFloorPolicy(t, in.ProjectRoot, `"floor_retake_load_per_core":1.5`)
	stubFloorHostPressure(t, hostpressure.Reading{Load1: 12, CPUs: 4}, nil)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"))

	out := runUnitFloor(in)

	if len(*calls) != 1 || !strings.Contains(out, "--- FAIL: TestFlaky") {
		t.Fatalf("runs = %v, floor = %q, want the first run alone and its red kept", *calls, out)
	}
	events := floorRetakeSignals(signals)
	if len(events) != 1 || string(events[0].Code) != codeFloorRetakeSkipped || events[0].Fields["class"] != classHostLoad {
		t.Fatalf("signals = %+v, want one %s that names class %s", events, codeFloorRetakeSkipped, classHostLoad)
	}
	if events[0].Fields["load_per_core"] != "3.00" || events[0].Fields["threshold"] != "1.50" {
		t.Errorf("fields = %v, want load_per_core 3.00 and threshold 1.50", events[0].Fields)
	}
	if stderr := floorStderr(in); !strings.Contains(stderr, "3.00") || !strings.Contains(stderr, "1.50") {
		t.Errorf("stderr = %q, want the reading 3.00 and the threshold 1.50", stderr)
	}
}

func TestFloorRetake_HostLoadBelowThresholdRetakes(t *testing.T) {
	in, signals := retakeRepo(t)
	in.Cycle = 9112
	writeFloorPolicy(t, in.ProjectRoot, `"floor_retake_load_per_core":1.5`)
	stubFloorHostPressure(t, hostpressure.Reading{Load1: 2, CPUs: 4}, nil)
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"), "ok\n")

	out := runUnitFloor(in)

	if len(*calls) != 2 || out != "" {
		t.Fatalf("runs = %v, floor = %q, want the retake run and a green floor", *calls, out)
	}
	if events := floorRetakeSignals(signals); len(events) != 1 || events[0].Code != CodeBuildFloorRetakeGreen {
		t.Fatalf("signals = %+v, want one %s", events, CodeBuildFloorRetakeGreen)
	}
}

func TestFloorRetake_HostLoadUnavailableRetakesAndSaysSo(t *testing.T) {
	in, _ := retakeRepo(t)
	in.Cycle = 9113
	stubFloorHostPressure(t, hostpressure.Reading{}, fmt.Errorf("no load source"))
	calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"), "ok\n")

	runUnitFloor(in)

	if len(*calls) != 2 {
		t.Fatalf("runs = %v, want the retake to run when the load reading is unavailable", *calls)
	}
	if stderr := floorStderr(in); !strings.Contains(stderr, "unavailable") {
		t.Errorf("stderr = %q, want the missing reading reported as unavailable", stderr)
	}
}

func TestFloorRetake_HostLoadThresholdDefaultComesFromPolicyData(t *testing.T) {
	threshold := policy.Policy{}.GatesConfig().FloorRetakeLoadPerCore
	if threshold <= 0 {
		t.Fatalf("default floor retake load threshold = %v, want a positive load for each core", threshold)
	}
	for _, tc := range []struct {
		name     string
		perCore  float64
		wantRuns int
	}{{"over", threshold * 2, 1}, {"under", threshold / 2, 2}} {
		in, _ := retakeRepo(t)
		in.Cycle = 9114
		stubFloorHostPressure(t, hostpressure.Reading{Load1: tc.perCore * 4, CPUs: 4}, nil)
		calls := scriptedUnitRunner(t, redFloorOutput("TestFlaky"), "ok\n")

		runUnitFloor(in)

		if len(*calls) != tc.wantRuns {
			t.Errorf("%s: runs = %v, want %d", tc.name, *calls, tc.wantRuns)
		}
	}
}

func TestFloorRetake_HostLoadDefaultReaderReadsTheRealHost(t *testing.T) {
	reading, err := floorHostPressure()

	if err == nil && reading.CPUs < 1 {
		t.Fatalf("reading = %+v, want a core count when the host load is readable", reading)
	}
}

type cycle2707Trace struct {
	FloorRuns []struct {
		Seq  int    `json:"seq"`
		Ts   string `json:"ts"`
		Mode string `json:"mode"`
	} `json:"floor_runs"`
}

func loadCycle2707Trace(t *testing.T) cycle2707Trace {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "floor_retake_cycle2707_trace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var trace cycle2707Trace
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatal(err)
	}
	if len(trace.FloorRuns) != 14 {
		t.Fatalf("trace lists %d floor runs, want the 14 that cycle 2707 recorded", len(trace.FloorRuns))
	}
	return trace
}

func TestFloorRetake_BudgetReplayOfCycle2707WorstCaseStaysWithinTheBudget(t *testing.T) {
	trace := loadCycle2707Trace(t)
	in, signals := retakeRepo(t)
	in.Cycle = 2707
	calmFloorHost(t)
	budget := policy.Policy{}.GatesConfig().FloorRetakeBudget
	calls := redOnFirstRunAtATreeRunner(t, in)

	for i := range trace.FloorRuns {
		changeFloorTree(t, in, i+2)
		runUnitFloor(in)
	}

	retakes := len(*calls) - len(trace.FloorRuns)
	if retakes > budget || retakes < 1 {
		t.Fatalf("retake runs = %d over 14 floor runs, want from 1 to the budget %d", retakes, budget)
	}
	skips := 0
	for _, e := range floorRetakeSignals(signals) {
		if string(e.Code) == codeFloorRetakeSkipped && e.Fields["class"] == classBudgetExhausted {
			skips++
		}
	}
	if skips != len(trace.FloorRuns)-budget {
		t.Fatalf("budget skips = %d, want %d: each floor run past the budget names the budget", skips, len(trace.FloorRuns)-budget)
	}
}

func TestFloorRetake_BudgetReplayOfCycle2707HostStateShapeMakesOneRetake(t *testing.T) {
	trace := loadCycle2707Trace(t)
	in, _ := retakeRepo(t)
	in.Cycle = 2708
	calmFloorHost(t)
	budget := policy.Policy{}.GatesConfig().FloorRetakeBudget
	calls := scriptedUnitRunner(t, redFloorOutput("TestDiskFloorOneHome_NewKeyAloneIsOneFloorForEveryReader"))

	for range trace.FloorRuns {
		runUnitFloor(in)
	}

	retakes := len(*calls) - len(trace.FloorRuns)
	if retakes != 1 || retakes > budget {
		t.Fatalf("retake runs = %d over 14 floor runs at one tree, want one: the same lines on two runs end the retakes", retakes)
	}
}
