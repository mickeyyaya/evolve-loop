//go:build acs

package cycle2754

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	baselineCPUSeconds = 85.0
	cpuMeasureRuns     = 2
	hostDirRel         = "cmd/evolve"
	mutantRunTimeout   = 4 * time.Minute
	binaryRunTimeout   = 3 * time.Minute
)

var groupPrefixes = []string{"TestRatchet_Check", "TestKBRecallFlip_", "TestLegacyAdvisorDispatch_", "TestJourneySettle"}

var combinedSelector = "^(" + strings.Join(groupPrefixes, "|") + ")"

var protectedValueFiles = []string{
	"go/Makefile",
	"go/.test-latency.json",
	"go/internal/sizeratchet/offenders.json",
	".github/workflows/go.yml",
}

var scratchDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cycle2754-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	scratchDir = dir
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func scrubbedGo() sysexec.RunFunc {
	return sysexec.WithEnv(sysexec.DefaultRunner, ipcenv.GoTestEnv())
}

type builtBinary struct {
	path string
	err  error
}

var raceBinary = sync.OnceValue(func() builtBinary {
	out := filepath.Join(scratchDir, "evolve.race.test")
	ctx, cancel := context.WithTimeout(context.Background(), mutantRunTimeout)
	defer cancel()
	modDir, err := acsassert.ModuleDir(".")
	if err != nil {
		return builtBinary{err: err}
	}
	stdout, stderr, code, runErr := sysexec.Capture(ctx, scrubbedGo(), modDir, "go",
		"test", "-c", "-race", "-tags", "integration", "-o", out, "./cmd/evolve")
	if code != 0 || runErr != nil {
		return builtBinary{err: fmt.Errorf("go test -c exited %d: %v\n%s", code, runErr, acsassert.OutputTail(stdout+stderr, 30))}
	}
	return builtBinary{path: out}
})

type cpuRun struct {
	seconds float64
	output  string
}

func runCombinedCPU(t *testing.T, binary string) cpuRun {
	t.Helper()
	modDir := acsassert.GoModuleDir(t)
	ctx, cancel := context.WithTimeout(context.Background(), binaryRunTimeout)
	defer cancel()
	cmd := sysexec.Command(ctx, binary, "-test.run", combinedSelector, "-test.count=1", "-test.v", "-test.timeout=3m")
	cmd.Dir = filepath.Join(modDir, filepath.FromSlash(hostDirRel))
	cmd.Env = ipcenv.GoTestEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the four test groups failed under -race: %v\n%s", err, acsassert.OutputTail(string(out), 40))
	}
	state := cmd.ProcessState
	return cpuRun{seconds: (state.UserTime() + state.SystemTime()).Seconds(), output: string(out)}
}

func requireEveryGroupPassed(t *testing.T, output string) {
	t.Helper()
	for _, prefix := range groupPrefixes {
		if !regexp.MustCompile(`(?m)^\s*--- PASS: ` + regexp.QuoteMeta(prefix)).MatchString(output) {
			t.Errorf("no passing test of the group %q ran: a deleted group is not a saving", prefix)
		}
	}
}

func hostLoad() string {
	out, _, _, _ := acsassert.SubprocessOutput("sysctl", "-n", "vm.loadavg")
	return strings.TrimSpace(out)
}

func TestC2754_001_FourTestGroupsUseUnderHalfTheBaselineCPUUnderRace(t *testing.T) {
	built := raceBinary()
	if built.err != nil {
		t.Fatalf("race test binary: %v", built.err)
	}
	best := -1.0
	for i := 0; i < cpuMeasureRuns; i++ {
		run := runCombinedCPU(t, built.path)
		requireEveryGroupPassed(t, run.output)
		t.Logf("run %d: %.1f CPU seconds (user+system) at load %s", i+1, run.seconds, hostLoad())
		if best < 0 || run.seconds < best {
			best = run.seconds
		}
	}
	limit := baselineCPUSeconds / 2
	if best >= limit {
		t.Errorf("the four test groups use %.1f CPU seconds under -race; the baseline of this commit is %.1f and the limit is half of it, %.1f", best, baselineCPUSeconds, limit)
	}
}

type mutant struct {
	name string
	file string
	old  string
	new  string
}

