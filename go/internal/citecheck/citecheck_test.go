package citecheck_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/mickeyyaya/evolve-loop/go/internal/citecheck"
)

const (
	threeLineSource = "package a\n\nfunc A() {}\n"
	docRel          = "docs/plans/p.md"
)

func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	m := make(fstest.MapFS, len(files))
	for rel, body := range files {
		m[rel] = &fstest.MapFile{Data: []byte(body)}
	}
	if err := os.CopyFS(root, m); err != nil {
		t.Fatal(err)
	}
	return root
}

func kinds(findings []citecheck.Finding) map[string]int {
	out := map[string]int{}
	for _, f := range findings {
		out[f.Kind]++
	}
	return out
}

func TestCiteCheck_ACleanDocumentHasNoFindings(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"go/a.go":             threeLineSource,
		"docs/plans/other.md": "# other\n",
		docRel: "# plan\n\n" +
			"The function sits at `go/a.go:3` and the file spans `go/a.go:1-3`.\n" +
			"See [the other plan](other.md), [its heading](other.md#other), [a site](https://example.com/x) and [a mail](mailto:a@b.c).\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 0 {
		t.Fatalf("findings = %+v, err = %v; want none", findings, err)
	}
}

func TestCiteCheck_ALineOutsideTheFileFails(t *testing.T) {
	t.Parallel()
	for _, cite := range []string{"go/a.go:4", "go/a.go:9", "go/a.go:3-9", "go/a.go:0", "go/a.go:3-2"} {
		t.Run(cite, func(t *testing.T) {
			t.Parallel()
			root := tree(t, map[string]string{
				"go/a.go": threeLineSource,
				docRel:    "# plan\n\nThe call is at `" + cite + "`.\n",
			})
			findings, err := citecheck.Check(root, docRel)
			if err != nil {
				t.Fatal(err)
			}
			if len(findings) != 1 {
				t.Fatalf("findings = %+v, want exactly one", findings)
			}
			got := findings[0]
			if got.Kind != citecheck.KindLineOutOfRange || got.Cite != cite || got.Doc != docRel || got.Line != 3 {
				t.Fatalf("finding = %+v, want kind %q, cite %q, doc %q, line 3", got, citecheck.KindLineOutOfRange, cite, docRel)
			}
		})
	}
}

func TestCiteCheck_ALastLineWithNoTrailingNewlineIsInRange(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"go/a.go": "one\ntwo",
		docRel:    "`go/a.go:2` and `go/a.go:3`\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 1 || findings[0].Cite != "go/a.go:3" {
		t.Fatalf("findings = %+v, err = %v; want only go/a.go:3 out of range", findings, err)
	}
}

func TestCiteCheck_AnAbsentPathFails(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{docRel: "The file `go/missing.go:1` is gone.\n"})
	findings, err := citecheck.Check(root, docRel)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(findings); got[citecheck.KindPathAbsent] != 1 || len(findings) != 1 {
		t.Fatalf("findings = %+v, want one %q", findings, citecheck.KindPathAbsent)
	}
}

func TestCiteCheck_ABrokenRelativeLinkFails(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		docRel: "See [gone](gone.md), [gone with anchor](gone.md#top) and [up](../../go/missing.go).\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil {
		t.Fatal(err)
	}
	if got := kinds(findings); got[citecheck.KindLinkBroken] != 3 || len(findings) != 3 {
		t.Fatalf("findings = %+v, want three %q", findings, citecheck.KindLinkBroken)
	}
}

func TestCiteCheck_AFencedBlockIsNotChecked(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"go/a.go": threeLineSource,
		docRel:    "# plan\n\n```text\ncmd_x_test.go:110: failed in `go/a.go:99` and [x](nowhere.md)\n```\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 0 {
		t.Fatalf("a log inside a fence is a quotation, not a citation: findings = %+v, err = %v", findings, err)
	}
}

