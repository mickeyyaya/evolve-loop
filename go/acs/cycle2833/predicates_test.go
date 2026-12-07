//go:build acs

package cycle2833

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gcpolicy"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const modulePrefix = "github.com/mickeyyaya/evolve-loop/go/"

func parsePackage(t *testing.T, dir string) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files = append(files, f)
	}
	return files
}

func selectorCalls(node ast.Node) []*ast.SelectorExpr {
	var out []*ast.SelectorExpr
	ast.Inspect(node, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				out = append(out, sel)
			}
		}
		return true
	})
	return out
}

func isQualifiedCall(sel *ast.SelectorExpr, pkg, fn string) bool {
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg && sel.Sel.Name == fn
}

func moduleCallees(f *ast.File) map[string]bool {
	importOf := map[string]string{}
	for _, imp := range f.Imports {
		path, _ := strconv.Unquote(imp.Path.Value)
		if !strings.HasPrefix(path, modulePrefix) {
			continue
		}
		name := filepath.Base(path)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		importOf[name] = path
	}
	out := map[string]bool{}
	for _, sel := range selectorCalls(f) {
		if id, ok := sel.X.(*ast.Ident); ok && importOf[id.Name] != "" {
			out[importOf[id.Name]+"#"+sel.Sel.Name] = true
		}
	}
	return out
}

func directSameFileCallers(files []*ast.File) []string {
	var names []string
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			for _, sel := range selectorCalls(fd) {
				if isQualifiedCall(sel, "os", "SameFile") {
					names = append(names, fd.Name.Name)
					break
				}
			}
		}
	}
	return names
}

func longestRepeatedOperandChain(fn ast.Node, src []byte, fset *token.FileSet) int {
	longest := 0
	ast.Inspect(fn, func(n ast.Node) bool {
		bin, ok := n.(*ast.BinaryExpr)
		if !ok || bin.Op != token.ADD {
			return true
		}
		counts := map[string]int{}
		var walk func(e ast.Expr)
		walk = func(e ast.Expr) {
			if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
				walk(b.X)
				walk(b.Y)
				return
			}
			counts[string(src[fset.Position(e.Pos()).Offset:fset.Position(e.End()).Offset])]++
		}
		walk(bin)
		for _, c := range counts {
			if c > longest {
				longest = c
			}
		}
		return true
	})
	return longest
}

func TestC2833_001_TheRunIDGlobRegexParserAndFormatterAgreeOnEveryRunIDAndRejectNearMisses(t *testing.T) {
	for _, at := range []time.Time{
		time.Date(2026, 12, 7, 9, 5, 3, 0, time.UTC),
		time.Date(1999, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 31, 23, 59, 59, 0, time.FixedZone("far", 14*3600)),
	} {
		id := gcpolicy.LogRunID(at)
		if !gcpolicy.IsLogRunID(id) || !gcpolicy.IsLogRunDir(id) {
			t.Errorf("LogRunID(%v)=%q is not recognised as a run id or run dir", at, id)
		}
		if !gcpolicy.IsLogRunDir(id + gcpolicy.LegacyLogRunSuffix) {
			t.Errorf("the legacy run dir %q is not recognised as a run dir", id+gcpolicy.LegacyLogRunSuffix)
		}
		if got, ok := gcpolicy.ParseLogRunID(id); !ok || !got.Equal(at.UTC()) {
			t.Errorf("ParseLogRunID(%q) = %v, %v; want %v", id, got, ok, at.UTC())
		}
	}
	for _, bad := range []string{"", "20261207T090503", "20261207t090503Z", "2026120T090503Z", "20261207T09050Z", "2026120aT090503Z", "20261207T090503Z.log", "x20261207T090503Z"} {
		if gcpolicy.IsLogRunID(bad) {
			t.Errorf("IsLogRunID(%q) = true, want false", bad)
		}
		if _, ok := gcpolicy.ParseLogRunID(bad); ok {
			t.Errorf("ParseLogRunID(%q) accepted a malformed run id", bad)
		}
	}
	if gcpolicy.IsLogRunDir("loop-20261207T090503Z") || gcpolicy.IsLogRunDir(gcpolicy.LogsCurrentLink) {
		t.Errorf("IsLogRunDir accepted a name that is not a run dir")
	}
}

