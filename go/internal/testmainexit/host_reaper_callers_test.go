package testmainexit

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const swarmImportPath = "github.com/mickeyyaya/evolve-loop/go/internal/swarm"

var hostTmuxReapers = []string{"ExecReapOrphanSockets", "ExecReapOrphans"}

var frozenReaperCallers = map[string]string{
	"acs/cycle2376/predicates_test.go": "frozen predicate that reaps inside a private TMUX_TMPDIR",
	"acs/cycle2625/predicates_test.go": "frozen predicate that reaps inside a private TMUX_TMPDIR and TMPDIR",
}

type reaperUse struct {
	rel  string
	name string
}

func (u reaperUse) String() string {
	return u.rel + ": swarm." + u.name
}

func skippedFromHostReaperScan(rel, name string) bool {
	return name == "testdata" || name == "vendor" || (rel != "." && strings.HasPrefix(name, ".")) || rel == "internal/swarm"
}

func importsSwarm(file *ast.File) bool {
	for _, imp := range file.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err == nil && path == swarmImportPath {
			return true
		}
	}
	return false
}

func hostReapersNamedIn(file *ast.File) []string {
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && slices.Contains(hostTmuxReapers, sel.Sel.Name) {
			names = append(names, sel.Sel.Name)
		}
		return true
	})
	return names
}

func hostReaperUses(t *testing.T, root string) []reaperUse {
	t.Helper()
	var uses []reaperUse
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skippedFromHostReaperScan(rel, d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if !importsSwarm(file) {
			return nil
		}
		for _, name := range hostReapersNamedIn(file) {
			uses = append(uses, reaperUse{rel: rel, name: name})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return uses
}

func unlistedReaperUses(uses []reaperUse, allowed map[string]string) []string {
	var offenders []string
	for _, use := range uses {
		if _, ok := allowed[use.rel]; !ok {
			offenders = append(offenders, use.String())
		}
	}
	slices.Sort(offenders)
	return slices.Compact(offenders)
}

func TestNoTestFileNamesTheHostTmuxReapers(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	uses := hostReaperUses(t, root)
	if offenders := unlistedReaperUses(uses, frozenReaperCallers); len(offenders) != 0 {
		t.Errorf("a test file outside go/internal/swarm names the production tmux reaper, so a test can kill a dead-owner server of a real run: %v", offenders)
	}
	for rel := range frozenReaperCallers {
		if !slices.ContainsFunc(uses, func(u reaperUse) bool { return u.rel == rel }) {
			t.Errorf("frozenReaperCallers lists %s, but that file no longer names a production reaper; remove the entry", rel)
		}
	}
}

func TestNoTestFileNamesTheHostTmuxReapers_FlagsAFixtureTreeAndSparesOnlyTheNamedFrozenFiles(t *testing.T) {
	t.Parallel()
	const importBlock = "package p\n\nimport \"" + swarmImportPath + "\"\n\n"
	const reapSockets = importBlock + "var _ = swarm.ExecReapOrphanSockets\n"
	tree := map[string]string{
		"internal/cli/x/x_test.go":         reapSockets,
		"cmd/y/y_test.go":                  importBlock + "var _ = swarm.ExecReapOrphans\n",
		"cmd/aliased/z_test.go":            "package p\n\nimport sw \"" + swarmImportPath + "\"\n\nvar _ = sw.ExecReapOrphanSockets\n",
		"acs/cycle9999/predicates_test.go": reapSockets,
		"acs/cycle2376/predicates_test.go": reapSockets,
		"acs/cycle2625/predicates_test.go": reapSockets,
		"acs/cycle2376/other_test.go":      reapSockets,
		"internal/swarm/own_test.go":       reapSockets,
		"cmd/other/ok_test.go":             importBlock + "var _ = swarm.ExecPidAlive\n",
		"cmd/other/prod.go":                reapSockets,
		"cmd/other/strings_test.go":        "package p\n\nvar _ = \"swarm.ExecReapOrphanSockets\"\n",
		"cmd/other/testdata/t_test.go":     reapSockets,
	}
	root := t.TempDir()
	for rel, src := range tree {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := unlistedReaperUses(hostReaperUses(t, root), frozenReaperCallers)

	want := []string{
		"acs/cycle2376/other_test.go: swarm.ExecReapOrphanSockets",
		"acs/cycle9999/predicates_test.go: swarm.ExecReapOrphanSockets",
		"cmd/aliased/z_test.go: swarm.ExecReapOrphanSockets",
		"cmd/y/y_test.go: swarm.ExecReapOrphans",
		"internal/cli/x/x_test.go: swarm.ExecReapOrphanSockets",
	}
	if !slices.Equal(got, want) {
		t.Errorf("flagged %v, want exactly %v", got, want)
	}
}