func TestCiteCheck_ATimeOrAFlagInACodeSpanIsNotACitation(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{docRel: "At `10:30` run `evolve docs cite-check --urls` and set `a:1`.\n"})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 0 {
		t.Fatalf("findings = %+v, err = %v; want none", findings, err)
	}
}

func TestCiteCheck_TheDocumentMayBeNamedByAbsolutePath(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{"go/a.go": threeLineSource, docRel: "`go/a.go:9`\n"})
	findings, err := citecheck.Check(root, filepath.Join(root, filepath.FromSlash(docRel)))
	if err != nil || len(findings) != 1 || findings[0].Doc != docRel {
		t.Fatalf("findings = %+v, err = %v; want one finding whose Doc is the root-relative %q", findings, err, docRel)
	}
}

func TestCiteCheck_AnUnreadableDocumentIsAnErrorNotACleanResult(t *testing.T) {
	t.Parallel()
	_, err := citecheck.Check(t.TempDir(), "docs/none.md")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestCiteCheck_TwoCitationsOnOneLineAreTwoFindings(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"go/a.go": threeLineSource,
		docRel:    "x\n`go/a.go:7` and `go/a.go:8-9`\n",
	})
	findings, err := citecheck.Check(root, docRel)
	if err != nil || len(findings) != 2 {
		t.Fatalf("findings = %+v, err = %v; want two", findings, err)
	}
	for _, f := range findings {
		if f.Line != 2 || !strings.HasPrefix(f.Cite, "go/a.go:") {
			t.Errorf("finding = %+v, want doc line 2", f)
		}
	}
}

func TestCiteCheck_CommaListCitations(t *testing.T) {
	t.Parallel()
	for _, cite := range []string{"go/a.go:1-2,3", "go/a.go:3,1-2", "go/a.go:1,2,3", "go/a.go:2,1", "go/a.go:1-3,2-3"} {
		t.Run("valid/"+cite, func(t *testing.T) {
			t.Parallel()
			root := tree(t, map[string]string{
				"go/a.go": threeLineSource,
				docRel:    "# plan\n\nThe call is at `" + cite + "`.\n",
			})
			findings, err := citecheck.Check(root, docRel)
			if err != nil || len(findings) != 0 {
				t.Fatalf("findings = %+v, err = %v; want none", findings, err)
			}
		})
	}
	for _, cite := range []string{
		"go/a.go:1-2,9999",
		"go/a.go:1,9999",
		"go/a.go:9999,1",
		"go/a.go:1-2,3-9999",
		"go/a.go:1,2,3,4",
		"go/a.go:1,0",
		"go/a.go:2-3,3-1",
	} {
		t.Run("out_of_range/"+cite, func(t *testing.T) {
			t.Parallel()
			root := tree(t, map[string]string{
				"go/a.go": threeLineSource,
				docRel:    "# plan\n\nThe call is at `" + cite + "`.\n",
			})
			findings, err := citecheck.Check(root, docRel)
			if err != nil {
				t.Fatal(err)
			}
			if len(findings) != 1 {
				t.Fatalf("findings = %+v, want exactly one", findings)
			}
			got := findings[0]
			if got.Kind != citecheck.KindLineOutOfRange || got.Cite != cite || got.Doc != docRel || got.Line != 3 {
				t.Fatalf("finding = %+v, want kind %q, cite %q, doc %q, line 3", got, citecheck.KindLineOutOfRange, cite, docRel)
			}
		})
	}
	t.Run("absent_path", func(t *testing.T) {
		t.Parallel()
		root := tree(t, map[string]string{docRel: "Missing `go/none.go:1,2`.\n"})
		findings, err := citecheck.Check(root, docRel)
		if err != nil {
			t.Fatal(err)
		}
		if len(findings) != 1 || findings[0].Kind != citecheck.KindPathAbsent || findings[0].Cite != "go/none.go:1,2" {
			t.Fatalf("findings = %+v, want one %q", findings, citecheck.KindPathAbsent)
		}
	})
}
