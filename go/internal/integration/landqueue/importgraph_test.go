package landqueue

import (
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestImportGraph_TheQueueImportsNoPackageOfThisModule(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			if path := strings.Trim(imp.Path.Value, `"`); strings.Contains(path, "mickeyyaya/evolve-loop") {
				t.Errorf("%s imports %s: the decider is a leaf and must import no package of this module", name, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("the guard read no source file")
	}
}
