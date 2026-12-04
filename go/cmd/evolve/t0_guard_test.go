package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

var t0Codes = map[string]struct {
	value  string
	module signalcenter.Module
}{
	"CodeShipWindowAcquired": {"SHIP_WINDOW_ACQUIRED", signalcenter.ModuleShip},
	"CodeShipWindowReleased": {"SHIP_WINDOW_RELEASED", signalcenter.ModuleShip},
	"CodeShipLandStarted":    {"SHIP_LAND_STARTED", signalcenter.ModuleShip},
}

var baseOfCallers = map[string]bool{"cmd/evolve/cmd_wave_latency.go": true, "cmd/evolve/cmd_stage.go": true}

const lanetimeDir = "internal/lanetime/"

func t0AllowedPositions(f *ast.File) map[token.Pos]bool {
	allowed := map[token.Pos]bool{}
	mark := func(e ast.Expr) {
		if sel, ok := e.(*ast.SelectorExpr); ok {
			allowed[sel.Sel.Pos()] = true
			return
		}
		allowed[e.Pos()] = true
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ValueSpec:
			for _, name := range x.Names {
				allowed[name.Pos()] = true
			}
		case *ast.CallExpr:
			if t0Callee(x.Fun) == "RegisterCode" {
				for _, arg := range x.Args {
					mark(arg)
				}
			}
		case *ast.CompositeLit:
			if t0Callee(x.Type) == "Event" {
				for _, elt := range x.Elts {
					if kv, ok := elt.(*ast.KeyValueExpr); ok && identName(kv.Key) == "Code" {
						mark(kv.Value)
					}
				}
			}
		}
		return true
	})
	return allowed
}

func t0Callee(e ast.Expr) string {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		return sel.Sel.Name
	}
	return identName(e)
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func constStringLiterals(f *ast.File) map[token.Pos]bool {
	inConst := map[token.Pos]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if gen, ok := n.(*ast.GenDecl); ok && gen.Tok == token.CONST {
			ast.Inspect(gen, func(m ast.Node) bool {
				if lit, ok := m.(*ast.BasicLit); ok {
					inConst[lit.Pos()] = true
				}
				return true
			})
		}
		return true
	})
	return inConst
}

func t0Violations(fset *token.FileSet, f *ast.File, rel string) []string {
	var out []string
	report := func(pos token.Pos, format string, args ...any) {
		out = append(out, fmt.Sprintf("%s:%d: %s", rel, fset.Position(pos).Line, fmt.Sprintf(format, args...)))
	}
	allowed, inConst := t0AllowedPositions(f), constStringLiterals(f)
	inLanetime := strings.HasPrefix(rel, lanetimeDir)
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if _, t0 := t0Codes[x.Name]; t0 && !allowed[x.Pos()] && !inLanetime {
				report(x.Pos(), "T0 code constant %s outside its const line, RegisterCode call and Event.Code value", x.Name)
			}
		case *ast.BasicLit:
			if v, err := strconv.Unquote(x.Value); err == nil && x.Kind == token.STRING && isT0Value(v) && !inConst[x.Pos()] {
				report(x.Pos(), "T0 code string %q outside a const line", v)
			}
		case *ast.SelectorExpr:
			if identName(x.X) == "lanetime" && x.Sel.Name == "BaseOf" && !baseOfCallers[rel] {
				report(x.Pos(), "lanetime.BaseOf called outside the report and the stage-flip evidence reader")
			}
		}
		return true
	})
	return out
}

func isT0Value(v string) bool {
	for _, c := range t0Codes {
		if c.value == v {
			return true
		}
	}
	return false
}

func parseFixture(t *testing.T, name string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("testdata", "t0guard", name), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	return fset, f
}

func TestT0Guard_NoStepDecisionReadsAT0SignalOrBaseOf(t *testing.T) {
	t.Parallel()
	var violations []string
	checked := 0
	for _, source := range sharedModuleFiles(t) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, source.Path, source.Src, 0)
		if err != nil {
			t.Fatal(err)
		}
		violations = append(violations, t0Violations(fset, f, source.Rel)...)
		checked++
	}
	if checked < 500 {
		t.Fatalf("the guard parsed %d source files, want at least 500: the walk did not reach the tree", checked)
	}
	if len(violations) != 0 {
		t.Errorf("T0 shadow guard: %d violation(s):\n%s", len(violations), strings.Join(violations, "\n"))
	}
}

