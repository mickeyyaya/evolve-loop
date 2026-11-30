//go:build acs

package cycle2724

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	controllerFile = "go/internal/core/build_floor_retake_controller.go"
	designNote     = "docs/research/build-floor-retry-controller-2026-11.md"
	traceFixture   = "go/internal/core/testdata/floor_retake_cycle2707_trace.json"
)

type testRun struct {
	once     sync.Once
	out      string
	funcCov  string
	tmpDir   string
	covError string
}

var (
	coreRun   testRun
	policyRun testRun
)

func TestMain(m *testing.M) {
	code := m.Run()
	for _, r := range []*testRun{&coreRun, &policyRun} {
		if r.tmpDir != "" {
			os.RemoveAll(r.tmpDir)
		}
	}
	os.Exit(code)
}

func (r *testRun) record(root, profile, stdout, stderr string) {
	r.out = stdout + stderr
	funcOut, funcErr, code, _ := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "tool", "cover", "-func="+profile)
	if code != 0 {
		r.covError = funcErr
		return
	}
	r.funcCov = funcOut
}

func (r *testRun) profileIn(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "acs2724-")
	if err != nil {
		t.Fatal(err)
	}
	r.tmpDir = dir
	return filepath.Join(dir, "cover.out")
}

func (r *testRun) runCore(t *testing.T) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	r.once.Do(func() {
		profile := r.profileIn(t)
		stdout, stderr, _, _ := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-count=1", "-v", "-run", "^TestFloorRetake_", "-coverprofile="+profile, "./internal/core")
		r.record(root, profile, stdout, stderr)
	})
}

func (r *testRun) runPolicy(t *testing.T) {
	t.Helper()
	root := acsassert.RepoRoot(t)
	r.once.Do(func() {
		profile := r.profileIn(t)
		stdout, stderr, _, _ := acsassert.SubprocessOutputIn(filepath.Join(root, "go"), "go", "test", "-count=1", "-v", "-run", "^TestPolicy_FloorRetake", "-coverprofile="+profile, "./internal/policy")
		r.record(root, profile, stdout, stderr)
	})
}

func passedAll(t *testing.T, r *testRun, names ...string) {
	t.Helper()
	for _, name := range names {
		if !strings.Contains(r.out, "--- PASS: "+name+" ") {
			t.Errorf("RED: %s did not pass; run tail:\n%s", name, acsassert.OutputTail(r.out, 12))
		}
	}
}

func coreTests(t *testing.T, names ...string) {
	t.Helper()
	coreRun.runCore(t)
	passedAll(t, &coreRun, names...)
}

func TestC2724_001_RepeatedFailureAtOneTreeGetsNoThirdRunAndNamesTheClass(t *testing.T) {
	coreTests(t,
		"TestFloorRetake_RepeatedFailureAtOneTreeGetsNoThirdRun",
		"TestFloorRetake_RepeatedFailureIsClassifiedThroughTheExportedJudge",
		"TestFloorRetake_RepeatedFailureAfterATreeChangeIsRetakenAgain",
		"TestFloorRetake_RepeatedFailureWithDifferentLinesIsNotDeterministic",
	)
}

func TestC2724_002_RetakeBudgetFromPolicyDataStopsTheFloorRuns(t *testing.T) {
	coreTests(t,
		"TestFloorRetake_BudgetStopsTheRetakesOfACycle",
		"TestFloorRetake_BudgetZeroRunsNoRetakeAndNamesTheBudget",
		"TestFloorRetake_BudgetIsCountedForEachCycle",
		"TestFloorRetake_BudgetDefaultComesFromPolicyData",
		"TestFloorRetake_BudgetBindsTheCoverFloorRetake",
	)
	policyRun.runPolicy(t)
	passedAll(t, &policyRun,
		"TestPolicy_FloorRetakeDefaultsGrantARetakeUnderALoadThreshold",
		"TestPolicy_FloorRetakeBudgetReadsFromPolicyJSONAndHonorsAnExplicitZero",
		"TestPolicy_FloorRetakeLoadThresholdReadsFromPolicyJSONAndIgnoresANonPositiveValue",
	)
}

func TestC2724_003_RetakeIsSkippedUnderHostLoadAndTheOutputNamesReadingAndThreshold(t *testing.T) {
	coreTests(t,
		"TestFloorRetake_HostLoadOverThresholdSkipsTheRetake",
		"TestFloorRetake_HostLoadBelowThresholdRetakes",
		"TestFloorRetake_HostLoadUnavailableRetakesAndSaysSo",
		"TestFloorRetake_HostLoadThresholdDefaultComesFromPolicyData",
		"TestFloorRetake_HostLoadDefaultReaderReadsTheRealHost",
	)
}

