package mainsource

import (
	"go/parser"
	"go/token"
	"io/fs"
	"strings"
	"testing"
)

func TestMainsourceImportsNoReaderOfMain(t *testing.T) {
	t.Parallel()
	forbidden := []string{"internal/integration", "internal/core", "internal/phases", "internal/mainsync", "internal/landed"}

	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(info fs.FileInfo) bool {
		return !strings.HasSuffix(info.Name(), "_test.go")
	}, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}

	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			for _, spec := range file.Imports {
				for _, bad := range forbidden {
					if strings.Contains(spec.Path.Value, bad) {
						t.Errorf("%s imports %s; the resolver must stay a leaf that every reader of main can import", name, spec.Path.Value)
					}
				}
			}
		}
	}
}
