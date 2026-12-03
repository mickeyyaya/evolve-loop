//go:build acs

package cycle2751

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	faketmuxPkg      = "./internal/faketmux"
	faketmuxTestFile = "internal/faketmux/faketmux_test.go"
	minTopLevelTests = 18
	loadRuns         = "20"
	minSpinners      = 32
)

var fixedTimeWaits = map[string]bool{"Sleep": true, "After": true, "Tick": true, "AfterFunc": true}

func fixedWaitCalls(t *testing.T, path string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	var found []string
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if ok && pkg.Name == "time" && fixedTimeWaits[sel.Sel.Name] {
			found = append(found, fset.Position(call.Pos()).String()+" time."+sel.Sel.Name)
		}
		return true
	})
	return found
}

func topLevelTests(t *testing.T, path string) int {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	count := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Test") {
			count++
		}
	}
	return count
}

func spinLoad(spinners int) (stop func()) {
	previous := runtime.GOMAXPROCS(spinners)
	var done atomic.Bool
	var group sync.WaitGroup
	for range spinners {
		group.Add(1)
		go func() {
			defer group.Done()
			for !done.Load() {
			}
		}()
	}
	return func() {
		done.Store(true)
		group.Wait()
		runtime.GOMAXPROCS(previous)
	}
}

func TestC2751_001_NoFixedTimeWaitDecidesAnOutcomeInFaketmuxTests(t *testing.T) {
	path := filepath.Join(acsassert.GoModuleDir(t), faketmuxTestFile)
	if calls := fixedWaitCalls(t, path); len(calls) > 0 {
		t.Errorf("fixed time waits remain in faketmux_test.go: %s", strings.Join(calls, "; "))
	}
	if got := topLevelTests(t, path); got < minTopLevelTests {
		t.Errorf("faketmux_test.go has %d top-level tests, want at least %d: a test was deleted instead of made deterministic", got, minTopLevelTests)
	}
}

func TestC2751_002_TheFaketmuxPackagePasses20Of20UnderLoadAbove30(t *testing.T) {
	modDir := acsassert.GoModuleDir(t)
	if _, _, code, err := acsassert.SubprocessOutputIn(modDir, "go", "test", "-count=1", "-run", "^$", faketmuxPkg); code != 0 {
		t.Fatalf("faketmux package does not build: %v", err)
	}
	spinners := max(minSpinners, 3*runtime.NumCPU())
	stop := spinLoad(spinners)
	defer stop()
	out, _, code, err := acsassert.SubprocessOutputIn(modDir, "go", "test", "-count="+loadRuns, faketmuxPkg)
	stop()
	if code != 0 {
		t.Errorf("faketmux did not pass %s/%s under %d spinners (exit %d, %v):\n%s", loadRuns, loadRuns, spinners, code, err, acsassert.OutputTail(out, 25))
	}
}
