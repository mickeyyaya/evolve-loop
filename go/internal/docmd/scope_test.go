package docmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func writeTree(t *testing.T, files ...string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestContains_AppliesTheWalkModeAndTheSuffix(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"docs/architecture/a.md":       true,
		"docs/architecture/deep/a.md":  true,
		"docs/architecture/a.txt":      false,
		"docs/private/a.md":            false,
		"docs/plans/a.md":              false,
		"skills/x/y/SKILL.md":          true,
		"agents/a.md":                  true,
		"agents/sub/a.md":              false,
		"docs/architecture":            false,
		"other/docs/architecture/a.md": false,
	}
	for rel, want := range cases {
		if got := Contains(Record, rel); got != want {
			t.Errorf("Contains(Record, %q) = %v, want %v", rel, got, want)
		}
	}
}

func TestWalk_ListsTheDocsOfTheScopesSorted(t *testing.T) {
	t.Parallel()
	root := writeTree(t, "docs/architecture/b.md", "docs/architecture/a.md", "docs/architecture/n.txt", "docs/plans/p.md", "agents/a.md", "agents/sub/s.md", "skills/k/SKILL.md")
	got, err := Walk(root, Record)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"agents/a.md", "docs/architecture/a.md", "docs/architecture/b.md", "skills/k/SKILL.md"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Walk = %v, want %v", got, want)
	}
}

func TestWalk_AMissingScopeDirectoryIsNotAnError(t *testing.T) {
	t.Parallel()
	got, err := Walk(t.TempDir(), Record)
	if err != nil || len(got) != 0 {
		t.Errorf("Walk = %v, %v, want none", got, err)
	}
}

func TestWalk_AnUnreadableScopeDirectoryIsAnError(t *testing.T) {
	t.Parallel()
	root := writeTree(t, "docs/architecture/a.md")
	dir := filepath.Join(root, "docs", "architecture")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := Walk(root, Record); err == nil {
		t.Error("Walk over an unreadable directory = nil, want an error")
	}
}

func TestWalk_ReadsACustomScopeAndItsWalkMode(t *testing.T) {
	t.Parallel()
	root := writeTree(t, "x/a.md", "x/deep/b.md", "y/c.md")
	flat := []Scope{{Dir: "x", Recursive: false}}
	if got, err := Walk(root, flat); err != nil || !reflect.DeepEqual(got, []string{"x/a.md"}) {
		t.Errorf("flat Walk = %v, %v, want x/a.md", got, err)
	}
	deep := []Scope{{Dir: "x", Recursive: true}}
	if got, err := Walk(root, deep); err != nil || !reflect.DeepEqual(got, []string{"x/a.md", "x/deep/b.md"}) {
		t.Errorf("recursive Walk = %v, %v, want both docs of x", got, err)
	}
}
