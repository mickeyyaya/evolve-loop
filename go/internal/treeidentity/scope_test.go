package treeidentity_test

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func TestTreeIdentity_ANonGoChangeUnderGoRefusesTheSkip(t *testing.T) {
	cases := map[string]struct {
		path string
		gap  bool
	}{
		"a testdata fixture":              {"go/internal/foo/testdata/case.json", true},
		"a go file under testdata":        {"go/internal/foo/testdata/case.go", true},
		"go.mod":                          {"go/go.mod", true},
		"go.sum":                          {"go/go.sum", true},
		"a vendored file":                 {"go/vendor/x/y.go", true},
		"a file directly in go":           {"go/.cli-lint-baseline.json", true},
		"a go file directly in go":        {"go/main.go", true},
		"a baseline below go":             {"go/cmd/evolve/testdata/testaudit-baseline.json", true},
		"a regression predicate":          {"go/acs/regression/cycle9_test.go", true},
		"a non go file below a package":   {"go/internal/foo/data.json", true},
		"a path with a space":             {"go/internal/foo/a b.go", true},
		"a go file of a package":          {"go/internal/foo/foo.go", false},
		"a test of a package":             {"go/internal/foo/foo_test.go", false},
		"a cycle predicate":               {"go/acs/cycle2702/predicates_test.go", false},
		"a document outside go":           {"docs/architecture/a.md", false},
		"a path outside go named go.mod":  {"tools/go.mod", false},
		"a testdata name in a longer dir": {"go/internal/foo/mytestdata/x.go", false},
	}
	for name, tc := range cases {
		got := treeidentity.ScopeOf([]string{tc.path})
		if (got.Result == treeidentity.ScopeGap) != tc.gap {
			t.Errorf("%s (%s): scope = %+v, want gap=%v", name, tc.path, got, tc.gap)
		}
		if tc.gap && got.GapPath != tc.path {
			t.Errorf("%s: gap path %q, want %q", name, got.GapPath, tc.path)
		}
	}
	if got := treeidentity.ScopeOf(nil); got.Result != treeidentity.ScopeCovered || got.GapPath != "" {
		t.Errorf("no change path = %+v, want covered with no gap path", got)
	}
}

func TestTreeIdentity_TheScopeRuleAgreesWithChangedpkgs(t *testing.T) {
	goDir, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"go/internal/a/a.go", "go/internal/a/a_test.go", "go/internal/a/testdata/x.json", "go/internal/a/testdata/x.go",
		"go/internal/a/testdata/deep/x.go", "go/go.mod", "go/go.sum", "go/vendor/m/m.go", "go/.apicover-enforce",
		"go/Makefile", "go/main.go", "go/cmd/evolve/main.go", "go/cmd/evolve/testdata/b.json", "go/internal/a/README.md",
		"go/internal/a/a b.go",
	}
	err = filepath.WalkDir(goDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(goDir, p)
			paths = append(paths, "go/"+filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "go/acs/regression/") {
			continue
		}
		want := changedpkgsDisagree(p)
		if got := treeidentity.ScopeOf([]string{p}).Result == treeidentity.ScopeGap; got != want {
			t.Errorf("%s: the scope rule says gap=%v, PatternOf and FileToPackage say %v", p, got, want)
		}
	}
	if len(paths) < 1000 {
		t.Fatalf("only %d paths walked from %s; the agreement check needs the real tree", len(paths), goDir)
	}
	if _, err := os.Stat(filepath.Join(goDir, "go.mod")); err != nil {
		t.Fatal(err)
	}
}

func changedpkgsDisagree(p string) bool {
	pattern, ok := changedpkgs.PatternOf(p)
	if !ok {
		return strings.HasPrefix(p, "go/")
	}
	pkg, isGo := changedpkgs.FileToPackage(p)
	return !isGo || pkg != pattern || pattern == "./..." || path.Dir(p) == "go"
}