func TestT0Guard_ProbeAReaderThatComparesTheCodeConstantIsReported(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		rel  string
		want int
	}{
		"cliroute/reader.go":      {"internal/cliroute/reader.go", 1},
		"cliroute/literal.go":     {"internal/cliroute/literal.go", 1},
		"cliroute/readerconst.go": {"internal/cliroute/readerconst.go", 1},
		"cliroute/baseof.go":      {"internal/cliroute/baseof.go", 1},
		"ship/allowed.go":         {"internal/phases/ship/allowed.go", 0},
	} {
		t.Run(name, func(t *testing.T) {
			fset, f := parseFixture(t, name)

			got := t0Violations(fset, f, tc.rel)

			if len(got) != tc.want {
				t.Errorf("%s gave %d violation(s) %v, want %d", name, len(got), got, tc.want)
			}
		})
	}
}

func TestT0Guard_BaseOfIsAllowedInTheReportAndTheStageFlipReader(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{"cmd/evolve/cmd_wave_latency.go", "cmd/evolve/cmd_stage.go"} {
		fset, f := parseFixture(t, "cliroute/baseof.go")

		if got := t0Violations(fset, f, rel); len(got) != 0 {
			t.Errorf("%s reported %v, want its BaseOf call allowed", rel, got)
		}
	}
}

func lanetimeCodeConstants(t *testing.T, dir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		collectCodeConstants(f, out)
	}
	return out
}

func collectCodeConstants(f *ast.File, out map[string]string) {
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		if len(spec.Values) != len(spec.Names) {
			return true
		}
		for i, name := range spec.Names {
			lit, isLit := spec.Values[i].(*ast.BasicLit)
			if strings.HasPrefix(name.Name, "Code") && isLit && lit.Kind == token.STRING {
				v, _ := strconv.Unquote(lit.Value)
				out[name.Name] = v
			}
		}
		return true
	})
}

func unregisteredCodes(consts map[string]string) []string {
	var bad []string
	for name, value := range consts {
		if _, ok := signalcenter.IsRegistered(signalcenter.Code(value)); !ok {
			bad = append(bad, name+"="+value)
		}
	}
	return bad
}

func TestT0Guard_EachCodeStringOfLanetimeIsARegisteredCode(t *testing.T) {
	t.Parallel()
	consts := lanetimeCodeConstants(t, filepath.Join("..", "..", "internal", "lanetime"))

	if bad := unregisteredCodes(consts); len(bad) != 0 {
		t.Errorf("lanetime code constants that no module registers: %v", bad)
	}
	for name, want := range t0Codes {
		if got := consts[name]; got != want.value {
			t.Errorf("lanetime %s = %q, want %q", name, got, want.value)
		}
		if module, ok := signalcenter.IsRegistered(signalcenter.Code(want.value)); !ok || module != want.module {
			t.Errorf("%s is registered to %q (registered %v), want module %q", want.value, module, ok, want.module)
		}
	}
}

var lanetimeValueCopies = map[string]string{
	"holderShip":     shipwindow.HolderShip,
	"holderRecovery": shipwindow.HolderRecovery,
	"outcomeGranted": shipwindow.OutcomeAcquired,
}

func lanetimeValueMismatches(t *testing.T, dir string) []string {
	t.Helper()
	got := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		collectStringConstants(f, got)
	}
	var bad []string
	for name, want := range lanetimeValueCopies {
		if got[name] != want {
			bad = append(bad, fmt.Sprintf("%s=%q want %q", name, got[name], want))
		}
	}
	sort.Strings(bad)
	return bad
}

func collectStringConstants(f *ast.File, out map[string]string) {
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok || len(spec.Values) != len(spec.Names) {
			return true
		}
		for i, name := range spec.Names {
			if lit, isLit := spec.Values[i].(*ast.BasicLit); isLit && lit.Kind == token.STRING {
				out[name.Name], _ = strconv.Unquote(lit.Value)
			}
		}
		return true
	})
}

func TestT0Guard_TheOutcomeAndHolderValuesOfLanetimeAreThoseTheWindowEmits(t *testing.T) {
	t.Parallel()

	bad := lanetimeValueMismatches(t, filepath.Join("..", "..", "internal", "lanetime"))

	if len(bad) != 0 {
		t.Errorf("lanetime copies that differ from the shipwindow values: %v", bad)
	}
}

func TestT0Guard_ProbeADriftedHolderOrOutcomeValueIsReported(t *testing.T) {
	t.Parallel()

	bad := lanetimeValueMismatches(t, filepath.Join("testdata", "t0guard", "projection"))

	if len(bad) != 2 {
		t.Errorf("mismatches = %v, want the drifted holderRecovery and outcomeGranted", bad)
	}
}

func TestT0Guard_ProbeAMisspelledCodeStringIsReported(t *testing.T) {
	t.Parallel()
	consts := lanetimeCodeConstants(t, filepath.Join("testdata", "t0guard", "misspelled"))

	bad := unregisteredCodes(consts)

	if len(bad) != 1 || bad[0] != "CodeShipWindowAcquired=SHIP_WINDOW_ACQUIRD" {
		t.Errorf("unregistered = %v, want only the misspelled SHIP_WINDOW_ACQUIRD", bad)
	}
}
