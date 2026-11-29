package contractmutants

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestPackage_ExportsNothingOutsideItsTests(t *testing.T) {
	t.Parallel()
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}

	pkg := pkgs["contractmutants"]
	if pkg == nil {
		t.Fatal("package contractmutants not found in the current directory")
	}
	for name, file := range pkg.Files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && ast.IsExported(fn.Name.Name) {
				t.Errorf("%s exports %s: the package only holds a harness", name, fn.Name.Name)
			}
		}
	}
}
