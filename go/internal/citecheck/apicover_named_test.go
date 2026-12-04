package citecheck_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/citecheck"
)

func TestAPICover_NamesEveryExportedSymbol(t *testing.T) {
	t.Parallel()
	if citecheck.KindLineOutOfRange == "" || citecheck.KindPathAbsent == "" || citecheck.KindLinkBroken == "" {
		t.Fatal("finding kinds must be non-empty")
	}
	root := t.TempDir()
	docPath := filepath.Join(root, "doc.md")
	if err := os.WriteFile(docPath, []byte("`missing.go:1`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	findings, err := citecheck.Check(root, "doc.md")
	if err != nil || len(findings) != 1 {
		t.Fatalf("Check = (%+v, %v), want 1 finding", findings, err)
	}
	var f citecheck.Finding = findings[0]
	if f.Doc != "doc.md" || f.Line != 1 || f.Cite != "missing.go:1" || f.Kind != citecheck.KindPathAbsent {
		t.Fatalf("unexpected Finding: %+v", f)
	}
}
