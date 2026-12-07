//go:build acs

package cycle2841

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/storage"
	"github.com/mickeyyaya/evolve-loop/go/internal/convergence"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	subjectAtFour     = "task-at-four-blocks"
	subjectAtThree    = "task-at-three-blocks"
	subjectRedesigned = "task-after-one-redesign"
	exitEscalated     = 11
	redesignLinePre   = "convergence decide: CONVERGENCE_REDESIGN: "
	toOperatorLinePre = "convergence decide: CONVERGENCE_TO_OPERATOR: "
)

var (
	buildOnce   sync.Once
	builtBinary string
	buildFailed string
	binaryDir   string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binaryDir != "" {
		os.RemoveAll(binaryDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2841-evolve-")
		if err != nil {
			buildFailed = err.Error()
			return
		}
		binaryDir = dir
		moduleDir, err := acsassert.ModuleDir(".")
		if err != nil {
			buildFailed = err.Error()
			return
		}
		out := filepath.Join(dir, "evolve")
		stdout, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", moduleDir, "build", "-o", out, "./cmd/evolve")
		if runErr != nil || code != 0 {
			buildFailed = "go build ./cmd/evolve failed: " + stdout + stderr
			return
		}
		builtBinary = out
	})
	if buildFailed != "" {
		t.Fatalf("RED: cannot build the evolve binary: %s", buildFailed)
	}
	return builtBinary
}

func requireNamedTestsPass(t *testing.T, pkg string, names ...string) {
	t.Helper()
	pattern := "^(" + strings.Join(names, "|") + ")$"
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-v", "-run", pattern, pkg)
	if code < 0 {
		t.Fatalf("RED: cannot run go test %s: %v", pkg, err)
	}
	if code != 0 {
		t.Errorf("RED: go test %s -run %s exit=%d: %s", pkg, pattern, code, acsassert.OutputTail(stdout+stderr, 25))
		return
	}
	for _, name := range names {
		if !strings.Contains(stdout, "--- PASS: "+name+" ") {
			t.Errorf("RED: %s did not run and pass in %s", name, pkg)
		}
	}
}

type project struct {
	root      string
	evolveDir string
}

