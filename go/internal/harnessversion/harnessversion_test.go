package harnessversion

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
)

const (
	verdictFile  = "go/internal/acssuite/runner.go"
	readerFile   = "go/internal/lanetime/lanetime.go"
	otherFile    = "go/internal/unrelated/other.go"
	docFile      = "docs/readme.md"
	runtimeState = ".evolve/build-explanation-contracts/cycle-1.json"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-c", "user.email=test@example.com", "-c", "user.name=test", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	err := os.MkdirAll(filepath.Dir(path), 0o755)
	if err == nil {
		err = os.WriteFile(path, []byte(body), 0o644)
	}
	if err != nil {
		t.Fatalf("plant %s: %v", rel, err)
	}
}

func commitAll(t *testing.T, root string) {
	t.Helper()
	gitCmd(t, root, "add", "-A")
	gitCmd(t, root, "commit", "-m", "snapshot")
}

func writeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := gittest.Fixture(t).Dir
	for rel, body := range files {
		writeFile(t, root, rel, body)
	}
	commitAll(t, root)
	return root
}

func baseRepo(t *testing.T) string {
	t.Helper()
	return writeRepo(t, map[string]string{
		verdictFile: "verdict v1",
		readerFile:  "reader v1",
		otherFile:   "other v1",
		docFile:     "doc v1",
	})
}

func mustVersion(t *testing.T, root string) string {
	t.Helper()
	version, err := Of(root)
	if err != nil {
		t.Fatal(err)
	}
	return version
}

func TestHarnessVersion_IsTheSameForTheSameCommittedTree(t *testing.T) {
	t.Parallel()
	first := mustVersion(t, baseRepo(t))
	second := mustVersion(t, baseRepo(t))
	if len(first) != 64 {
		t.Fatalf("version = %q, want a SHA-256 hex digest", first)
	}
	if first != second {
		t.Fatalf("two equal trees gave %q and %q", first, second)
	}
}

func TestHarnessVersion_ChangesWhenACommittedJudgeFileChanges(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(t *testing.T, root string)
	}{
		{"an audit-verdict file changes", func(t *testing.T, root string) { writeFile(t, root, verdictFile, "verdict v2") }},
		{"a metric reader changes", func(t *testing.T, root string) { writeFile(t, root, readerFile, "reader v2") }},
		{"an audit-verdict file is added", func(t *testing.T, root string) { writeFile(t, root, "go/internal/acssuite/new.go", "x") }},
		{"a metric reader is added", func(t *testing.T, root string) { writeFile(t, root, "go/internal/wavemeasure/new.go", "x") }},
		{"an audit-verdict file is removed", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(verdictFile))); err != nil {
				t.Fatal(err)
			}
		}},
		{"an audit-verdict file is renamed", func(t *testing.T, root string) {
			if err := os.Rename(filepath.Join(root, filepath.FromSlash(verdictFile)), filepath.Join(root, "go/internal/acssuite/renamed.go")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := baseRepo(t)
			before := mustVersion(t, root)
			tc.mutate(t, root)
			commitAll(t, root)
			if after := mustVersion(t, root); after == before {
				t.Fatalf("%s and was committed but the version stayed %q", tc.name, before)
			}
		})
	}
}

func TestHarnessVersion_ACommittedFileOutsideTheJudgeSurfaceDoesNotChangeIt(t *testing.T) {
	t.Parallel()
	root := baseRepo(t)
	before := mustVersion(t, root)
	writeFile(t, root, otherFile, "other v2")
	writeFile(t, root, docFile, "doc v2")
	writeFile(t, root, "go/internal/another/new.go", "new")
	writeFile(t, root, "go/go.mod", "module x")
	writeFile(t, root, "go/internal/policy/core.go", "a protected file of the class policy, not audit-verdict")
	writeFile(t, root, "go/internal/lanetimex/other.go", "a sibling folder whose name starts with the name of a metric reader")
	if err := os.Symlink(filepath.Join(root, docFile), filepath.Join(root, "go/internal/acssuite/link.go")); err != nil {
		t.Fatal(err)
	}
	commitAll(t, root)
	if after := mustVersion(t, root); after != before {
		t.Fatalf("a file outside the judge surface changed the version: %q -> %q", before, after)
	}
}

func TestHarnessVersion_TheMetricReadersAreTheRowOfTheSpecTable(t *testing.T) {
	t.Parallel()
	spec, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "architecture", "loop-eval.md"))
	if err != nil {
		t.Fatal(err)
	}
	var row string
	for _, line := range strings.Split(string(spec), "\n") {
		if strings.HasPrefix(line, "| The metric readers |") {
			row = line
		}
	}
	cells := strings.Split(row, "|")
	if len(cells) < 3 {
		t.Fatalf("loop-eval.md has no table row %q", "| The metric readers |")
	}
	var fromSpec []string
	for _, quoted := range strings.Split(cells[2], "`") {
		if dir := strings.TrimSuffix(strings.TrimSpace(quoted), "/"); strings.HasPrefix(dir, "go/") {
			fromSpec = append(fromSpec, dir)
		}
	}
	if !slices.Equal(fromSpec, metricReaderDirs) {
		t.Fatalf("metricReaderDirs = %v, the row of loop-eval.md section 9 names %v: change both together", metricReaderDirs, fromSpec)
	}
}

func TestHarnessVersion_RuntimeStateAndUncommittedFilesNeverCount(t *testing.T) {
	t.Parallel()
	root := baseRepo(t)
	before := mustVersion(t, root)
	writeFile(t, root, runtimeState, `{"cycle":1}`)
	writeFile(t, root, "go/internal/acssuite/untracked.go", "untracked")
	writeFile(t, root, verdictFile, "verdict edited but not committed")
	writeFile(t, root, readerFile, "reader edited but not committed")
	if after := mustVersion(t, root); after != before {
		t.Fatalf("runtime state or an uncommitted edit changed the version: %q -> %q", before, after)
	}
}

func TestHarnessVersion_AnIgnoredRuntimeStateFileNeverCounts(t *testing.T) {
	t.Parallel()
	root := writeRepo(t, map[string]string{verdictFile: "verdict v1", ".gitignore": ".evolve/\n"})
	before := mustVersion(t, root)
	writeFile(t, root, runtimeState, `{"cycle":2}`)
	if after := mustVersion(t, root); after != before {
		t.Fatalf("an ignored runtime state file changed the version: %q -> %q", before, after)
	}
}

func TestHarnessVersion_AFolderThatIsNotARepositoryIsAnError(t *testing.T) {
	t.Parallel()
	if _, err := Of(t.TempDir()); err == nil {
		t.Fatal("a root that is not a git repository must fail the version")
	}
}

func TestHarnessVersion_ARepositoryWithoutACommitIsAnError(t *testing.T) {
	t.Parallel()
	root := gittest.Fixture(t).Dir
	if _, err := Of(root); err == nil {
		t.Fatal("a repository with no commit must fail the version")
	}
}
