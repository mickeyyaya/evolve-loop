package main

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

const cycleRunReaperHelper = "noopCycleRunReapers"

func noopCycleRunReapers(t *testing.T) {
	t.Helper()
	prev := gccmd.InjectedReapers
	t.Cleanup(func() { gccmd.InjectedReapers = prev })
	gccmd.InjectedReapers = &gccmd.Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{} },
		Sockets:  func(context.Context) swarm.OrphanSocketReport { return swarm.OrphanSocketReport{} },
	}
}

func runCycleRunStderrVar(call *ast.CallExpr) (string, bool) {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != "runCycleRun" || len(call.Args) != 3 {
		return "", false
	}
	switch a := call.Args[2].(type) {
	case *ast.UnaryExpr:
		if x, ok := a.X.(*ast.Ident); ok && a.Op == token.AND {
			return x.Name, true
		}
	case *ast.Ident:
		return a.Name, true
	}
	return "", false
}

func isStringCallOn(e ast.Expr, name string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "String" {
		return false
	}
	x, ok := sel.X.(*ast.Ident)
	return ok && x.Name == name
}

type cycleRunStderrTest struct {
	name          string
	comparesExact bool
	injectsReaper bool
}

func cycleRunStderrTests(file *ast.File) []cycleRunStderrTest {
	var out []cycleRunStderrTest
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}
		var stderrVars []string
		injects := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if v, ok := runCycleRunStderrVar(call); ok {
				stderrVars = append(stderrVars, v)
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == cycleRunReaperHelper {
				injects = true
			}
			return true
		})
		if len(stderrVars) == 0 {
			continue
		}
		exact := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			bin, ok := n.(*ast.BinaryExpr)
			if !ok || (bin.Op != token.EQL && bin.Op != token.NEQ) {
				return true
			}
			for _, v := range stderrVars {
				if isStringCallOn(bin.X, v) || isStringCallOn(bin.Y, v) {
					exact = true
				}
			}
			return true
		})
		out = append(out, cycleRunStderrTest{name: fn.Name.Name, comparesExact: exact, injectsReaper: injects})
	}
	return out
}

func parseGoSource(t *testing.T, src string) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "fixture_test.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func TestCycleRunReapers_NoopHelperSilencesTheOrphanGCAndRestoresTheSeam(t *testing.T) {
	killing := &gccmd.Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{Killed: []string{"s1"}} },
		Sockets: func(context.Context) swarm.OrphanSocketReport {
			return swarm.OrphanSocketReport{Killed: []string{"sock1"}}
		},
	}
	prev := gccmd.InjectedReapers
	t.Cleanup(func() { gccmd.InjectedReapers = prev })
	gccmd.InjectedReapers = killing
	var inside bytes.Buffer
	t.Run("inner", func(t *testing.T) {
		noopCycleRunReapers(t)
		gcOrphanSessions("cycle-start", &inside)
	})
	if inside.Len() != 0 {
		t.Errorf("orphan GC wrote %q under the no-op reapers, want nothing", inside.String())
	}
	if gccmd.InjectedReapers != killing {
		t.Errorf("the helper did not restore the injected reapers it replaced")
	}
	var after bytes.Buffer
	gcOrphanSessions("cycle-start", &after)
	if !strings.Contains(after.String(), "orphan-socket GC") || !strings.Contains(after.String(), "orphan-session GC") {
		t.Errorf("restored killing reapers wrote %q, want both GC lines", after.String())
	}
}

func TestCycleRunReapers_DetectorFlagsAnExactStderrTestWithoutTheHelperAndSparesTheRest(t *testing.T) {
	t.Parallel()
	file := parseGoSource(t, `package main

func TestExactWithoutHelper(t *testing.T) {
	var stderr bytes.Buffer
	runCycleRun(nil, nil, &stderr)
	if stderr.String() != "x\n" {
		t.Fatal()
	}
}

func TestExactWithHelper(t *testing.T) {
	noopCycleRunReapers(t)
	var errb bytes.Buffer
	runCycleRun(nil, nil, &errb)
	if rc != 1 || "x\n" == errb.String() {
		t.Fatal()
	}
}

func TestContainsOnly(t *testing.T) {
	var stderr bytes.Buffer
	runCycleRun(nil, nil, &stderr)
	if !strings.Contains(stderr.String(), "x") {
		t.Fatal()
	}
}

func TestNoRun(t *testing.T) {
	var stderr bytes.Buffer
	if stderr.String() != "x" {
		t.Fatal()
	}
}
`)
	got := map[string]cycleRunStderrTest{}
	for _, c := range cycleRunStderrTests(file) {
		got[c.name] = c
	}
	if c := got["TestExactWithoutHelper"]; !c.comparesExact || c.injectsReaper {
		t.Errorf("TestExactWithoutHelper = %+v, want exact and no helper", c)
	}
	if c := got["TestExactWithHelper"]; !c.comparesExact || !c.injectsReaper {
		t.Errorf("TestExactWithHelper = %+v, want exact and the helper", c)
	}
	if c := got["TestContainsOnly"]; c.comparesExact {
		t.Errorf("TestContainsOnly = %+v, want no exact comparison", c)
	}
	if _, ok := got["TestNoRun"]; ok {
		t.Errorf("TestNoRun never calls runCycleRun and must not be listed")
	}
}

func TestCycleRunReapers_EachExactStderrTestInjectsTheNoopReapersThroughTheHelper(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob("*_test.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no test files found: %v", err)
	}
	var exact, missing []string
	for _, f := range files {
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cycleRunStderrTests(file) {
			if !c.comparesExact {
				continue
			}
			exact = append(exact, c.name)
			if !c.injectsReaper {
				missing = append(missing, f+": "+c.name)
			}
		}
	}
	for _, known := range []string{
		"TestRunCycleRun_AnEnforceFleetLaneWithNoPoolRefusesAtStartupWithTheWholeTextAndShipsNothing",
		"TestRunCycleRun_AnEnforceFleetLaneWithNoPoolStopsAtStartup",
	} {
		if !slices.Contains(exact, known) {
			t.Errorf("the structure scan did not list %s among the exact-stderr runCycleRun tests %v", known, exact)
		}
	}
	if len(missing) != 0 {
		t.Errorf("exact-stderr runCycleRun tests that do not call %s: %v", cycleRunReaperHelper, missing)
	}
}
