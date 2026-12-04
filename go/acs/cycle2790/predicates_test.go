//go:build acs

package cycle2790

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/covchanged"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	noTestsMarker        = "no tests to run"
	hostGhRefusedMarker  = "call(s) of the host gh were refused"
	deletedHarnessSymbol = "refuseRealGhLookup"
	gccmdPackage         = "./internal/cli/gccmd"
	gccmdLookupFilter    = `^Test(Gh|ParseOpenPRUpdates|GCRunDevWorktrees|DevWorktree|TestDeps_)`
	hermeticRouteTest    = `^TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand$`
	prRows               = `[{"headRefName":"b1","headRefOid":"oid1","state":"MERGED","updatedAt":"2026-10-01T00:00:00Z"},{"headRefName":"b2","headRefOid":"oid2","state":"CLOSED","updatedAt":"2026-10-02T00:00:00Z"},{"headRefName":"b3","headRefOid":"oid3","state":"OPEN","updatedAt":"2026-10-03T00:00:00Z"}]`
)

type ghCall struct {
	name string
	dir  string
	args []string
}

type lookup struct {
	name string
	run  func(context.Context, sysexec.RunFunc, string) (int, error)
}

func lookups() []lookup {
	return []lookup{
		{"GhOpenPRUpdates", func(ctx context.Context, run sysexec.RunFunc, dir string) (int, error) {
			got, err := gccmd.GhOpenPRUpdates(ctx, run, dir)
			return len(got["b1"]) + len(got["b2"]) + len(got["b3"]), err
		}},
		{"GhPullRequestHeads", func(ctx context.Context, run sysexec.RunFunc, dir string) (int, error) {
			got, err := gccmd.GhPullRequestHeads(ctx, run, dir)
			return len(got), err
		}},
		{"GhMergedPullRequestTips", func(ctx context.Context, run sysexec.RunFunc, dir string) (int, error) {
			got, err := gccmd.GhMergedPullRequestTips(ctx, run, dir)
			return len(got["b1"]), err
		}},
		{"GhClosedPullRequestTips", func(ctx context.Context, run sysexec.RunFunc, dir string) (int, error) {
			got, err := gccmd.GhClosedPullRequestTips(ctx, run, dir)
			return len(got["b2"]), err
		}},
	}
}

func recordingRunner(stdout, stderr string, code int, runErr error) (sysexec.RunFunc, *[]ghCall) {
	var calls []ghCall
	run := func(_ context.Context, name, dir string, args, _ []string, _ io.Reader, out, errw io.Writer) (int, error) {
		calls = append(calls, ghCall{name: name, dir: dir, args: slices.Clone(args)})
		_, _ = io.WriteString(out, stdout)
		_, _ = io.WriteString(errw, stderr)
		return code, runErr
	}
	return run, &calls
}

func TestC2790_001_EachPullRequestLookupGoesThroughTheInjectedRunner(t *testing.T) {
	for _, l := range lookups() {
		t.Run(l.name, func(t *testing.T) {
			run, calls := recordingRunner(prRows, "", 0, nil)
			dir := t.TempDir()
			found, err := l.run(context.Background(), run, dir)
			if err != nil {
				t.Fatalf("%s through a recording runner: %v", l.name, err)
			}
			if len(*calls) != 1 {
				t.Fatalf("%s made %d call(s) through the injected runner, want exactly 1", l.name, len(*calls))
			}
			call := (*calls)[0]
			if call.name != "gh" || call.dir != dir || len(call.args) < 2 || call.args[0] != "pr" || call.args[1] != "list" {
				t.Errorf("%s ran %+v, want gh pr list in %s", l.name, call, dir)
			}
			if found == 0 {
				t.Errorf("%s parsed nothing from the runner's answer", l.name)
			}
		})
	}
}

func TestC2790_002_ARunnerThatExitsNonZeroFailsEachLookupAsAGhThatRan(t *testing.T) {
	for _, l := range lookups() {
		t.Run(l.name, func(t *testing.T) {
			run, calls := recordingRunner("", "auth required", 4, nil)
			_, err := l.run(context.Background(), run, t.TempDir())
			if err == nil {
				t.Fatalf("%s hid a gh that exited 4", l.name)
			}
			if len(*calls) != 1 {
				t.Errorf("%s made %d call(s), want 1", l.name, len(*calls))
			}
			if errors.Is(err, gc.ErrPRLookupUnavailable) {
				t.Errorf("%s calls a gh that ran and failed unavailable: %v", l.name, err)
			}
		})
	}
}