func TestC2833_002_TheRunIDShapeIsDerivedFromTheTimeLayoutNotSpelledOutAgain(t *testing.T) {
	dir := filepath.Join(filepath.Dir(acsassert.GoModuleDir(t)), "go", "internal", "gcpolicy")
	srcPath := filepath.Join(dir, "logs.go")
	src, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, srcPath, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if run := longestRepeatedOperandChain(f, src, fset); run >= 8 {
		t.Errorf("RED: logs.go spells the run id shape by repeating one operand %d times in one concatenation; derive the shape from the layout", run)
	}
	layoutUses := 0
	for _, pf := range parsePackage(t, dir) {
		ast.Inspect(pf, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == "logRunIDLayout" {
				layoutUses++
			}
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING && strings.Contains(lit.Value, "[0-9]") {
				t.Errorf("RED: a string literal %s in package gcpolicy hand-writes a digit class; the shape must come from the layout", lit.Value)
			}
			return true
		})
	}
	if layoutUses < 4 {
		t.Errorf("RED: logRunIDLayout appears %d times in package gcpolicy (declaration, LogRunID, ParseLogRunID); a derivation of the shape would add a fourth", layoutUses)
	}
}

func TestC2833_003_TheLogRetentionPlannerKeepsTheCurrentRunDirWhatEverPathNamesIt(t *testing.T) {
	pattern := "^(TestPlan_LogCatalogKeepsTheCurrentRunDirWhenTheLinkNamesItByAnotherPath|TestIsCurrentLog_AnEmptyCurrentNeverMatches|TestPlan_LogCatalogNeverPlansTheCurrentRunDir)$"
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(acsassert.GoModuleDir(t), "go", "test", "-count=1", "-run", pattern, "./internal/gc")
	if err != nil || code != 0 {
		t.Errorf("go test ./internal/gc exit=%d err=%v\n%s", code, err, acsassert.OutputTail(stdout+stderr, 25))
	}
}

func TestC2833_004_OneSharedHelperHoldsTheSameFileTestAndBothCallersUseIt(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	gcFiles := parsePackage(t, filepath.Join(moduleDir, "internal", "gc"))
	cmdFiles := parsePackage(t, filepath.Join(moduleDir, "cmd", "evolve"))

	if direct := directSameFileCallers(gcFiles); len(direct) > 0 {
		t.Errorf("RED: internal/gc calls os.SameFile in %v; it must call the shared helper", direct)
	}
	if direct := directSameFileCallers(cmdFiles); len(direct) > 0 {
		t.Errorf("RED: cmd/evolve calls os.SameFile in %v; it must call the shared helper", direct)
	}

	calleesOf := func(files []*ast.File) map[string]bool {
		out := map[string]bool{}
		for _, f := range files {
			for k := range moduleCallees(f) {
				out[k] = true
			}
		}
		return out
	}
	gcCallees, cmdCallees := calleesOf(gcFiles), calleesOf(cmdFiles)
	var shared []string
	for key := range gcCallees {
		if !cmdCallees[key] {
			continue
		}
		importPath, fn, _ := strings.Cut(key, "#")
		for _, f := range parsePackage(t, filepath.Join(moduleDir, strings.TrimPrefix(importPath, modulePrefix))) {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == fn && len(directSameFileCallers([]*ast.File{{Decls: []ast.Decl{fd}}})) == 1 {
					shared = append(shared, key)
				}
			}
		}
	}
	if len(shared) != 1 {
		t.Errorf("RED: want exactly one module function that calls os.SameFile and is called by both internal/gc and cmd/evolve, found %v", shared)
	}
}

func TestC2833_005_TheGCPolicyNoteDescribesLogsTTLDaysAsPruningEveryLogCategory(t *testing.T) {
	cat := gcpolicy.Policy{}.LogCatalog()
	ttl := gcpolicy.Policy{}.WithDefaults().LogsTTLDays
	if len(cat) != 3 {
		t.Fatalf("want 3 log categories, got %d", len(cat))
	}
	for _, c := range cat {
		if c.TTLDays != ttl {
			t.Errorf("category %s resolves TTL %d, want the LogsTTLDays default %d", c.Name, c.TTLDays, ttl)
		}
	}

	note := filepath.Join(filepath.Dir(acsassert.GoModuleDir(t)), "docs", "architecture", "packages", "internal-gcpolicy.md")
	raw, err := os.ReadFile(note)
	if err != nil {
		t.Fatal(err)
	}
	var paragraph []string
	capturing := false
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.Contains(line, "LogsTTLDays") {
			capturing = true
		} else if capturing && (strings.TrimSpace(line) == "" || strings.HasPrefix(line, "- ")) {
			break
		}
		if capturing {
			paragraph = append(paragraph, line)
		}
	}
	text := strings.ToLower(strings.Join(paragraph, " "))
	if text == "" {
		t.Fatalf("%s no longer mentions LogsTTLDays", note)
	}
	for _, category := range []string{gcpolicy.LogCategoryDispatch, gcpolicy.LogCategoryLoop, gcpolicy.LogCategoryConsole} {
		if !strings.Contains(text, category) {
			t.Errorf("RED: the LogsTTLDays note does not name the %q log category: %q", category, strings.Join(paragraph, " "))
		}
	}
}
