//go:build acs

package cycle2761

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const charDeviceBit = "ModeCharDevice"

var exemptFromTheGuard = map[string]bool{
	"internal/bridge/sandbox_terminal.go": true,
	"internal/events/wake/wake.go":        true,
}

func isGuardedSource(rel string) bool {
	return strings.HasSuffix(rel, ".go") &&
		!strings.HasSuffix(rel, "_test.go") &&
		!strings.HasPrefix(rel, "internal/term/") &&
		!strings.HasPrefix(rel, "acs/") &&
		!exemptFromTheGuard[rel]
}

func charDevicePredicatesOutsideTerm(t *testing.T, mod string) []string {
	t.Helper()
	files, err := acsassert.WalkModule(mod, isGuardedSource)
	if err != nil {
		t.Fatal(err)
	}
	var offenders []string
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(mod, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), charDeviceBit) {
			offenders = append(offenders, rel)
		}
	}
	return offenders
}

func goTest(t *testing.T, pkg string, args ...string) (string, int) {
	t.Helper()
	full := append([]string{"test", "-count=1"}, args...)
	full = append(full, pkg)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", full...)
	return stdout + stderr, code
}

func funcCoverage(t *testing.T, pkg, runRegex string, funcs ...string) {
	t.Helper()
	mod := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	args := []string{"-coverprofile=" + profile}
	if runRegex != "" {
		args = append(args, "-run", runRegex)
	}
	if out, code := goTest(t, pkg, args...); code != 0 {
		t.Fatalf("go test %s exit %d:\n%s", pkg, code, acsassert.OutputTail(out, 20))
	}
	report, _, code, err := acsassert.SubprocessOutputIn(mod, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover exit %d: %v", code, err)
	}
	if len(funcs) == 0 {
		funcs = coveredFuncNames(report)
	}
	for _, fn := range funcs {
		pct, err := acsassert.FuncCoverage(report, fn)
		if err != nil {
			t.Errorf("%v", err)
			continue
		}
		if pct < 100 {
			t.Errorf("%s in %s is at %.1f%% statement coverage, want 100%%", fn, pkg, pct)
		}
	}
}

func coveredFuncNames(report string) []string {
	var names []string
	for _, line := range strings.Split(report, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 3 && fields[0] != "total:" {
			names = append(names, fields[1])
		}
	}
	return names
}

func TestC2761_001_NoModeCharDevicePredicateOutsideTerm(t *testing.T) {
	planted := t.TempDir()
	for rel, body := range map[string]string{
		"internal/x/x.go":           "package x\nvar _ = os.ModeCharDevice\n",
		"internal/x/x_test.go":      "package x\nvar _ = os.ModeCharDevice\n",
		"internal/term/other.go":    "package term\nvar _ = os.ModeCharDevice\n",
		"internal/y/clean.go":       "package y\n",
		"internal/bridge/z.go":      "package bridge\nvar _ = os.ModeCharDevice\n",
		"internal/phases/ship/v.go": "package ship\nvar _ = os.ModeCharDevice\n",
	} {
		path := filepath.Join(planted, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := strings.Join(charDevicePredicatesOutsideTerm(t, planted), ",")
	if want := "internal/bridge/z.go,internal/phases/ship/v.go,internal/x/x.go"; got != want {
		t.Fatalf("the scanner flags %q, want %q", got, want)
	}

	if offenders := charDevicePredicatesOutsideTerm(t, acsassert.GoModuleDir(t)); len(offenders) > 0 {
		t.Errorf("a ModeCharDevice terminal predicate remains outside internal/term: %v", offenders)
	}
}

func testFuncBody(t *testing.T, dir, name string) *ast.BlockStmt {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(acsassert.GoModuleDir(t), filepath.FromSlash(dir), "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == name && fn.Body != nil {
				return fn.Body
			}
		}
	}
	t.Fatalf("%s declares no test %s", dir, name)
	return nil
}

