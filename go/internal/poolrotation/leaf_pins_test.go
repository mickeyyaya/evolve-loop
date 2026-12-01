package poolrotation_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	modulePath       = "github.com/mickeyyaya/evolve-loop/go/"
	poolrotationPath = modulePath + "internal/poolrotation"
	moduleRoot       = "../.."
)

func parseSource(t *testing.T, name string, src any, mode parser.Mode) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), name, src, mode)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func moduleImports(file *ast.File) []string {
	var found []string
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if strings.HasPrefix(p, modulePath) {
			found = append(found, p)
		}
	}
	return found
}

func TestPoolrotationImportsNoPackageOfTheModule(t *testing.T) {
	t.Parallel()
	entries, err := filepath.Glob("*.go")
	if err != nil || len(entries) == 0 {
		t.Fatalf("no source file found: %v", err)
	}
	for _, name := range entries {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if got := moduleImports(parseSource(t, name, nil, parser.ImportsOnly)); len(got) > 0 {
			t.Errorf("%s imports %v: the decider is a leaf package", name, got)
		}
	}
}

func TestImportGuardSeesAModuleImport(t *testing.T) {
	t.Parallel()
	file := parseSource(t, "snippet-import", "package x\nimport (\n\t\"fmt\"\n\t\""+modulePath+"internal/core\"\n)\n", parser.ImportsOnly)
	if got := moduleImports(file); len(got) != 1 || got[0] != modulePath+"internal/core" {
		t.Fatalf("moduleImports = %v, want the one module import", got)
	}
}

func importName(file *ast.File) string {
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p != poolrotationPath {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return path.Base(p)
	}
	return ""
}

func isDecision(expr ast.Expr, pkg string) bool {
	for {
		switch v := expr.(type) {
		case *ast.ArrayType:
			expr = v.Elt
		case *ast.MapType:
			expr = v.Value
		case *ast.StarExpr:
			expr = v.X
		case *ast.SelectorExpr:
			id, ok := v.X.(*ast.Ident)
			return ok && id.Name == pkg && v.Sel.Name == "Decision"
		default:
			return false
		}
	}
}

func decisionBuilds(file *ast.File, pkg string) int {
	count := 0
	ast.Inspect(file, func(n ast.Node) bool {
		var typ ast.Expr
		switch v := n.(type) {
		case *ast.CompositeLit:
			typ = v.Type
		case *ast.ValueSpec:
			typ = v.Type
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "new" && len(v.Args) == 1 {
				typ = v.Args[0]
			}
		}
		if typ != nil && isDecision(typ, pkg) {
			count++
		}
		return true
	})
	return count
}

func decisionBuildsIn(t *testing.T, root string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		if strings.Contains(filepath.ToSlash(p), "/internal/poolrotation/") {
			return nil
		}
		file := parseSource(t, p, nil, 0)
		if pkg := importName(file); pkg != "" && decisionBuilds(file, pkg) > 0 {
			found = append(found, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestNoDecisionBuiltOutsideTheDecider(t *testing.T) {
	t.Parallel()
	if found := decisionBuildsIn(t, moduleRoot); len(found) > 0 {
		t.Fatalf("a poolrotation.Decision built outside the decider: %v", found)
	}
}

func TestDecisionGuardSeesEveryShapeAndAlias(t *testing.T) {
	t.Parallel()
	aliased := "package x\nimport rot \"" + poolrotationPath + "\"\nfunc f() { _ = rot.Decision{}; var d rot.Decision; _ = new(rot.Decision); _ = d }\n"
	file := parseSource(t, "snippet-alias", aliased, 0)
	if pkg := importName(file); pkg != "rot" {
		t.Fatalf("alias not resolved: %q", pkg)
	}
	if got := decisionBuilds(file, "rot"); got != 3 {
		t.Fatalf("literal, var and new must each be seen, got %d", got)
	}
	for _, shape := range []string{
		"var _ = []rot.Decision{{Rotate: true}}",
		"var _ = map[string]*rot.Decision{\"k\": {}}",
	} {
		f := parseSource(t, "snippet-shape", "package s\nimport rot \""+poolrotationPath+"\"\n"+shape+"\n", 0)
		if decisionBuilds(f, "rot") == 0 {
			t.Errorf("shape escaped the guard: %s", shape)
		}
	}
	plain := parseSource(t, "snippet-plain", "package y\nimport \""+poolrotationPath+"\"\nvar _ poolrotation.Close\n", 0)
	if importName(plain) != "poolrotation" || decisionBuilds(plain, "poolrotation") != 0 {
		t.Fatal("an unaliased import with no decision type must resolve and report nothing")
	}
	if importName(parseSource(t, "snippet-none", "package z\n", 0)) != "" {
		t.Fatal("no import, no name")
	}
}
