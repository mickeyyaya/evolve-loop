//go:build acs

package cycle2880

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/apicover"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	zeroShipCode   = "CodeLoopZeroShipHalt"
	loopHaltCode   = "CodeLoopHalt"
	substituteCode = "CodeLoopSystemFailureHalt"
)

var cmdEvolveEntry = "./" + filepath.ToSlash(filepath.Join("cmd", "evolve"))

var registrationLine = regexp.MustCompile(`RegisterCode\(|signalcenter\.Code\s*=`)

func cmdEvolveDir(t *testing.T) string {
	t.Helper()
	return filepath.Join(acsassert.RepoRoot(t), "go", "cmd", "evolve")
}

func goFiles(t *testing.T, dir string, wantTests bool) []string {
	t.Helper()
	var out []string
	for _, name := range acsassert.DirEntryNames(t, dir) {
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") != wantTests {
			continue
		}
		out = append(out, filepath.Join(dir, name))
	}
	return out
}

func unconstrained(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return !strings.Contains(string(data), "\n//go:build ") && !strings.HasPrefix(string(data), "//go:build ")
}

func identsOf(n ast.Node) map[string]bool {
	set := map[string]bool{}
	ast.Inspect(n, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok {
			set[id.Name] = true
		}
		return true
	})
	return set
}

func testsReaching(t *testing.T, ident string) []string {
	t.Helper()
	fset := token.NewFileSet()
	decls := map[string][]map[string]bool{}
	var entries []string
	for _, path := range goFiles(t, cmdEvolveDir(t), true) {
		if !unconstrained(path) {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				decls[x.Name.Name] = append(decls[x.Name.Name], identsOf(x))
				if x.Recv == nil && strings.HasPrefix(x.Name.Name, "Test") {
					entries = append(entries, x.Name.Name)
				}
			case *ast.GenDecl:
				for _, s := range x.Specs {
					switch sp := s.(type) {
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							decls[n.Name] = append(decls[n.Name], identsOf(sp))
						}
					case *ast.TypeSpec:
						decls[sp.Name.Name] = append(decls[sp.Name.Name], identsOf(sp))
					}
				}
			}
		}
	}
	var reaching []string
	for _, entry := range entries {
		seen := map[string]bool{entry: true}
		queue := []string{entry}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, set := range decls[cur] {
				if set[ident] {
					reaching = append(reaching, entry)
					queue = nil
					break
				}
				for name := range set {
					if _, isDecl := decls[name]; isDecl && !seen[name] {
						seen[name] = true
						queue = append(queue, name)
					}
				}
			}
		}
	}
	sort.Strings(reaching)
	return reaching
}

func runCmdEvolveTests(t *testing.T, names []string, overlay string) (string, int) {
	t.Helper()
	args := []string{"test", "-count=1", "-run", "^(" + strings.Join(names, "|") + ")$"}
	if overlay != "" {
		args = append(args, "-overlay", overlay)
	}
	args = append(args, cmdEvolveEntry)
	stdout, stderr, code, _ := acsassert.SubprocessOutputIn(filepath.Join(acsassert.RepoRoot(t), "go"), "go", args...)
	return stdout + stderr, code
}

func mutationOverlay(t *testing.T, ident string) string {
	t.Helper()
	word := regexp.MustCompile(`\b` + ident + `\b`)
	replace := map[string]string{}
	for _, path := range goFiles(t, cmdEvolveDir(t), false) {
		data, err := os.ReadFile(path)
		if err != nil || !word.Match(data) {
			continue
		}
		lines := strings.Split(string(data), "\n")
		touched := false
		for i, line := range lines {
			if registrationLine.MatchString(line) || !word.MatchString(line) {
				continue
			}
			lines[i] = word.ReplaceAllString(line, substituteCode)
			touched = true
		}
		if !touched {
			continue
		}
		mutated := filepath.Join(t.TempDir(), filepath.Base(path))
		if err := os.WriteFile(mutated, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
		replace[path] = mutated
	}
	if len(replace) == 0 {
		t.Fatalf("no production emission site of %s in cmd/evolve to mutate", ident)
	}
	body, err := json.Marshal(map[string]map[string]string{"Replace": replace})
	if err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(t.TempDir(), "overlay.json")
	if err := os.WriteFile(overlay, body, 0o644); err != nil {
		t.Fatal(err)
	}
	return overlay
}

var (
	cleanOnce   sync.Once
	cleanOutput string
	cleanCode   int
)

func cleanRunOfBothCodes(t *testing.T) (string, int) {
	cleanOnce.Do(func() {
		union := map[string]bool{}
		for _, ident := range []string{zeroShipCode, loopHaltCode} {
			for _, name := range testsReaching(t, ident) {
				union[name] = true
			}
		}
		var names []string
		for name := range union {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) == 0 {
			cleanOutput, cleanCode = "no test reaches either halt code", 1
			return
		}
		cleanOutput, cleanCode = runCmdEvolveTests(t, names, "")
	})
	return cleanOutput, cleanCode
}

func assertEmissionIsAsserted(t *testing.T, ident string) {
	t.Helper()
	names := testsReaching(t, ident)
	if len(names) == 0 {
		t.Fatalf("RED: no cmd/evolve test names %s, so no test asserts its emission", ident)
	}
	if out, code := cleanRunOfBothCodes(t); code != 0 {
		t.Fatalf("tests naming the halt codes must pass on the unmutated tree (exit %d):\n%s", code, acsassert.OutputTail(out, 30))
	}
	out, code := runCmdEvolveTests(t, names, mutationOverlay(t, ident))
	if code == 0 {
		t.Errorf("RED: emitting %s instead of %s leaves %v green, so none asserts the emission", substituteCode, ident, names)
	}
	if strings.Contains(out, "[build failed]") || !strings.Contains(out, "--- FAIL") {
		t.Errorf("the mutant must fail by an assertion, not a build error:\n%s", acsassert.OutputTail(out, 30))
	}
}

func TestC2880_001_EnforcedApicoverNamesEveryCmdEvolveConstant(t *testing.T) {
	dir := cmdEvolveDir(t)
	syms, err := apicover.Enumerate(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, s := range syms {
		if s.Kind == apicover.KindConst {
			found[s.Name] = true
		}
	}
	for _, ident := range []string{zeroShipCode, loopHaltCode} {
		if !found[ident] {
			t.Fatalf("%s is no longer an exported constant of cmd/evolve; the predicate must follow it", ident)
		}
	}
	named, err := apicover.NamesReferencedInTests(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	rep := apicover.Classify(syms, named, nil)
	for _, s := range rep.Uncovered {
		t.Errorf("RED: exported %s %s (%s) is named by no cmd/evolve test", s.Kind, s.Name, s.File)
	}
}

func TestC2880_002_ZeroShipHaltCodeEmissionIsAssertedByATest(t *testing.T) {
	assertEmissionIsAsserted(t, zeroShipCode)
}

func TestC2880_003_LoopHaltCodeEmissionIsAssertedByATest(t *testing.T) {
	assertEmissionIsAsserted(t, loopHaltCode)
}

// acs-predicate: config-check
func TestC2880_004_CmdEvolveIsEnrolledInTheApicoverGate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(acsassert.RepoRoot(t), "go", ".apicover-enforce"))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == cmdEvolveEntry {
			count++
		}
	}
	if count != 1 {
		t.Errorf("RED: go/.apicover-enforce lists %s %d times, want exactly once", cmdEvolveEntry, count)
	}
}