func selectorsIn(body *ast.BlockStmt) map[string]bool {
	seen := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				seen[id.Name+"."+sel.Sel.Name] = true
			}
		}
		return true
	})
	return seen
}

func TestC2761_002_TerminalStandInTestsOpenAPtyNotDevNull(t *testing.T) {
	for _, c := range []struct{ dir, name string }{
		{"internal/cli/agentcmd", "TestAgentRun_InputErrors"},
		{"internal/cli/agentcmd", "TestAgentRun_TerminalStdinWithAnAttachedFileRuns"},
		{"internal/cli/phasecmd", "TestStdinCarriesRequest"},
	} {
		used := selectorsIn(testFuncBody(t, c.dir, c.name))
		if used["os.DevNull"] {
			t.Errorf("%s in %s still stands /dev/null in for a terminal", c.name, c.dir)
		}
		if !used["termtest.OpenPTY"] {
			t.Errorf("%s in %s opens no real pty through termtest.OpenPTY", c.name, c.dir)
		}
	}
}

func TestC2761_003_TheTwoNamedTestsPassOnARealPty(t *testing.T) {
	for _, c := range []struct{ pkg, name string }{
		{"./internal/cli/agentcmd", "TestAgentRun_InputErrors"},
		{"./internal/phases/ship", "TestVerifyManualConfirmCoverfix_ConfirmationFollowsWhatTheOperatorTypes"},
	} {
		out, code := goTest(t, c.pkg, "-v", "-run", "^"+c.name+"$")
		if code != 0 {
			t.Errorf("%s exit %d:\n%s", c.name, code, acsassert.OutputTail(out, 20))
			continue
		}
		if !strings.Contains(out, "--- PASS: "+c.name) {
			t.Errorf("%s did not report a pass:\n%s", c.name, acsassert.OutputTail(out, 20))
		}
		if strings.Contains(out, "--- SKIP") {
			t.Errorf("%s skipped a case instead of running it on a pty:\n%s", c.name, acsassert.OutputTail(out, 20))
		}
	}
}

func TestC2761_004_PrimaryInputIsFullyCovered(t *testing.T) {
	funcCoverage(t, "./internal/cli/agentcmd", "TestAgentRun_.*(Input|Terminal|Stdin|Pty)|TestAgentRun_Refusals", "primaryInput")
}

func TestC2761_005_StdinCarriesRequestIsFullyCovered(t *testing.T) {
	funcCoverage(t, "./internal/cli/phasecmd", "StdinCarries|RequestForCycle|CycleRequest", "stdinCarriesRequest")
}

func TestC2761_006_EveryTermtestFunctionIsFullyCovered(t *testing.T) {
	funcCoverage(t, "./internal/term/termtest", "")
}

func TestC2761_007_EverySplitTestPackageHasItsCoverEntry(t *testing.T) {
	out, code := goTest(t, "./internal/coversplit", "-run", "^TestEverySplitTestPackageHasItsCoverEntry$")
	if code != 0 {
		t.Errorf("a split test package lacks its .cover-split line (termtest tests ./internal/term):\n%s", acsassert.OutputTail(out, 12))
	}
}

func TestC2761_008_TheRepoContractNamesTheTreeReadingGuardTest(t *testing.T) {
	out, code := goTest(t, "./internal/repocontract", "-run", "^TestPackages_HoldEveryTestThatReadsTheWholeTree$")
	if code != 0 {
		t.Errorf("the repo contract refuses a tree-reading test it does not name:\n%s", acsassert.OutputTail(out, 12))
	}
}

func TestC2761_009_TheGuardTestRunsInAPackageTheRepoContractPackHolds(t *testing.T) {
	const guard = "TestNoModeCharDevicePredicateOutsideTerm"
	out, code := goTest(t, "./internal/repocontract", "-v", "-run", "^"+guard+"$")
	if code != 0 || !strings.Contains(out, "--- PASS: "+guard) {
		t.Errorf("the guard test does not pass inside internal/repocontract (exit %d):\n%s", code, acsassert.OutputTail(out, 12))
	}
}