func TestC2790_003_ARunnerThatCannotStartGhMakesEachLookupUnavailable(t *testing.T) {
	cause := errors.New("exec: \"gh\": executable file not found in $PATH")
	for _, l := range lookups() {
		t.Run(l.name, func(t *testing.T) {
			run, calls := recordingRunner("", "", -1, cause)
			_, err := l.run(context.Background(), run, t.TempDir())
			if !errors.Is(err, gc.ErrPRLookupUnavailable) || !errors.Is(err, cause) {
				t.Errorf("%s err = %v, want gc.ErrPRLookupUnavailable wrapping the runner's error", l.name, err)
			}
			if len(*calls) != 1 {
				t.Errorf("%s made %d call(s), want 1", l.name, len(*calls))
			}
		})
	}
}

func TestC2790_004_TheGccmdHarnessDropsTheHostGhLookupRefusalAndRefusesNothing(t *testing.T) {
	dir := filepath.Join(acsassert.GoModuleDir(t), "internal", "cli", "gccmd")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", e.Name(), err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == deletedHarnessSymbol {
				t.Errorf("RED: %s still names %s", e.Name(), deletedHarnessSymbol)
			}
			return true
		})
	}
	stdout, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-run", gccmdLookupFilter, gccmdPackage)
	out := stdout + stderr
	if code != 0 || runErr != nil || strings.Contains(out, noTestsMarker) {
		t.Fatalf("go test %s exit=%d err=%v\n%s", gccmdPackage, code, runErr, acsassert.OutputTail(out, 30))
	}
	if strings.Contains(out, hostGhRefusedMarker) {
		t.Errorf("the gccmd run refused a host gh call:\n%s", acsassert.OutputTail(out, 30))
	}
}

func TestC2790_005_TheHermeticRouteTestStillPasses(t *testing.T) {
	stdout, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-v", "-run", hermeticRouteTest, gccmdPackage)
	out := stdout + stderr
	if code != 0 || runErr != nil || strings.Contains(out, noTestsMarker) {
		t.Fatalf("go test -run %s exit=%d err=%v\n%s", hermeticRouteTest, code, runErr, acsassert.OutputTail(out, 30))
	}
	if !strings.Contains("\n"+out, "\n--- PASS: TestTestDeps_TheGCRoutesRefuseTheHostGhAndRunEveryOtherCommand") {
		t.Errorf("the route test did not report PASS:\n%s", acsassert.OutputTail(out, 30))
	}
}

func TestC2790_006_ChangedGccmdFunctionsAreFullyCovered(t *testing.T) {
	dir := acsassert.GoModuleDir(t)
	profile := filepath.Join(t.TempDir(), "cover.out")
	stdout, stderr, code, runErr := acsassert.SubprocessOutputIn(dir, "go", "test", "-count=1", "-tags", "integration", "-coverprofile="+profile, gccmdPackage)
	if code != 0 || runErr != nil {
		t.Fatalf("go test %s exit=%d err=%v\n%s", gccmdPackage, code, runErr, acsassert.OutputTail(stdout+stderr, 30))
	}
	packages, err := covchanged.ParsePackageSet([]byte("internal/cli/gccmd"))
	if err != nil {
		t.Fatalf("package set: %v", err)
	}
	ws := covchanged.Workspace{ModuleDir: dir, Run: sysexec.DefaultRunner}
	verdict, err := ws.Check(context.Background(), covchanged.Options{Base: "origin/main", Profile: profile, Tags: covchanged.DefaultTags, Packages: packages})
	if err != nil {
		t.Fatalf("covchanged: %v", err)
	}
	if verdict.Changed == 0 {
		t.Fatalf("RED: no function of internal/cli/gccmd changed against origin/main")
	}
	if !verdict.Clean() {
		t.Errorf("changed functions below 100%% coverage:\n%s", strings.Join(verdict.Problems(), "\n"))
	}
}

func TestC2790_007_TheProductionOptionsStillReadTheLookupsThroughTheRealRunner(t *testing.T) {
	stdout, stderr, code, runErr := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "test", "-count=1", "-run", `^TestDevWorktreeGCOptions_The`, "./cmd/evolve")
	out := stdout + stderr
	if code != 0 || runErr != nil || strings.Contains(out, noTestsMarker) {
		t.Fatalf("go test ./cmd/evolve exit=%d err=%v\n%s", code, runErr, acsassert.OutputTail(out, 30))
	}
}
