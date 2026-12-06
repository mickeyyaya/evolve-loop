//go:build acs

package cycle2805

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	docRel          = "docs/plans/p.md"
	threeLineSource = "package a\n\nfunc A() {}\n"
	outOfRangeKind  = "line-out-of-range"
)

var (
	buildOnce   sync.Once
	builtDir    string
	builtBinary string
	buildOutput string
	buildCode   int
)

func TestMain(m *testing.M) {
	code := m.Run()
	if builtDir != "" {
		os.RemoveAll(builtDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "evolve-cycle2805-")
		if err != nil {
			buildCode = -1
			buildOutput = err.Error()
			return
		}
		builtDir = dir
		builtBinary = filepath.Join(dir, "evolve")
		stdout, stderr, code, _ := acsassert.SubprocessOutput("go", "-C", acsassert.GoModuleDir(t), "build", "-o", builtBinary, "./cmd/evolve")
		buildCode = code
		buildOutput = stdout + stderr
	})
	if buildCode != 0 {
		t.Fatalf("go build ./cmd/evolve exit %d\n%s", buildCode, acsassert.OutputTail(buildOutput, 40))
	}
	return builtBinary
}

func projectWith(t *testing.T, doc string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range map[string]string{"go/a.go": threeLineSource, docRel: doc} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func citeCheck(t *testing.T, root, doc string) (stdout, stderr string, code int) {
	t.Helper()
	stdout, stderr, code, err := acsassert.SubprocessOutputIn(t.TempDir(), evolveBinary(t), "docs", "cite-check", "--project-root", root, doc)
	if code < 0 {
		t.Fatalf("evolve docs cite-check did not run: %v", err)
	}
	return stdout, stderr, code
}

func citingDoc(cite string) string {
	return "# plan\n\nThe call is at `" + cite + "`.\n"
}

func TestC2805_001_CommaListWithAnOutOfRangePartIsReportedLineOutOfRange(t *testing.T) {
	cites := []string{
		"go/a.go:1-2,9999",
		"go/a.go:1,9999",
		"go/a.go:9999,1",
		"go/a.go:1-2,3-9999",
		"go/a.go:1,2,3,4",
		"go/a.go:1,0",
		"go/a.go:2-3,3-1",
	}
	for _, cite := range cites {
		root := projectWith(t, citingDoc(cite))
		_, stderr, code := citeCheck(t, root, docRel)
		if code != 1 {
			t.Errorf("%s: exit %d, want 1", cite, code)
		}
		if !strings.Contains(stderr, outOfRangeKind) || !strings.Contains(stderr, cite) || !strings.Contains(stderr, docRel+":3") {
			t.Errorf("%s: stderr %q, want a %s finding naming the cite and document line 3", cite, stderr, outOfRangeKind)
		}
	}
}

func TestC2805_002_ValidCommaListsStayClean(t *testing.T) {
	cites := []string{
		"go/a.go:1-2,3",
		"go/a.go:3,1-2",
		"go/a.go:1,2,3",
		"go/a.go:2,1",
		"go/a.go:1-3,2-3",
	}
	for _, cite := range cites {
		root := projectWith(t, citingDoc(cite))
		stdout, stderr, code := citeCheck(t, root, docRel)
		if code != 0 || !strings.Contains(stdout, "0 finding") || strings.Contains(stderr, "FAIL") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want exit 0 and no FAIL line", cite, code, stdout, stderr)
		}
	}
}

func TestC2805_003_ExitCodeIsNonZeroExactlyWhenAFailIsPrinted(t *testing.T) {
	cases := []struct {
		name     string
		doc      string
		wantFail bool
	}{
		{"comma-list-out-of-range", citingDoc("go/a.go:1-2,9999"), true},
		{"single-out-of-range", citingDoc("go/a.go:9999"), true},
		{"absent-path-in-comma-list", citingDoc("go/none.go:1,2"), true},
		{"broken-link", "See [gone](gone.md).\n", true},
		{"valid-comma-list", citingDoc("go/a.go:1-2,3"), false},
		{"valid-range", citingDoc("go/a.go:1-3"), false},
		{"no-citations", "# plan\n\nNothing cited.\n", false},
	}
	for _, c := range cases {
		root := projectWith(t, c.doc)
		_, stderr, code := citeCheck(t, root, docRel)
		printedFail := strings.Contains(stderr, "FAIL ")
		if printedFail != c.wantFail {
			t.Errorf("%s: FAIL printed = %v, want %v (stderr %q)", c.name, printedFail, c.wantFail, stderr)
		}
		if (code != 0) != printedFail {
			t.Errorf("%s: exit %d with FAIL printed = %v; exit must be non-zero exactly when FAIL is printed", c.name, code, printedFail)
		}
	}
}

func TestC2805_004_ExistingCleanDocsStayClean(t *testing.T) {
	root := acsassert.RepoRoot(t)
	docs := []string{
		"AGENTS.md",
		"docs/conventions/code-comments.md",
		"docs/architecture/packages/internal-citecheck.md",
	}
	for _, doc := range docs {
		stdout, stderr, code := citeCheck(t, root, doc)
		if code != 0 || !strings.Contains(stdout, "0 finding") || strings.Contains(stderr, "FAIL") {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want a clean document", doc, code, stdout, stderr)
		}
	}
}
