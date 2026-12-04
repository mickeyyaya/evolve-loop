//go:build acs

package cycle2777

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/evalqualitycheck"
)

const tautologyLine = "true"

func checkEval(t *testing.T, body string) evalqualitycheck.Result {
	t.Helper()
	path := filepath.Join(t.TempDir(), "eval.md")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := evalqualitycheck.Check(evalqualitycheck.Options{Path: path})
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	return res
}

func hasCommand(res evalqualitycheck.Result, line string) bool {
	for _, c := range res.Commands {
		if c.Line == line {
			return true
		}
	}
	return false
}

func lintSource(t *testing.T, src string) []evalqualitycheck.FlakyFinding {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "predicates_test.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err := evalqualitycheck.LintFlakyPredicates(dir)
	if err != nil {
		t.Fatalf("LintFlakyPredicates: %v", err)
	}
	return report.Findings
}

func TestC2777_001_FenceWithLongerInfoStringIsNotABashFence(t *testing.T) {
	for _, info := range []string{"bashful", "notbash", "bash-ish", "bashrc"} {
		res := checkEval(t, "```"+info+"\n"+tautologyLine+"\n```\n")
		if hasCommand(res, tautologyLine) {
			t.Errorf("a ```%s fence was parsed as bash: %q became an eval command", info, tautologyLine)
		}
		if res.Overall == evalqualitycheck.LevelHalt {
			t.Errorf("a ```%s fence must not grade as bash (Overall=HALT)", info)
		}
	}
	for _, info := range []string{"bash", "bash title=\"grader\""} {
		res := checkEval(t, "```"+info+"\n"+tautologyLine+"\n```\n")
		if res.Overall != evalqualitycheck.LevelHalt || !hasCommand(res, tautologyLine) {
			t.Errorf("a ```%s fence is still a bash fence: Overall=%d commands=%+v", info, res.Overall, res.Commands)
		}
	}
}

func TestC2777_002_ShorterFenceInsideLongerFenceDoesNotCloseIt(t *testing.T) {
	nested := "````bash\nls -la\n```\n" + tautologyLine + "\n````\n"
	res := checkEval(t, nested)
	if !hasCommand(res, tautologyLine) || res.Overall != evalqualitycheck.LevelHalt {
		t.Errorf("a ``` line closed a 4-backtick bash fence early, so %q after it was missed: Overall=%d commands=%+v", tautologyLine, res.Overall, res.Commands)
	}
	closedByLonger := checkEval(t, "```bash\nls -la\n````\n"+tautologyLine+"\n")
	if hasCommand(closedByLonger, tautologyLine) {
		t.Errorf("a fence at least as long as the opener closes it; %q after the close is prose", tautologyLine)
	}
	closedByEqual := checkEval(t, "```bash\nls -la\n```\n"+tautologyLine+"\n")
	if hasCommand(closedByEqual, tautologyLine) {
		t.Errorf("an equal-length fence closes the opener; %q after the close is prose", tautologyLine)
	}
}

func TestC2777_003_BashExampleNestedInLongerFenceIsNotAnEvalCommand(t *testing.T) {
	quotedBullet := "- `[code]` `" + tautologyLine + "`\n"
	res := checkEval(t, "````md\n```bash\n"+quotedBullet+"```\n````\n")
	if hasCommand(res, tautologyLine) {
		t.Errorf("a grader example quoted inside a 4-backtick fence became an eval command: %+v", res.Commands)
	}
	if res.Overall == evalqualitycheck.LevelHalt {
		t.Errorf("a quoted fence must not grade the eval: Overall=HALT")
	}
}

const shadowSrc = `//go:build acs

package cycle9999

import (
	"os/exec"
	"testing"
)

const corePkg = "./internal/core"

func TestC9999_LocalShadowsConst(t *testing.T) {
	corePkg := "./internal/evalgate"
	if err := exec.Command("go", "test", corePkg).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestC9999_VarLocalShadowsConst(t *testing.T) {
	var corePkg = "./internal/evalgate"
	if err := exec.Command("go", "test", corePkg).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestC9999_PackageConstStillResolves(t *testing.T) {
	if err := exec.Command("go", "test", corePkg).Run(); err != nil {
		t.Fatal(err)
	}
}
`

func TestC2777_004_LocalShadowingAPackageConstIsNotResolvedToTheConst(t *testing.T) {
	flagged := map[string]bool{}
	for _, f := range lintSource(t, shadowSrc) {
		if f.Class == evalqualitycheck.FlakyClassConcurrency {
			flagged[f.Func] = true
		}
	}
	for _, fn := range []string{"TestC9999_LocalShadowsConst", "TestC9999_VarLocalShadowsConst"} {
		if flagged[fn] {
			t.Errorf("%s: a local named like the package const was read as the const and flagged as the known-slow suite", fn)
		}
	}
	if !flagged["TestC9999_PackageConstStillResolves"] {
		t.Errorf("a use of the package const itself must still resolve to its value and be flagged; findings by func: %v", flagged)
	}
}
