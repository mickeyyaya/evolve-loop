package gitexec_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gitexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/treestate"
)

func recordingEnv(got *[]string) func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
	return func(_ context.Context, _, _ string, _, env []string, _ io.Reader, _, _ io.Writer) (int, error) {
		*got = env
		return 0, nil
	}
}

func locksValues(env []string) []string {
	var v []string
	for _, kv := range env {
		if strings.HasPrefix(kv, "GIT_OPTIONAL_LOCKS=") {
			v = append(v, kv)
		}
	}
	return v
}

func TestGit_ReadVerbsRunWithOptionalLocksOff(t *testing.T) {
	cases := []struct {
		args []string
		off  bool
	}{
		{[]string{"diff", "HEAD", "--name-only"}, true},
		{[]string{"status", "--porcelain"}, true},
		{[]string{"ls-files", "-z"}, true},
		{[]string{"rev-parse", "HEAD"}, true},
		{[]string{"merge-tree", "a", "b"}, true},
		{[]string{"log", "-1"}, true},
		{[]string{"show", "HEAD"}, true},
		{[]string{"cat-file", "-p", "HEAD"}, true},
		{[]string{"for-each-ref"}, true},
		{[]string{"merge-base", "a", "b"}, true},
		{[]string{"rev-list", "HEAD"}, true},
		{[]string{"ls-tree", "HEAD"}, true},
		{[]string{"describe"}, true},
		{[]string{"name-rev", "HEAD"}, true},
		{[]string{"-C", "dir", "diff", "HEAD"}, true},
		{[]string{"-c", "k=v", "-C", "dir", "status"}, true},
		{[]string{"add", "-A"}, false},
		{[]string{"checkout", "x"}, false},
		{[]string{"reset", "--hard"}, false},
		{[]string{"stash", "push"}, false},
		{[]string{"commit", "-m", "x"}, false},
		{[]string{"update-index", "--refresh"}, false},
		{[]string{"read-tree", "HEAD"}, false},
		{[]string{"merge", "x"}, false},
		{[]string{"rebase", "x"}, false},
		{[]string{"worktree", "add", "p"}, false},
		{[]string{"apply", "p"}, false},
		{[]string{"-C", "dir", "add", "x"}, false},
	}
	for _, c := range cases {
		var env []string
		g := gitexec.Git{Exec: recordingEnv(&env)}
		if _, _, _, err := g.Capture(context.Background(), c.args...); err != nil {
			t.Fatal(err)
		}
		got := locksValues(env)
		if c.off && (len(got) != 1 || got[0] != "GIT_OPTIONAL_LOCKS=0") {
			t.Errorf("%v: locks env = %v, want exactly GIT_OPTIONAL_LOCKS=0", c.args, got)
		}
		if !c.off && len(got) != 0 {
			t.Errorf("%v: locks env = %v, want none", c.args, got)
		}
	}
}

func TestGit_ReadVerbReplacesExistingOptionalLocksAndKeepsEnv(t *testing.T) {
	var seen []string
	g := gitexec.Git{Exec: func(_ context.Context, _, _ string, _, e []string, _ io.Reader, _, _ io.Writer) (int, error) {
		seen = e
		return 0, nil
	}}
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	t.Setenv("KEEP_GITEXEC_TEST", "1")
	if _, err := g.Output(context.Background(), "status"); err != nil {
		t.Fatal(err)
	}
	if got := locksValues(seen); len(got) != 1 || got[0] != "GIT_OPTIONAL_LOCKS=0" {
		t.Errorf("locks = %v", got)
	}
	if !slices.Contains(seen, "KEEP_GITEXEC_TEST=1") {
		t.Error("the rest of the environment was dropped")
	}
}

