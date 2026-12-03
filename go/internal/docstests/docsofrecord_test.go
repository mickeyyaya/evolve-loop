package docstests

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/testrefs"
)

func selectsDocsOfRecord(t *testing.T, module, changed string) bool {
	t.Helper()
	root := seedGoRepo(t, module, nil)
	got, err := Select(root, []string{changed})
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(got, func(s Selection) bool {
		return s.Package == docsOfRecordPackage && slices.Contains(s.Tests, docsOfRecordTest)
	})
}

func TestSelect_ASkillChangeSelectsTheDocsOfRecordCheck(t *testing.T) {
	t.Parallel()
	if !selectsDocsOfRecord(t, evolveLoopModule, "skills/issue-retro/SKILL.md") {
		t.Fatalf("Select(skills/issue-retro/SKILL.md) did not select %s %s", docsOfRecordPackage, docsOfRecordTest)
	}
}

func TestSelect_EachDocsOfRecordScopeSelectsTheCheckAndOthersDoNot(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path string
		want bool
	}{
		{"docs/architecture/adr/0001-x.md", true},
		{"docs/incidents/2026-11-29-x.md", true},
		{"docs/conventions/code-comments.md", true},
		{"docs/operations/runtime-reference.md", true},
		{"skills/issue-retro/SKILL.md", true},
		{"agents/evolve-scout.md", true},
		{"agents/sub/evolve-scout.md", false},
		{"docs/plans/incident-retrospective-2026-11.md", false},
		{"docs/research/x.md", false},
		{"skills/issue-retro/eval.json", false},
		{"README.md", false},
	}
	for _, c := range cases {
		if got := selectsDocsOfRecord(t, evolveLoopModule, c.path); got != c.want {
			t.Errorf("Select(%q) selects the docs-of-record check = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestSelect_EveryTestrefsScopeHasASelection(t *testing.T) {
	t.Parallel()
	dirs := testrefs.ScopeDirs()
	if len(dirs) == 0 {
		t.Fatal("testrefs has no scopes")
	}
	for _, dir := range dirs {
		if !selectsDocsOfRecord(t, evolveLoopModule, dir+"/x.md") {
			t.Errorf("testrefs scope %q has no docs-of-record selection", dir)
		}
	}
}

func TestDocsOfRecordTarget_IsDeclaredInItsPackage(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("..", filepath.FromSlash(strings.TrimPrefix(docsOfRecordPackage, "./internal/")))
	defined, err := testrefs.Defined(dir)
	if err != nil {
		t.Fatalf("package %s is not readable: %v", docsOfRecordPackage, err)
	}
	if !slices.Contains(defined, docsOfRecordTest) {
		t.Fatalf("%s is not declared in %s", docsOfRecordTest, docsOfRecordPackage)
	}
}

func TestSelect_AnInScopePathAmongManyChangedPathsSelectsTheCheck(t *testing.T) {
	t.Parallel()
	root := seedGoRepo(t, evolveLoopModule, nil)
	changed := []string{"README.md", "docs/plans/a.md", "skills/a/SKILL.md", "docs/research/b.md"}
	for i := 0; i < 50; i++ {
		got, err := Select(root, changed)
		if err != nil {
			t.Fatal(err)
		}
		found := slices.ContainsFunc(got, func(s Selection) bool {
			return s.Package == docsOfRecordPackage && slices.Contains(s.Tests, docsOfRecordTest)
		})
		if !found {
			t.Fatalf("run %d: Select(%v) did not select the docs-of-record check", i, changed)
		}
	}
}

func TestSelect_DocsOfRecordRowsApplyOnlyToTheEvolveLoopModule(t *testing.T) {
	t.Parallel()
	if selectsDocsOfRecord(t, "example.test/other", "skills/issue-retro/SKILL.md") {
		t.Fatal("a foreign module must not get the repocontract selection")
	}
}
