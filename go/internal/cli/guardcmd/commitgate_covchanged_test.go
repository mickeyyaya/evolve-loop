package guardcmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/commitgate"
	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const coverSource = "package p\n\nfunc F(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n"

const taggedSource = "//go:build integration\n\npackage p\n\nfunc G(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n"

const coverGap = "mode: set\nexample.com/m/p/a.go:3.19,4.11 1 1\nexample.com/m/p/a.go:4.11,6.3 1 0\nexample.com/m/p/a.go:7.2,7.10 1 1\n"

const coverFull = "mode: set\nexample.com/m/p/a.go:3.19,4.11 1 1\nexample.com/m/p/a.go:4.11,6.3 1 1\nexample.com/m/p/a.go:7.2,7.10 1 1\n"

func changedModule(t *testing.T) string {
	t.Helper()
	repo := gittest.Fixture(t)
	repo.Write("go.mod", "module example.com/m\n\ngo 1.23\n")
	repo.Write("p/a.go", "package p\n")
	repo.Write("q/b.go", "package q\n")
	repo.Write("p/i.go", "package p\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-qm", "base")
	repo.Write("p/a.go", coverSource)
	return repo.Dir
}

func writeProfile(t *testing.T, dir, text string) string {
	t.Helper()
	path := filepath.Join(dir, "profile.txt")
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func scopeOf(dir, profile string, pkgs ...string) commitgate.CoverScope {
	return commitgate.CoverScope{ModuleDir: dir, Base: "HEAD", Profile: profile, Packages: pkgs, Tags: covchanged.DefaultTags}
}

func TestCoverChangedStep_JudgesTheChangeAgainstTheBaseOfTheScope(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	repo := gittest.At(t, dir)
	repo.Git("add", "-A")
	repo.Git("commit", "-qm", "change")
	profile := writeProfile(t, dir, coverGap)
	atHead, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, profile, "./p"))
	if err != nil || len(atHead) != 0 {
		t.Fatalf("base HEAD: problems = %v, err = %v; want none, the change is committed", atHead, err)
	}
	scope := scopeOf(dir, profile, "./p")
	scope.Base = "HEAD~1"
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scope)
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "p.F") {
		t.Fatalf("base HEAD~1: problems = %v, err = %v; want one refusal naming p.F", problems, err)
	}
}

func TestCoverChangedStep_NamesAChangedFunctionBelowFullCoverage(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, writeProfile(t, dir, coverGap), "./p"))
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "p.F") {
		t.Fatalf("problems = %v, err = %v; want one refusal naming p.F", problems, err)
	}
}

func TestCoverChangedStep_AFullyCoveredChangeHasNoProblem(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, writeProfile(t, dir, coverFull), "./p"))
	if err != nil || len(problems) != 0 {
		t.Fatalf("problems = %v, err = %v; want none", problems, err)
	}
}

func TestCoverChangedStep_AMissingProfileIsAFaultNotAProblem(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, filepath.Join(dir, "absent.txt"), "./p"))
	if err == nil || len(problems) != 0 {
		t.Fatalf("problems = %v, err = %v; want a fault and no problem", problems, err)
	}
}

func TestCoverChangedStep_AChangeOutsideTheMeasuredPackagesIsNotJudged(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	if err := os.WriteFile(filepath.Join(dir, "q", "b.go"), []byte(strings.Replace(coverSource, "package p", "package q", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, writeProfile(t, dir, coverFull), "./p"))
	if err != nil || len(problems) != 0 {
		t.Fatalf("problems = %v, err = %v; want q.F outside the measured packages left unjudged", problems, err)
	}
}

func TestRunCommitGate_AStagedFunctionBelowFullCoverageRefusesTheCommitAndNamesIt(t *testing.T) {
	repo := gittest.Fixture(t)
	repo.Write("go.mod", "module example.com/m\n\ngo 1.23\n")
	repo.Write("p/a.go", "package p\n")
	repo.Git("add", "-A")
	repo.Git("commit", "-qm", "base")
	repo.Write("p/a.go", coverSource)
	repo.Write("p/a_test.go", "package p\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) {\n\tif F(0) != 0 {\n\t\tt.Fatal(\"F\")\n\t}\n}\n")
	repo.Git("add", "-A")
	t.Setenv("CG_ATTEST_DIR", t.TempDir())
	var out, errb bytes.Buffer

	rc := RunCommitGate([]string{"run", "--project-root", repo.Dir, "--reviewers", "code-simplifier,code-reviewer", "--no-install"}, nil, &out, &errb)

	if rc != commitgate.ExitFail || !strings.Contains(errb.String(), "p.F") || out.Len() != 0 {
		t.Fatalf("rc %d stdout %q stderr %q: want ExitFail, p.F named and no attested tree", rc, out.String(), errb.String())
	}
}

func TestCoverChangedStep_JudgesAChangeBehindTheTagsOfTheTestRun(t *testing.T) {
	t.Parallel()
	dir := changedModule(t)
	if err := os.WriteFile(filepath.Join(dir, "p", "i.go"), []byte(taggedSource), 0o644); err != nil {
		t.Fatal(err)
	}
	problems, err := coverChangedStep(sysexec.DefaultRunner)(context.Background(), scopeOf(dir, writeProfile(t, dir, coverFull), "./p"))
	if err != nil || len(problems) != 1 || !strings.Contains(problems[0], "p.G") {
		t.Fatalf("problems = %v, err = %v; want one refusal naming the tagged p.G", problems, err)
	}
}