func newProject(t *testing.T, stage string, counts map[string]cyclestate.BlockCount) project {
	t.Helper()
	t.Setenv(ipcenv.CycleStateFileKey, "")
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	if err := os.MkdirAll(evolveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	policyJSON := `{"workflow":{"convergence":{"stage":"` + stage + `"}}}`
	if err := os.WriteFile(filepath.Join(evolveDir, "policy.json"), []byte(policyJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := storage.New(evolveDir).UpdateState(context.Background(), func(st *core.State) { st.BlockCounts = counts }); err != nil {
		t.Fatalf("RED: the production writer UpdateState refused the host record: %v", err)
	}
	return project{root: root, evolveDir: evolveDir}
}

func hostCounts() map[string]cyclestate.BlockCount {
	return map[string]cyclestate.BlockCount{
		subjectAtFour:     {Blocks: 4},
		subjectAtThree:    {Blocks: 3},
		subjectRedesigned: {Blocks: 4, Redesigns: 1},
	}
}

type decideRun struct {
	rounds string
	code   int
	stdout string
	stderr string
}

func (p project) decide(t *testing.T, subject string) decideRun {
	t.Helper()
	quoted, err := json.Marshal(subject)
	if err != nil {
		t.Fatal(err)
	}
	body := `{"loop":"console-lane","round":0,"subject":` + string(quoted) +
		`,"rounds":[{"index":0,"findings":[{"id":"h1","severity":"HIGH","status":"OPEN","class":"correctness"}]}],"fixer":{},"judge":{}}`
	rounds := filepath.Join(t.TempDir(), "rounds.json")
	if err := os.WriteFile(rounds, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EVOLVE_PROJECT_ROOT", p.root)
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(p.root, evolveBinary(t), "convergence", "decide", "--input", rounds, "--json")
	if code < 0 {
		t.Fatalf("RED: cannot run the evolve binary: %v", err)
	}
	return decideRun{rounds: rounds, code: code, stdout: stdout, stderr: stderr}
}

func (r decideRun) action(t *testing.T) convergence.Action {
	t.Helper()
	var d convergence.Decision
	if err := json.Unmarshal([]byte(r.stdout), &d); err != nil {
		t.Fatalf("RED: the decision on stdout is not JSON: %v: %q", err, r.stdout)
	}
	return d.Action
}

func (r decideRun) signalText(prefix string) (string, int) {
	var text string
	count := 0
	for _, line := range strings.Split(r.stderr, "\n") {
		if strings.HasPrefix(line, prefix) {
			text, count = strings.TrimPrefix(line, prefix), count+1
		}
	}
	return text, count
}

func wantDecideParts(r decideRun, subject, cause, impact, nextStep string) signalcenter.SixParts {
	return signalcenter.SixParts{
		Operation: "convergence-decide: convergence decision",
		Item:      "subject " + subject + ", 4 blocks",
		Cause:     cause,
		Evidence:  r.rounds + " and blockCounts[" + subject + "] in .evolve/state.json",
		Impact:    impact,
		NextStep:  nextStep,
	}
}

const (
	redesignCause      = "the subject has 4 blocks, past the limit of 3, and the findings of round 0 are still open at the blocking bar"
	toOperatorCause    = "the subject has 4 blocks after 1 redesign, past the limit of 3 again, and the findings of round 0 are still open at the blocking bar"
	redesignNextStep   = "Console: write a design card for the subject and run the architecture review before any new code (ADR-0126 decision 15)"
	toOperatorNextStep = "Operator: decide the subject; no second automatic redesign runs (ADR-0126 decision 15)"
	shadowDecideImpact = "informational: stage shadow, the decision output and the exit code do not change"
	enforceImpact      = "blocked: stage enforce, the verb exits 11 and the subject gets no further fix round"
)

func TestC2841_001_AuditRepairAndConvergenceDecideReachTheRedesignAndToOperatorSignals(t *testing.T) {
	requireNamedTestsPass(t, "./internal/core",
		"TestEscalation_TheTwoCodesAreRegisteredUnderTheConvergenceModuleWithTheirFields",
		"TestEscalation_AuditRepairWiring_APastThreeSubjectReachesTheRedesignSignalThroughTheRepairDecision",
		"TestEscalation_ASecondCountPastThreeFiresToOperatorAndNoSecondRedesign",
		"TestEscalation_NoSignalWhenTheCountIsNotPastThreeOrNoSubjectIsKnown",
	)

	p := newProject(t, "shadow", hostCounts())
	if _, n := p.decide(t, subjectAtFour).signalText(redesignLinePre); n != 1 {
		t.Errorf("RED: evolve convergence decide for a subject at four blocks printed %d CONVERGENCE_REDESIGN lines, want 1", n)
	}
	redesigned := p.decide(t, subjectRedesigned)
	if _, n := redesigned.signalText(toOperatorLinePre); n != 1 {
		t.Errorf("RED: evolve convergence decide for a subject at four blocks after one redesign printed %d CONVERGENCE_TO_OPERATOR lines, want 1", n)
	}
	if _, n := redesigned.signalText(redesignLinePre); n != 0 {
		t.Errorf("RED: a second count printed %d CONVERGENCE_REDESIGN lines, want 0: no second automatic redesign", n)
	}
	atThree := p.decide(t, subjectAtThree)
	for _, prefix := range []string{redesignLinePre, toOperatorLinePre} {
		if _, n := atThree.signalText(prefix); n != 0 {
			t.Errorf("RED: a subject at three blocks printed %d %q lines, want 0", n, prefix)
		}
	}
}

func TestC2841_002_AtShadowTheFlowDoesNotChangeAndTheSignalFires(t *testing.T) {
	requireNamedTestsPass(t, "./internal/core",
		"TestEscalation_AtShadowTheRepairFlowDoesNotChangeAndTheSignalFires",
		"TestEscalation_AtEnforceThePastThreeSubjectStopsTheRepairAndNamesTheDecision",
	)

	shadow := newProject(t, "shadow", hostCounts()).decide(t, subjectAtFour)
	if shadow.code != 0 || shadow.action(t) != convergence.ActionRedesign {
		t.Errorf("RED: shadow changed the verb: exit=%d action=%s stderr=%q, want exit 0 and the Redesign decision on stdout", shadow.code, shadow.action(t), shadow.stderr)
	}
	if _, n := shadow.signalText(redesignLinePre); n != 1 {
		t.Errorf("RED: the signal did not fire at shadow: %d CONVERGENCE_REDESIGN lines in %q", n, shadow.stderr)
	}

	enforce := newProject(t, "enforce", hostCounts()).decide(t, subjectAtFour)
	if enforce.code != exitEscalated || enforce.action(t) != convergence.ActionRedesign {
		t.Errorf("RED: at enforce the verb exit=%d action=%s, want exit %d with the Redesign decision still on stdout", enforce.code, enforce.action(t), exitEscalated)
	}
	if _, n := enforce.signalText(redesignLinePre); n != 1 {
		t.Errorf("RED: the signal did not fire at enforce: %d CONVERGENCE_REDESIGN lines in %q", n, enforce.stderr)
	}
}

func TestC2841_003_EachWholeSignalTextEqualsItsSixPartExpectation(t *testing.T) {
	requireNamedTestsPass(t, "./internal/core",
		"TestEscalation_TheRedesignSignalReadsWithTheWholeSixPartTextAtShadow",
		"TestEscalation_TheRedesignSignalReadsWithTheWholeSixPartTextAtEnforce",
		"TestEscalation_TheToOperatorSignalReadsWithTheWholeSixPartText",
	)

	shadow := newProject(t, "shadow", hostCounts())
	cases := []struct {
		name    string
		project project
		subject string
		prefix  string
		want    func(decideRun) signalcenter.SixParts
	}{
		{"redesign at shadow", shadow, subjectAtFour, redesignLinePre, func(r decideRun) signalcenter.SixParts {
			return wantDecideParts(r, subjectAtFour, redesignCause, shadowDecideImpact, redesignNextStep)
		}},
		{"to-operator at shadow", shadow, subjectRedesigned, toOperatorLinePre, func(r decideRun) signalcenter.SixParts {
			return wantDecideParts(r, subjectRedesigned, toOperatorCause, shadowDecideImpact, toOperatorNextStep)
		}},
		{"redesign at enforce", newProject(t, "enforce", hostCounts()), subjectAtFour, redesignLinePre, func(r decideRun) signalcenter.SixParts {
			return wantDecideParts(r, subjectAtFour, redesignCause, enforceImpact, redesignNextStep)
		}},
	}
	for _, c := range cases {
		run := c.project.decide(t, c.subject)
		text, n := run.signalText(c.prefix)
		if n != 1 {
			t.Errorf("RED: %s printed %d signal lines in %q, want 1", c.name, n, run.stderr)
			continue
		}
		if err := signalcenter.CompareSixParts(text, c.want(run)); err != nil {
			t.Errorf("RED: %s text %q: %v", c.name, text, err)
		}
	}
}

func TestC2841_004_AMessageWithAMissingCauseFailsTheHelper(t *testing.T) {
	requireNamedTestsPass(t, "./internal/signalcenter",
		"TestSixParts_TextIsTheSixLabelledPartsInOrder",
		"TestCompareSixParts_AMessageWithAllSixPartsAndTheExpectedWordsPasses",
		"TestCompareSixParts_AMessageWithAMissingPartFailsAndNamesThePart",
		"TestCompareSixParts_ABareUnknownCauseFailsAndUnknownWithWhatWasCheckedPasses",
	)

	whole := signalcenter.SixParts{
		Operation: "audit-repair: convergence decision",
		Item:      "subject task-x, 4 blocks",
		Cause:     "the subject has 4 blocks, past the limit of 3",
		Evidence:  "audit-report.md and blockCounts[task-x] in .evolve/state.json",
		Impact:    "informational: stage shadow, the repair flow does not change",
		NextStep:  "Console: write a design card for the subject",
	}
	if err := signalcenter.CompareSixParts(whole.Text(), whole); err != nil {
		t.Errorf("RED: a message with all six parts failed the helper: %v", err)
	}
	withoutCause := strings.Replace(whole.Text(), "cause: "+whole.Cause+" | ", "", 1)
	if withoutCause == whole.Text() {
		t.Fatalf("RED: Text() carries no %q part: %q", "cause: ", whole.Text())
	}
	var missing *signalcenter.PartError
	if err := signalcenter.CompareSixParts(withoutCause, whole); !errors.As(err, &missing) || missing.Part != "cause" {
		t.Errorf("RED: a message with a missing cause = %v, want a *PartError for the cause", err)
	}
}

func TestC2841_005_TheSignalCodeDocListsTheTwoCodesAndMatchesTheRegistry(t *testing.T) {
	registryLines := strings.Split(signalcenter.RenderCodes(), "\n")
	docPath := filepath.Join(acsassert.RepoRoot(t), "docs", "architecture", "signal-codes.md")
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read %s: %v", docPath, err)
	}
	docLines := make(map[string]bool)
	for _, line := range strings.Split(string(raw), "\n") {
		docLines[line] = true
	}
	for _, code := range []signalcenter.Code{core.CodeConvergenceRedesign, core.CodeConvergenceToOperator} {
		row := ""
		for _, line := range registryLines {
			if strings.HasPrefix(line, "| `"+string(code)+"` |") {
				row = line
			}
		}
		if row == "" {
			t.Errorf("RED: the registry does not render %s", code)
			continue
		}
		if !docLines[row] {
			t.Errorf("RED: %s lacks the registry row of %s: run evolve signals codes generate", docPath, code)
		}
	}
}
