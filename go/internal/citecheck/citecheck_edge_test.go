package citecheck_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/citecheck"
)

func TestCiteCheck_EdgeCases(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"empty.go": "",
		docRel: "# plan\n\n" +
			"See [top](#top) and `empty.go:1`.\n\n" +
			"~~~text\n`go/missing.go:9`\n~~~\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 1 || findings[0].Kind != citecheck.KindLineOutOfRange {
		t.Fatalf("findings = %+v, err = %v; want 1 line-out-of-range on empty.go:1", findings, err)
	}

	outside := filepath.Join(t.TempDir(), "outside.md")
	if err := os.WriteFile(outside, []byte("`empty.go:1`\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outFindings, err := citecheck.Check(root, outside)
	if err != nil || len(outFindings) != 1 || outFindings[0].Doc != filepath.ToSlash(outside) {
		t.Fatalf("outside findings = %+v, err = %v", outFindings, err)
	}
}
