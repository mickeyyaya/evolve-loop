//go:build acs

package cycle2817

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/incidentkb"
	"github.com/mickeyyaya/evolve-loop/go/internal/stelint"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	kbPackage  = "./internal/incidentkb"
	cliPackage = "./cmd/evolve"
	packageDoc = "docs/architecture/packages/internal-incidentkb.md"
	logicFile  = "retro_action.go"
)

func TestC2817_001_ACauseWithOnlyAdministrativeActionsFails(t *testing.T) {
	names := []string{"TestCheck_ACauseWithOnlyAdministrativeActionsFails"}
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v", "-run", pattern, kbPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s: exit %d, %v\n%s", kbPackage, pattern, code, err, acsassert.OutputTail(out+errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, kbPackage, acsassert.OutputTail(out, 20))
		}
	}
}

func TestC2817_002_AnEngineerActionNamesAGuardThatExists(t *testing.T) {
	names := []string{"TestCheck_AnEngineerActionNamesAGuardThatExists"}
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v", "-run", pattern, kbPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s: exit %d, %v\n%s", kbPackage, pattern, code, err, acsassert.OutputTail(out+errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, kbPackage, acsassert.OutputTail(out, 20))
		}
	}
}

func TestC2817_003_AnAdministrativeActionNeedsAnExpiryAndAPair(t *testing.T) {
	names := []string{"TestCheck_AnAdministrativeActionNeedsAnExpiryAndAPair"}
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v", "-run", pattern, kbPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s: exit %d, %v\n%s", kbPackage, pattern, code, err, acsassert.OutputTail(out+errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, kbPackage, acsassert.OutputTail(out, 20))
		}
	}
}

func TestC2817_004_NoFixedRecordHasAnEmptyActionList(t *testing.T) {
	root := acsassert.RepoRoot(t)
	dir := incidentkb.Dir(root)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, e := range entries {
		if e.IsDir() || !incidentkb.IsRecordFile(e.Name()) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if incidentkb.IsLegacy(e.Name(), raw) || strings.Contains(string(raw), "schema: "+incidentkb.RetroSchema) {
			continue
		}
		rec, err := incidentkb.Parse(raw)
		if err != nil {
			t.Errorf("%s: %v", e.Name(), err)
			continue
		}
		checked++
		if rec.Status == "fixed" && len(rec.Actions) == 0 {
			t.Errorf("%s has status fixed and actions: []", e.Name())
		}
	}
	if checked == 0 {
		t.Fatalf("no record found under %s", dir)
	}
}

func TestC2817_005_TheChangedFunctionsAreFullyCovered(t *testing.T) {
	dir := filepath.Join(acsassert.RepoRoot(t), "go")
	profile := filepath.Join(t.TempDir(), "kb.cover")
	out, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-coverprofile="+profile, kbPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test with coverage: exit %d, %v\n%s", code, err, acsassert.OutputTail(out+errOut, 30))
	}
	funcs, errOut, code, err := acsassert.SubprocessOutputIn(dir, "go", "tool", "cover", "-func="+profile)
	if err != nil || code != 0 {
		t.Fatalf("go tool cover: exit %d, %v\n%s", code, err, errOut)
	}
	listed := 0
	for _, line := range strings.Split(funcs, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.Contains(fields[0], "/"+logicFile+":") {
			continue
		}
		listed++
		pct, perr := strconv.ParseFloat(strings.TrimSuffix(fields[len(fields)-1], "%"), 64)
		if perr != nil || pct < 100 {
			t.Errorf("%s coverage = %q, want 100.0%%", line, fields[len(fields)-1])
		}
	}
	if listed == 0 {
		t.Errorf("%s lists no function of %s: the action-strength logic must live in that file", kbPackage, logicFile)
	}
	for _, fn := range []string{"checkRetroActions", "checkRecordWith"} {
		if pct, err := acsassert.FuncCoverage(funcs, fn); err != nil || pct < 100 {
			t.Errorf("%s coverage = %.1f%%, %v, want 100%%", fn, pct, err)
		}
	}
}

func TestC2817_006_EvolveIssueCheckReachesTheRuleAndTheDocNamesD33(t *testing.T) {
	names := []string{"TestRunIssue_CheckRefusesARetroCauseWithOnlyAWeakAction", "TestRunIssue_CheckResolvesTheGuardOfAnEngineerAction"}
	pattern := "^(" + strings.Join(names, "|") + ")$"
	out, errOut, code, err := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", "test", "-count=1", "-v", "-run", pattern, cliPackage)
	if err != nil || code != 0 {
		t.Fatalf("go test %s -run %s: exit %d, %v\n%s", cliPackage, pattern, code, err, acsassert.OutputTail(out+errOut, 40))
	}
	for _, name := range names {
		if !strings.Contains(out, "--- PASS: "+name+" ") {
			t.Errorf("%s did not run and pass in %s\n%s", name, cliPackage, acsassert.OutputTail(out, 20))
		}
	}

	root := acsassert.RepoRoot(t)
	doc := filepath.Join(root, packageDoc)
	for _, want := range []string{"D33", "weak-cause", "no-guard", "unbounded-weak-action"} {
		if !acsassert.FileContains(t, doc, want) {
			t.Errorf("%s does not name %s", packageDoc, want)
		}
	}
	words, err := stelint.LoadStandard(root)
	if err != nil {
		t.Fatal(err)
	}
	findings, err := stelint.LintFile(doc, stelint.Options{Words: words})
	if err != nil || len(findings) != 0 {
		t.Errorf("ste-lint of %s = %d findings, %v: %+v", packageDoc, len(findings), err, findings)
	}
}