func TestGit_ReadVerbsOnAStatDirtyIndexNeverRewriteItOrTakeTheLock(t *testing.T) {
	for _, args := range [][]string{
		{"status", "--porcelain"},
		{"diff", "--name-only", "-z"},
		{"diff", "4b825dc642cb6eb9a060e54bf8d69288fbee4904", "--name-only", "-z"},
		{"diff", "--cached", "--name-only", "-z"},
		{"-c", "core.quotePath=false", "diff", "--no-color", "--staged"},
		{"ls-files", "--others", "--exclude-standard", "-z"},
	} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			r, index := statDirtyIndexRepo(t)
			t.Setenv("GIT_OPTIONAL_LOCKS", "1")
			before, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, _, err := gitexec.Default(r.Dir).Capture(context.Background(), args...); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(index)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Fatalf("%v rewrote the index, so it took index.lock", args)
			}
			if _, err := os.Stat(index + ".lock"); err == nil {
				t.Fatalf("%v left index.lock behind", args)
			}
		})
	}
}

func TestGit_DiffRunsOnAPrivateIndexCopy(t *testing.T) {
	r, index := statDirtyIndexRepo(t)
	var diffEnv []string
	g := gitexec.Git{Dir: r.Dir, Exec: func(c context.Context, n, d string, a, e []string, in io.Reader, o, w io.Writer) (int, error) {
		if a[0] == "diff" {
			diffEnv = e
			return 0, nil
		}
		return gitexec.Default(d).Exec(c, n, d, a, e, in, o, w)
	}}
	if _, _, _, err := g.Capture(context.Background(), "diff", "--name-only"); err != nil {
		t.Fatal(err)
	}
	var idx string
	for _, kv := range diffEnv {
		if strings.HasPrefix(kv, "GIT_INDEX_FILE=") {
			idx = strings.TrimPrefix(kv, "GIT_INDEX_FILE=")
		}
	}
	if idx == "" || idx == index {
		t.Fatalf("diff ran on index %q, want a private copy of %q", idx, index)
	}
	if _, err := os.Stat(idx); err == nil {
		t.Errorf("scratch index %q was not removed", idx)
	}
}

func scratchEnvOf(t *testing.T, args ...string) (diffEnv []string, diffCalls int) {
	t.Helper()
	g := gitexec.Git{Dir: t.TempDir(), Exec: func(_ context.Context, _, _ string, a, e []string, _ io.Reader, o, _ io.Writer) (int, error) {
		if a[0] == "diff" {
			diffEnv = e
			diffCalls++
			return 0, nil
		}
		return 128, nil
	}}
	if _, _, _, err := g.Capture(context.Background(), args...); err != nil {
		t.Fatal(err)
	}
	return diffEnv, diffCalls
}

func hasKey(env []string, key string) bool {
	return slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, key+"=") })
}

func TestGit_DiffFallsBackToTheRealIndexWhenItCannotBeLocated(t *testing.T) {
	env, calls := scratchEnvOf(t, "diff", "--name-only")
	if calls != 1 || hasKey(env, "GIT_INDEX_FILE") {
		t.Errorf("diff calls=%d GIT_INDEX_FILE set=%v, want one plain call", calls, hasKey(env, "GIT_INDEX_FILE"))
	}
	if got := locksValues(env); len(got) != 1 || got[0] != "GIT_OPTIONAL_LOCKS=0" {
		t.Errorf("locks = %v", got)
	}
}

func TestGit_DiffNoIndexAndPresetIndexFileKeepTheirIndex(t *testing.T) {
	env, _ := scratchEnvOf(t, "diff", "--no-index", "a", "b")
	if hasKey(env, "GIT_INDEX_FILE") {
		t.Error("--no-index must not get a scratch index")
	}
	t.Setenv("GIT_INDEX_FILE", "/preset/index")
	env, _ = scratchEnvOf(t, "diff")
	if !slices.Contains(env, "GIT_INDEX_FILE=/preset/index") {
		t.Error("a preset GIT_INDEX_FILE must be kept")
	}
}

func TestGit_NoIndexDiffInARepoKeepsTheRealIndex(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var diffEnv []string
	g := gitexec.Git{Dir: dir, Exec: func(_ context.Context, _, _ string, _, e []string, _ io.Reader, _, _ io.Writer) (int, error) {
		diffEnv = e
		return 0, nil
	}}
	if _, _, _, err := g.Capture(context.Background(), "diff", "--no-index", "a", "b"); err != nil {
		t.Fatal(err)
	}
	if hasKey(diffEnv, "GIT_INDEX_FILE") {
		t.Error("--no-index in a repo must not get a private index")
	}
}

