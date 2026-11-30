//go:build acs

package cycle2737

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mickeyyaya/evolve-loop/go/internal/prompts"
	"github.com/mickeyyaya/evolve-loop/go/internal/skillcheck"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const personaLintWarnPrefix = "WARN: persona-standard "

const cleanPersona = "# Evolve Example\n\nRun the check and read its output.\n\n## Before you hand off\n\n- The report is at `<workspace>/example-report.md` with the sections Changes and Verdict.\n"

func runPromptsTests(t *testing.T, pattern string, wantPass ...string) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t),
		"go", "test", "-count=1", "-v", "-run", pattern, "./internal/prompts")
	if code != 0 || err != nil {
		t.Fatalf("go test -run %s ./internal/prompts exited %d (err=%v)\nstdout:\n%s\nstderr:\n%s",
			pattern, code, err, acsassert.OutputTail(stdout, 40), acsassert.OutputTail(stderr, 20))
	}
	for _, name := range wantPass {
		if !strings.Contains(stdout, "--- PASS: "+name) {
			t.Errorf("%s did not report PASS (renamed, skipped or not run):\n%s", name, acsassert.OutputTail(stdout, 40))
		}
	}
}

func skillsCheck(t *testing.T) (code int, stdout, stderr string) {
	t.Helper()
	var out, errb bytes.Buffer
	code = skillcheck.Run(acsassert.RepoRoot(t), false, &out, &errb)
	return code, out.String(), errb.String()
}

func personaWarnLines(stderr string) []string {
	var lines []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(l, personaLintWarnPrefix) {
			lines = append(lines, l)
		}
	}
	return lines
}

func TestC2737_001_EachRuleL1ToL7HasFailingAndPassingFixture(t *testing.T) {
	runPromptsTests(t, "TestPersonaStandardLint_",
		"TestPersonaStandardLint_CleanPersonaHasNoFindings",
		"TestPersonaStandardLint_L1_CapitalEmphasis",
		"TestPersonaStandardLint_L2_ReasoningExtraction",
		"TestPersonaStandardLint_L3_ClosingChecklist",
		"TestPersonaStandardLint_L4_LineBudget",
		"TestPersonaStandardLint_L5_GenericVerificationAndDepthPhrases",
		"TestPersonaStandardLint_L6_ReferenceLinks",
		"TestPersonaStandardLint_L7_TagVocabulary",
	)
}

func TestC2737_002_LintReportsWarningsAndBlocksNothing(t *testing.T) {
	runPromptsTests(t, "TestPersonaStandardLint_WarnsOnly", "TestPersonaStandardLint_WarnsOnly")
	code, stdout, stderr := skillsCheck(t)
	if code != 0 {
		t.Fatalf("skillcheck.Run exited %d with persona findings present, want 0 (warning only)\nstderr:\n%s", code, acsassert.OutputTail(stderr, 30))
	}
	if !strings.Contains(stdout, "check OK") {
		t.Errorf("skillcheck.Run lost its success line:\n%s", stdout)
	}
	if len(personaWarnLines(stderr)) == 0 {
		t.Errorf("skillcheck.Run printed no %q line: the lint is not reached from the production caller\nstderr:\n%s", personaLintWarnPrefix, acsassert.OutputTail(stderr, 30))
	}
}

func TestC2737_003_LintRunsOnCurrentAgentsTreeAndListsFindings(t *testing.T) {
	runPromptsTests(t, "TestPersonaStandardLint_RealTree", "TestPersonaStandardLint_RealTree")
	root := acsassert.RepoRoot(t)
	findings, err := prompts.LintPersonaTree(os.DirFS(root), "agents")
	if err != nil {
		t.Fatalf("LintPersonaTree(agents): %v", err)
	}
	if len(findings) == 0 {
		t.Fatal("no findings on the agents/ tree")
	}
	for _, f := range findings {
		if f.Severity != prompts.SeverityWarning {
			t.Errorf("finding %s is not a warning", f.String())
		}
	}
	_, _, stderr := skillsCheck(t)
	if got := len(personaWarnLines(stderr)); got != len(findings) {
		t.Errorf("skills check listed %d persona-standard warnings, LintPersonaTree found %d", got, len(findings))
	}
}

func TestC2737_004_CleanPersonaAndAtBudgetPersonaStaySilent(t *testing.T) {
	fsys := fstest.MapFS{
		"agents/evolve-clean.md":  &fstest.MapFile{Data: []byte(cleanPersona)},
		"agents/evolve-budget.md": &fstest.MapFile{Data: []byte(cleanPersona + strings.Repeat("- filler line\n", 193))},
		"agents/evolve-over.md":   &fstest.MapFile{Data: []byte(cleanPersona + strings.Repeat("- filler line\n", 194))},
	}
	findings, err := prompts.LintPersonaTree(fsys, "agents")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range findings {
		if f.Persona != "agents/evolve-over.md" || f.Rule != "L4" {
			t.Errorf("unexpected finding %s: only evolve-over.md at 201 lines may report, and only L4", f.String())
		}
	}
	if len(findings) != 1 {
		t.Errorf("findings = %d, want exactly 1 (L4 on the 201-line persona)", len(findings))
	}
}
