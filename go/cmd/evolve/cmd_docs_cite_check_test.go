package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func citeCheckRoot(t *testing.T, doc string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range map[string]string{
		"go/a.go":         "package a\n\nfunc A() {}\n",
		"docs/plans/p.md": doc,
	} {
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

func TestRunDocs_CiteCheckExitsZeroOnACleanDocument(t *testing.T) {
	t.Parallel()
	root := citeCheckRoot(t, "The call is at `go/a.go:3`.\n")
	code, stdout, stderr := runDocsCLI("cite-check", "--project-root", root, "docs/plans/p.md")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "0 finding") {
		t.Fatalf("code %d, stdout %q, stderr %q; want 0, a zero-finding line and no stderr", code, stdout, stderr)
	}
}

func TestRunDocs_CiteCheckExitsOneAndNamesTheCitationOutsideTheFile(t *testing.T) {
	t.Parallel()
	root := citeCheckRoot(t, "# plan\n\nThe call is at `go/a.go:9`.\n")
	code, _, stderr := runDocsCLI("cite-check", "--project-root", root, "docs/plans/p.md")
	if code != 1 || !strings.Contains(stderr, "go/a.go:9") || !strings.Contains(stderr, "docs/plans/p.md:3") {
		t.Fatalf("code %d, stderr %q; want 1 and the citation with the document line", code, stderr)
	}
}

func TestRunDocs_CiteCheckNamesABrokenLinkAndAnAbsentPath(t *testing.T) {
	t.Parallel()
	root := citeCheckRoot(t, "See [gone](gone.md) and `go/none.go:1`.\n")
	code, _, stderr := runDocsCLI("cite-check", "--project-root", root, "docs/plans/p.md")
	if code != 1 || !strings.Contains(stderr, "gone.md") || !strings.Contains(stderr, "go/none.go:1") {
		t.Fatalf("code %d, stderr %q", code, stderr)
	}
}

func TestRunDocs_CiteCheckUsageAndIOExitCodes(t *testing.T) {
	t.Parallel()
	root := citeCheckRoot(t, "ok\n")
	for _, c := range []struct {
		args []string
		want int
	}{
		{[]string{"cite-check"}, exitUsage},
		{[]string{"cite-check", "--project-root", root}, exitUsage},
		{[]string{"cite-check", "--project-root", root, "a.md", "b.md"}, exitUsage},
		{[]string{"cite-check", "--nope", "a.md"}, exitUsage},
		{[]string{"cite-check", "--project-root", root, "docs/plans/none.md"}, exitIO},
	} {
		if code, _, stderr := runDocsCLI(c.args...); code != c.want {
			t.Errorf("evolve docs %v: code %d, want %d (stderr %q)", c.args, code, c.want, stderr)
		}
	}
}

func TestRunDocs_ListsCiteCheckBesideSteLint(t *testing.T) {
	t.Parallel()
	code, stdout, _ := runDocsCLI("--help")
	if code != 0 || !strings.Contains(stdout, "cite-check") || !strings.Contains(stdout, "ste-lint") {
		t.Fatalf("code %d, stdout %q; want both verbs listed", code, stdout)
	}
}

func TestRunDocs_CiteCheckCommaListExitCodeAndFailOutput(t *testing.T) {
	t.Parallel()
	badRoot := citeCheckRoot(t, "# plan\n\nThe call is at `go/a.go:1-2,9999`.\n")
	code, stdout, stderr := runDocsCLI("cite-check", "--project-root", badRoot, "docs/plans/p.md")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "FAIL ") || !strings.Contains(stderr, "line-out-of-range") || !strings.Contains(stderr, "go/a.go:1-2,9999") {
		t.Fatalf("bad comma list: code %d, stdout %q, stderr %q; want exit 1 with FAIL line-out-of-range", code, stdout, stderr)
	}

	goodRoot := citeCheckRoot(t, "# plan\n\nThe call is at `go/a.go:1-2,3`.\n")
	code, stdout, stderr = runDocsCLI("cite-check", "--project-root", goodRoot, "docs/plans/p.md")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "0 finding") {
		t.Fatalf("good comma list: code %d, stdout %q, stderr %q; want exit 0 with 0 findings", code, stdout, stderr)
	}
}
