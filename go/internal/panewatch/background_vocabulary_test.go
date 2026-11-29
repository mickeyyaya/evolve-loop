package panewatch

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"testing"
)

var staleVocabulary = regexp.MustCompile(`[Ss]hells?($|[A-Z])`)

func staleNamedIdentifiers(t *testing.T, dir string) []string {
	t.Helper()
	pkgs, err := parser.ParseDir(token.NewFileSet(), dir, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", dir, err)
	}
	var found []string
	for _, pkg := range pkgs {
		for name, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok && staleVocabulary.MatchString(id.Name) {
					found = append(found, name+": "+id.Name)
				}
				return true
			})
		}
	}
	return found
}

func TestBackgroundWorkIdentifiers_NoStaleVocabularyInThePaneWorkPackages(t *testing.T) {
	t.Parallel()
	for _, dir := range []string{".", "../bridge/panestream", "../adapters/observer"} {
		if found := staleNamedIdentifiers(t, dir); len(found) > 0 {
			t.Errorf("%s names background work after shells: %v", dir, found)
		}
	}
}

func TestStaleNamedIdentifiers_FindsAStaleNamedIdentifier(t *testing.T) {
	t.Parallel()
	if got := staleNamedIdentifiers(t, "testdata/stalenamed"); len(got) != 2 {
		t.Errorf("identifiers = %v, want both the trailing and the inner stale identifier", got)
	}
}