var mutants = map[string]mutant{
	"ratchet": {
		name: "an unknown ratchet verb exits 0 instead of 2",
		file: "cmd/evolve/cmd_ratchet.go",
		old:  "fmt.Fprintln(stderr, ratchetUsage)\n\t\treturn 2",
		new:  "fmt.Fprintln(stderr, ratchetUsage)\n\t\treturn 0",
	},
	"kb-text": {
		name: "the text report calls its decision line verdict instead of flip",
		file: "cmd/evolve/cmd_kb.go",
		old:  `\nflip: %t\n`,
		new:  `\nverdict: %t\n`,
	},
	"kb-margin": {
		name: "the flip report ignores the recorded margin",
		file: "cmd/evolve/cmd_kb.go",
		old:  "margin, err := research.LoadFlipMargin(marginPath)",
		new:  "margin, err := research.LoadFlipMargin(marginPath)\n\tmargin = research.FlipMargin{}",
	},
	"golden-benched": {
		name: "the advisor dispatch ignores the benched families",
		file: "cmd/evolve/router_dispatch.go",
		old:  "return benched[llmroute.Family(cli)]",
		new:  "return false",
	},
	"settle-spend": {
		name: "a settled record is never spent",
		file: "internal/integration/ghci.go",
		old:  "func (GhHost) Spend(root string, rec DeliverableRecord) error { return removeRecord(root, rec) }",
		new:  "func (GhHost) Spend(root string, rec DeliverableRecord) error { return nil }",
	},
	"settle-landed-note": {
		name: "the close of a landed PR carries no landed note",
		file: "internal/integration/settle.go",
		old:  "t.Host.Close(ctx, rec.Ref(), alreadyLanded)",
		new:  `t.Host.Close(ctx, rec.Ref(), "")`,
	},
	"settle-open-member": {
		name: "a batch PR with an open member closes",
		file: "internal/integration/settle.go",
		old:  "if err != nil || state == stateOpen {",
		new:  "if err != nil || state != stateOpen {",
	},
}

type testEvent struct {
	Action string
	Test   string
}

func failedTests(jsonOutput string) (failed []string, seen int) {
	for _, line := range strings.Split(jsonOutput, "\n") {
		var ev testEvent
		if json.Unmarshal([]byte(line), &ev) != nil || ev.Test == "" {
			continue
		}
		switch ev.Action {
		case "fail":
			failed = append(failed, ev.Test)
			seen++
		case "pass", "skip":
			seen++
		}
	}
	return failed, seen
}