func TestC2724_004_ReplayOfCycle2707FloorRunsStaysWithinTheBudget(t *testing.T) {
	root := acsassert.RepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, traceFixture))
	if err != nil {
		t.Fatalf("RED: the recorded trace of the 14 floor runs is missing: %v", err)
	}
	var trace struct {
		FloorRuns []struct {
			Ts string `json:"ts"`
		} `json:"floor_runs"`
	}
	if err := json.Unmarshal(raw, &trace); err != nil || len(trace.FloorRuns) != 14 {
		t.Fatalf("RED: trace = %d floor runs, err = %v, want the 14 of cycle 2707", len(trace.FloorRuns), err)
	}
	coreTests(t,
		"TestFloorRetake_BudgetReplayOfCycle2707WorstCaseStaysWithinTheBudget",
		"TestFloorRetake_BudgetReplayOfCycle2707HostStateShapeMakesOneRetake",
	)
}

var scoreCell = regexp.MustCompile(`[0-9]+(\.[0-9]+)?`)

func approachRows(note string) int {
	rows, inTable, scoreCol := 0, false, -1
	for _, line := range strings.Split(note, "\n") {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		switch {
		case !strings.HasPrefix(strings.TrimSpace(line), "|"):
			inTable, scoreCol = false, -1
		case !inTable:
			for i, c := range cells {
				if strings.Contains(strings.ToLower(c), "score") && strings.Contains(strings.ToLower(line), "approach") {
					inTable, scoreCol = true, i
				}
			}
		case strings.Contains(line, "---"):
		case scoreCol < len(cells) && scoreCell.MatchString(cells[scoreCol]):
			rows++
		}
	}
	return rows
}

// acs-predicate: config-check
func TestC2724_005_DesignNoteScoresThreeApproachesWithTheTraceOfTheFourteenFloorRuns(t *testing.T) {
	root := acsassert.RepoRoot(t)
	note := filepath.Join(root, designNote)
	if !acsassert.FileExists(t, note) {
		t.Fatalf("RED: the design note %s is missing", designNote)
	}
	if _, _, code, _ := acsassert.SubprocessOutputIn(root, "git", "ls-files", "--error-unmatch", designNote); code != 0 {
		t.Errorf("RED: %s is untracked, so it may be dropped at ship", designNote)
	}
	body, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	if rows := approachRows(string(body)); rows < 3 {
		t.Errorf("RED: the note has %d scored approach rows, want a table headed Approach and Score with at least 3 rows", rows)
	}
	raw, err := os.ReadFile(filepath.Join(root, traceFixture))
	if err != nil {
		t.Fatalf("RED: the recorded trace is missing: %v", err)
	}
	var trace struct {
		FloorRuns []struct {
			Seq int    `json:"seq"`
			Ts  string `json:"ts"`
		} `json:"floor_runs"`
	}
	if err := json.Unmarshal(raw, &trace); err != nil {
		t.Fatal(err)
	}
	for _, run := range trace.FloorRuns {
		clock := run.Ts[len("2026-11-29T") : len("2026-11-29T")+8]
		if !strings.Contains(string(body), clock) {
			t.Errorf("RED: the trace in the note omits the floor run at %s (signal seq %d)", clock, run.Seq)
		}
	}
	if !strings.Contains(string(body), "C2") {
		t.Errorf("RED: the note does not name cause C2 that the replay moves from hypothesis")
	}
}

func TestC2724_006_ControllerFunctionsAreAtFullCoverage(t *testing.T) {
	root := acsassert.RepoRoot(t)
	if !acsassert.FileExists(t, filepath.Join(root, controllerFile)) {
		t.Fatalf("RED: %s is missing: the controller code has no home", controllerFile)
	}
	if _, _, code, _ := acsassert.SubprocessOutputIn(root, "git", "ls-files", "--error-unmatch", controllerFile); code != 0 {
		t.Errorf("RED: %s is untracked, so it may be dropped at ship", controllerFile)
	}
	coreRun.runCore(t)
	if coreRun.covError != "" {
		t.Fatalf("RED: no cover profile: %s\n%s", coreRun.covError, acsassert.OutputTail(coreRun.out, 12))
	}
	funcs := 0
	for _, line := range strings.Split(coreRun.funcCov, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[0], "build_floor_retake_controller.go") {
			continue
		}
		funcs++
		pct, err := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-1], "%"), 64)
		if err != nil || pct < 100 {
			t.Errorf("RED: %s covers %s of %s, want 100.0%% under the retake tests", fields[1], fields[len(fields)-1], controllerFile)
		}
	}
	if funcs < 3 {
		t.Errorf("RED: %s has %d functions in the cover profile, want at least 3 (classify, budget, host load)", controllerFile, funcs)
	}
}