func TestSubcommandIndex_EveryOptionThatTakesAValue(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"none", nil, -1},
		{"bare", []string{"diff"}, 0},
		{"-c two args", []string{"-c", "k=v", "diff"}, 2},
		{"-C two args", []string{"-C", "dir", "diff"}, 2},
		{"--git-dir two args", []string{"--git-dir", "/x", "diff"}, 2},
		{"--work-tree two args", []string{"--work-tree", "/x", "diff"}, 2},
		{"--namespace two args", []string{"--namespace", "n", "diff"}, 2},
		{"--super-prefix two args", []string{"--super-prefix", "p", "diff"}, 2},
		{"--config-env two args", []string{"--config-env", "k=E", "diff"}, 2},
		{"--git-dir one arg", []string{"--git-dir=/x", "diff"}, 1},
		{"--work-tree one arg", []string{"--work-tree=/x", "diff"}, 1},
		{"--namespace one arg", []string{"--namespace=n", "diff"}, 1},
		{"--super-prefix one arg", []string{"--super-prefix=p", "diff"}, 1},
		{"--config-env one arg", []string{"--config-env=k=E", "diff"}, 1},
		{"production -c", []string{"-c", "core.quotePath=false", "diff", "--name-only", "HEAD"}, 2},
		{"production -C", []string{"-C", "dir", "diff", "--numstat", "HEAD"}, 2},
		{"only options", []string{"--no-pager", "-p"}, -1},
		{"value option last", []string{"-C"}, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := gitexec.SubcommandIndex(c.args); got != c.want {
				t.Fatalf("SubcommandIndex(%v) = %d, want %d", c.args, got, c.want)
			}
		})
	}
}

func TestGit_DiffFallsBackWhenTheIndexFileIsMissing(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	var diffEnv []string
	g := gitexec.Git{Dir: dir, Exec: func(_ context.Context, _, _ string, a, e []string, _ io.Reader, _, _ io.Writer) (int, error) {
		diffEnv = e
		return 0, nil
	}}
	if _, _, _, err := g.Capture(context.Background(), "diff"); err != nil {
		t.Fatal(err)
	}
	if hasKey(diffEnv, "GIT_INDEX_FILE") {
		t.Error("a missing index file must fall back to the plain call")
	}
}

func TestGit_DiffStartsExactlyOneGitProcess(t *testing.T) {
	r, _ := statDirtyIndexRepo(t)
	var calls [][]string
	g := gitexec.Git{Dir: r.Dir, Exec: func(c context.Context, n, d string, a, e []string, in io.Reader, o, w io.Writer) (int, error) {
		calls = append(calls, a)
		return gitexec.Default(d).Exec(c, n, d, a, e, in, o, w)
	}}
	if _, _, _, err := g.Capture(context.Background(), "diff", "--name-only"); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("git starts = %v, want exactly one", calls)
	}
}

func TestGit_DiffInALinkedWorktreeNeverRewritesItsIndexOrTakesTheLock(t *testing.T) {
	r, _ := statDirtyIndexRepo(t)
	r.Git("commit", "-q", "-m", "base")
	wt := filepath.Join(t.TempDir(), "lane")
	r.Git("worktree", "add", "-q", "-b", "lane", wt)
	file := filepath.Join(wt, "tracked.txt")
	past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
	index := strings.TrimSpace(r.Git("-C", wt, "rev-parse", "--path-format=absolute", "--git-path", "index"))
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_OPTIONAL_LOCKS", "1")
	if _, _, _, err := gitexec.Default(wt).Capture(context.Background(), "diff", "--name-only", "HEAD"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("diff rewrote the linked worktree index")
	}
	if _, err := os.Stat(index + ".lock"); err == nil {
		t.Fatal("diff left index.lock behind")
	}
}