func writeOverlay(t *testing.T, goDir string, m mutant) string {
	t.Helper()
	target := filepath.Join(goDir, filepath.FromSlash(m.file))
	src, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read %s: %v", target, err)
	}
	if n := strings.Count(string(src), m.old); n != 1 {
		t.Fatalf("the mutation anchor %q occurs %d times in %s, want exactly 1: the mutant no longer applies", m.old, n, m.file)
	}
	mutated := filepath.Join(t.TempDir(), filepath.Base(m.file))
	if err := os.WriteFile(mutated, []byte(strings.Replace(string(src), m.old, m.new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {target: mutated}})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(path, overlay, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func requireMutantKilled(t *testing.T, key, selector string) {
	t.Helper()
	m := mutants[key]
	goDir := acsassert.GoModuleDir(t)
	overlay := writeOverlay(t, goDir, m)
	ctx, cancel := context.WithTimeout(context.Background(), mutantRunTimeout)
	defer cancel()
	stdout, stderr, code, err := sysexec.Capture(ctx, scrubbedGo(), goDir, "go",
		"test", "-count=1", "-tags", "integration", "-overlay", overlay, "-json", "-timeout", "3m", "-run", selector, "./cmd/evolve")
	if ctx.Err() != nil {
		t.Fatalf("mutant %q did not finish inside %s", m.name, mutantRunTimeout)
	}
	failed, seen := failedTests(stdout)
	switch {
	case seen == 0:
		t.Fatalf("mutant %q ran no test of %s (exit %d, err %v): the mutant or the selector is broken\n%s", m.name, selector, code, err, acsassert.OutputTail(stdout+stderr, 30))
	case len(failed) == 0 && code == 0:
		t.Errorf("mutant %q survived: all %d tests of %s still pass", m.name, seen, selector)
	case len(failed) == 0:
		t.Fatalf("mutant %q broke the build instead of a test (exit %d)\n%s", m.name, code, acsassert.OutputTail(stdout+stderr, 30))
	}
}

func TestC2754_002_RatchetTestFailsOnAnUnknownVerbThatExitsZero(t *testing.T) {
	requireMutantKilled(t, "ratchet", "^TestRatchet_")
}

func TestC2754_003_KBFlipTestsFailOnAReportWithoutTheFlipLine(t *testing.T) {
	requireMutantKilled(t, "kb-text", "^TestKBRecallFlip_")
}

func TestC2754_004_KBFlipTestsFailOnAReportThatIgnoresTheRecordedMargin(t *testing.T) {
	requireMutantKilled(t, "kb-margin", "^TestKBRecallFlip_")
}

func TestC2754_005_GoldenReplayFailsOnAnAdvisorThatIgnoresBenchedFamilies(t *testing.T) {
	requireMutantKilled(t, "golden-benched", "^TestLegacyAdvisorDispatch_")
}

func TestC2754_006_SettleTestsFailOnARecordThatIsNeverSpent(t *testing.T) {
	requireMutantKilled(t, "settle-spend", "^TestJourneySettle")
}

func TestC2754_007_SettleTestsFailOnALandedCloseWithoutTheLandedNote(t *testing.T) {
	requireMutantKilled(t, "settle-landed-note", "^TestJourneySettle")
}

func TestC2754_008_SettleTestsFailOnABatchPRClosedOverAnOpenMember(t *testing.T) {
	requireMutantKilled(t, "settle-open-member", "^TestJourneySettle")
}

func changedProtectedFiles(t *testing.T, repoDir, base string) []string {
	t.Helper()
	out, stderr, code, err := acsassert.SubprocessOutput("git", "-C", repoDir, "diff", "--name-only", base)
	if err != nil || code != 0 {
		t.Fatalf("git diff --name-only %s exited %d: %v\n%s", base, code, err, stderr)
	}
	var changed []string
	for _, name := range strings.Split(strings.TrimSpace(out), "\n") {
		if slices.Contains(protectedValueFiles, name) {
			changed = append(changed, name)
		}
	}
	return changed
}

func TestC2754_009_NoTimeoutMarginOrRatchetFileChangesOnThisBranch(t *testing.T) {
	goDir := acsassert.GoModuleDir(t)
	top, stderr, code, err := acsassert.SubprocessOutput("git", "-C", goDir, "rev-parse", "--show-toplevel")
	if err != nil || code != 0 {
		t.Fatalf("git rev-parse --show-toplevel exited %d: %v\n%s", code, err, stderr)
	}
	repoDir := strings.TrimSpace(top)
	base, stderr, code, err := acsassert.SubprocessOutput("git", "-C", repoDir, "merge-base", "HEAD", "main")
	if err != nil || code != 0 {
		t.Fatalf("git merge-base HEAD main exited %d: %v\n%s", code, err, stderr)
	}
	if changed := changedProtectedFiles(t, repoDir, strings.TrimSpace(base)); len(changed) > 0 {
		t.Errorf("the change touches timeout, margin or ratchet values in %v", changed)
	}
}

func TestC2754_010_TheValueGuardNamesAChangedTimeoutAndIgnoresATestEdit(t *testing.T) {
	repo := gittest.Fixture(t)
	for _, rel := range append(slices.Clone(protectedValueFiles), "go/cmd/evolve/cmd_ratchet_test.go") {
		repo.Write(rel, "before\n")
	}
	repo.Git("add", ".")
	repo.Git("commit", "-q", "-m", "base")
	base := repo.Git("rev-parse", "HEAD")
	if got := changedProtectedFiles(t, repo.Dir, base); len(got) != 0 {
		t.Fatalf("a clean tree reports %v", got)
	}
	repo.Write("go/Makefile", "after\n")
	repo.Write("go/internal/sizeratchet/offenders.json", "after\n")
	repo.Write("go/cmd/evolve/cmd_ratchet_test.go", "after\n")

	got := changedProtectedFiles(t, repo.Dir, base)

	want := []string{"go/Makefile", "go/internal/sizeratchet/offenders.json"}
	if !slices.Equal(got, want) {
		t.Errorf("the guard reports %v, want %v and not the test file", got, want)
	}
}
