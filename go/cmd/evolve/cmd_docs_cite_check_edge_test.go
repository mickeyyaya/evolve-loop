package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRunDocs_CiteCheckHelpExitsZero(t *testing.T) {
	t.Parallel()
	code, stdout, stderr := runDocsCLI("cite-check", "--help")
	if code != 0 || stderr != "" || !strings.Contains(stdout, "cite-check") {
		t.Fatalf("code %d, stdout %q, stderr %q; want 0 and usage", code, stdout, stderr)
	}
}

func TestRunDocs_CiteCheckOutsideAGitTreeWithoutARootExitsIO(t *testing.T) {
	dir := steFixtureRoot(t, map[string]string{"docs/a.md": "Clean.\n"})
	chdirForTest(t, dir)
	t.Setenv("EVOLVE_PROJECT_ROOT", "")
	t.Setenv("EVOLVE_WORKTREE_ROOT", "")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))

	code, _, stderr := runDocsCLI("cite-check", "docs/a.md")
	if code != exitIO || !strings.Contains(stderr, "--project-root") {
		t.Fatalf("code %d, stderr %q; want %d asking for --project-root", code, stderr, exitIO)
	}
}