func TestGit_DiffOutsideARepoPrintsNoExtraWarning(t *testing.T) {
	_, stderr, _, err := gitexec.Git{Dir: t.TempDir(), Exec: gitexec.Default("").Exec}.Capture(context.Background(), "diff", "--name-only")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(stderr, "Not a git repository") > 1 {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestGit_OptionsWithValuesAreSkippedWhenFindingTheVerb(t *testing.T) {
	for _, args := range [][]string{
		{"--git-dir=/x", "status"},
		{"--git-dir", "/x", "--work-tree", "/y", "log"},
		{"--no-pager", "-C", "d", "-c", "a=b", "ls-files"},
		{"--namespace", "x", "status"},
	} {
		var env []string
		g := gitexec.Git{Exec: recordingEnv(&env)}
		if _, _, _, err := g.Capture(context.Background(), args...); err != nil {
			t.Fatal(err)
		}
		if got := locksValues(env); len(got) != 1 {
			t.Errorf("%v: locks = %v", args, got)
		}
	}
	var env []string
	g := gitexec.Git{Exec: recordingEnv(&env)}
	if _, _, _, err := g.Capture(context.Background(), "-C", "d"); err != nil {
		t.Fatal(err)
	}
	if got := locksValues(env); len(got) != 0 {
		t.Errorf("no verb: locks = %v", got)
	}
}

func TestGit_DiffFallsBackWhenNoScratchDirectoryCanBeMade(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "absent"))
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "index"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var diffEnv []string
	g := gitexec.Git{Dir: dir, Exec: func(_ context.Context, _, _ string, a, e []string, _ io.Reader, _, _ io.Writer) (int, error) {
		diffEnv = e
		return 0, nil
	}}
	if _, _, _, err := g.Capture(context.Background(), "diff"); err != nil {
		t.Fatal(err)
	}
	if hasKey(diffEnv, "GIT_INDEX_FILE") {
		t.Error("no scratch directory must fall back to the plain call")
	}
}

func TestReadVerbsLockFree_NilRunnerStaysNil(t *testing.T) {
	if gitexec.ReadVerbsLockFree(nil) != nil {
		t.Error("a nil runner must stay nil")
	}
}

func indexSnapshot(t *testing.T, index string) ([]byte, time.Time) {
	t.Helper()
	info, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	return data, info.ModTime()
}

func TestGit_DiffWithLeadingOptionsNeverRewritesTheIndexOrTakesTheLock(t *testing.T) {
	shapes := map[string]func(dir string) []string{
		"config option first": func(string) []string {
			return []string{"-c", "core.quotePath=false", "diff", "--name-only", "HEAD"}
		},
		"dir option first": func(dir string) []string {
			return []string{"-C", dir, "diff", "--numstat", "HEAD"}
		},
		"pinned prefix": func(string) []string { return treestate.DiffArgs("HEAD") },
	}
	for shapeName, shape := range shapes {
		for _, linked := range []bool{false, true} {
			name := shapeName + " plain"
			if linked {
				name = shapeName + " linked"
			}
			t.Run(name, func(t *testing.T) {
				r, _ := statDirtyIndexRepo(t)
				r.Git("commit", "-q", "-m", "base")
				dir := r.Dir
				if linked {
					dir = filepath.Join(t.TempDir(), "lane")
					r.Git("worktree", "add", "-q", "-b", "lane", dir)
				}
				past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
				if err := os.Chtimes(filepath.Join(dir, "tracked.txt"), past, past); err != nil {
					t.Fatal(err)
				}
				index := strings.TrimSpace(r.Git("-C", dir, "rev-parse", "--path-format=absolute", "--git-path", "index"))
				before, beforeTime := indexSnapshot(t, index)
				t.Setenv("GIT_OPTIONAL_LOCKS", "1")
				launchDir := dir
				if shapeName == "dir option first" {
					launchDir = t.TempDir()
				}
				if _, _, _, err := gitexec.Default(launchDir).Capture(context.Background(), shape(dir)...); err != nil {
					t.Fatal(err)
				}
				after, afterTime := indexSnapshot(t, index)
				if !bytes.Equal(before, after) || !beforeTime.Equal(afterTime) {
					t.Fatal("diff rewrote the index")
				}
				if _, err := os.Stat(index + ".lock"); err == nil {
					t.Fatal("diff left index.lock behind")
				}
			})
		}
	}
}
