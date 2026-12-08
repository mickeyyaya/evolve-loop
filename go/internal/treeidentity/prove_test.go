package treeidentity_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

func runGit(ctx context.Context, dir string, args ...string) (string, int, error) {
	var stdout strings.Builder
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdout = dir, &stdout
	runErr := cmd.Run()
	if exit := new(exec.ExitError); errors.As(runErr, &exit) {
		return stdout.String(), exit.ExitCode(), nil
	}
	return stdout.String(), 0, runErr
}

type repo struct {
	*gittest.Repo
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	fixture := gittest.Fixture(t)
	r := &repo{Repo: fixture, t: t, dir: fixture.Dir}
	r.git("config", "commit.gpgsign", "false")
	return r
}

func (r *repo) git(args ...string) string {
	r.t.Helper()
	return r.Git(args...)
}

func (r *repo) write(rel, body string) {
	r.t.Helper()
	path := filepath.Join(r.dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *repo) commitAll(msg string) string {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
	return r.git("rev-parse", "HEAD")
}

func (r *repo) tree(commit string) string {
	return r.git("rev-parse", commit+"^{tree}")
}

const tenLines = "a1\na2\na3\na4\na5\na6\na7\na8\na9\na10\n"

func baseWithShared(t *testing.T) (*repo, string) {
	t.Helper()
	r := newRepo(t)
	r.write("shared.txt", tenLines)
	r.write("peer/keep.txt", "keep\n")
	return r, r.commitAll("base")
}

func TestTreeIdentity_AnIdenticalRebaseProvesTheComposedTree(t *testing.T) {
	r, base0 := baseWithShared(t)
	r.write("lane.txt", "lane\n")
	lane := r.commitAll("lane")
	r.git("checkout", "-q", "-b", "peer", base0)
	r.write("peer/new.txt", "peer\n")
	base1 := r.commitAll("peer")
	r.git("cherry-pick", lane)
	composed := r.git("rev-parse", "HEAD")

	got := treeidentity.Prove(context.Background(), runGit, r.dir, base0, r.tree(lane), base1, r.tree(composed))

	if got.Result != treeidentity.ProofIdentical || got.Expected != r.tree(composed) {
		t.Fatalf("Prove = %+v, want identical with the composed tree %s", got, r.tree(composed))
	}
	if len(got.ChangePaths) != 1 || got.ChangePaths[0] != "lane.txt" || got.MainPaths != 1 {
		t.Fatalf("paths = %v / %d, want [lane.txt] and 1 moved path", got.ChangePaths, got.MainPaths)
	}
}

func TestTreeIdentity_ASharedPathRefusesACleanMerge(t *testing.T) {
	r, base0 := baseWithShared(t)
	r.write("shared.txt", "a1 lane\n"+strings.TrimPrefix(tenLines, "a1\n"))
	lane := r.commitAll("lane edits the first hunk")
	r.git("checkout", "-q", "-b", "peer", base0)
	r.write("shared.txt", strings.TrimSuffix(tenLines, "a10\n")+"a10 peer\n")
	base1 := r.commitAll("peer edits the last hunk")
	r.git("cherry-pick", lane)
	composed := r.git("rev-parse", "HEAD")

	got := treeidentity.Prove(context.Background(), runGit, r.dir, base0, r.tree(lane), base1, r.tree(composed))

	if got.Result != treeidentity.ProofSharedPaths {
		t.Fatalf("Prove = %+v, want shared-paths: the two hunks merge clean and the composed tree equals the merge, yet the file holds a hunk from main", got)
	}
}

func TestTreeIdentity_AnExtraPathInTheComposedTreeRefuses(t *testing.T) {
	r, base0 := baseWithShared(t)
	r.write("lane.txt", "lane\n")
	lane := r.commitAll("lane")
	r.git("checkout", "-q", "-b", "peer", base0)
	r.write("peer/new.txt", "peer\n")
	base1 := r.commitAll("peer")
	r.git("cherry-pick", lane)
	r.write("stowaway.txt", "not in the audited change\n")
	composed := r.commitAll("composed with an extra path")

	got := treeidentity.Prove(context.Background(), runGit, r.dir, base0, r.tree(lane), base1, r.tree(composed))

	if got.Result != treeidentity.ProofTreeDiffers {
		t.Fatalf("Prove = %+v, want tree-differs", got)
	}
}

func TestTreeIdentity_AGitErrorRefusesTheSkip(t *testing.T) {
	boom := errors.New("index.lock held")
	okAt := func(failing int) treeidentity.Git {
		call := 0
		return func(_ context.Context, _ string, args ...string) (string, int, error) {
			call++
			if call == failing {
				return "", 0, boom
			}
			if args[0] == "merge-tree" {
				return "tree1\n", 0, nil
			}
			return pathListFor(args), 0, nil
		}
	}
	for name, git := range map[string]treeidentity.Git{
		"the change path list":  okAt(1),
		"the main path list":    okAt(2),
		"the merge":             okAt(3),
		"a merge with exit 1":   func(context.Context, string, ...string) (string, int, error) { return "", 1, nil },
		"a merge with no tree":  mergeReturns("\n", 0),
		"a merge with exit 2":   mergeReturns("tree1\n", 2),
		"a path list with exit": func(context.Context, string, ...string) (string, int, error) { return "x.txt\x00", 128, nil },
	} {
		got := treeidentity.Prove(context.Background(), git, "dir", "b0", "t0", "b1", "tree1")
		if got.Result != treeidentity.ProofError || got.Detail == "" {
			t.Errorf("%s: Prove = %+v, want error with a reason", name, got)
		}
		if treeidentity.Decide(got, true, treeidentity.GuardGreen).WouldSkip {
			t.Errorf("%s: a failed git step must never allow the skip", name)
		}
	}
}

func mergeReturns(out string, code int) treeidentity.Git {
	return func(_ context.Context, _ string, args ...string) (string, int, error) {
		if args[0] == "merge-tree" {
			return out, code, nil
		}
		return pathListFor(args), 0, nil
	}
}

func pathListFor(args []string) string {
	if args[len(args)-1] == "b1" {
		return "moved.txt\x00"
	}
	return "x.txt\x00"
}

func TestTreeIdentity_ProveRunsTheThreeGitStepsOnTheNamedObjects(t *testing.T) {
	var calls []string
	git := func(_ context.Context, dir string, args ...string) (string, int, error) {
		calls = append(calls, dir+" "+strings.Join(args, " "))
		if args[0] == "merge-tree" {
			return "tree1\n", 0, nil
		}
		if args[len(args)-1] == "t0" {
			return "a.txt\x00b.txt\x00", 0, nil
		}
		return "c.txt\x00", 0, nil
	}

	got := treeidentity.Prove(context.Background(), git, "wt", "b0", "t0", "b1", "tree1")

	want := []string{
		"wt diff-tree -r --no-renames --name-only -z b0 t0",
		"wt diff-tree -r --no-renames --name-only -z b0 b1",
		"wt merge-tree --write-tree --merge-base=b0^{tree} b1^{tree} t0",
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("git calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	if got.Result != treeidentity.ProofIdentical || len(got.ChangePaths) != 2 || got.MainPaths != 1 {
		t.Fatalf("Prove = %+v", got)
	}
}

func TestDecide_ATreeProofWithoutTheTextProofRefuses(t *testing.T) {
	proof := treeidentity.Proof{Result: treeidentity.ProofIdentical, ChangePaths: []string{"go/internal/a/a.go"}}

	withText := treeidentity.Decide(proof, true, treeidentity.GuardGreen)
	withoutText := treeidentity.Decide(proof, false, treeidentity.GuardGreen)

	if !withText.WouldSkip || withText.ScanScope != treeidentity.ScopeCovered || withText.TreeProof != treeidentity.ProofIdentical {
		t.Fatalf("Decide with both proofs and a covered scope = %+v, want a skip", withText)
	}
	if withoutText.WouldSkip {
		t.Fatalf("Decide without the text proof = %+v, want no skip", withoutText)
	}
}

func TestDecide_OnlyAnIdenticalTreeProofSkips(t *testing.T) {
	for _, result := range []string{treeidentity.ProofSharedPaths, treeidentity.ProofTreeDiffers, treeidentity.ProofError} {
		got := treeidentity.Decide(treeidentity.Proof{Result: result, ChangePaths: []string{"docs/a.md"}}, true, treeidentity.GuardGreen)
		if got.WouldSkip || got.TreeProof != result {
			t.Errorf("Decide(%s) = %+v, want no skip and the proof kept in the record", result, got)
		}
	}
}

func TestDecide_AScopeGapRefusesTheSkipAndNamesTheFirstGapPath(t *testing.T) {
	proof := treeidentity.Proof{Result: treeidentity.ProofIdentical, ChangePaths: []string{"docs/a.md", "go/internal/a/a.go", "go/.apicover-enforce", "go/go.mod"}}

	got := treeidentity.Decide(proof, true, treeidentity.GuardGreen)

	if got.WouldSkip || got.ScanScope != treeidentity.ScopeGap || got.GapPath != "go/.apicover-enforce" {
		t.Fatalf("Decide = %+v, want a gap at go/.apicover-enforce and no skip", got)
	}
}
