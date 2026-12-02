package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

type localHub struct {
	g       *gittest.Repo
	console Repo
	base    string
}

func newLocalHub(t *testing.T) localHub {
	t.Helper()
	g := gittest.Fixture(t)
	g.Write("base.txt", "base\n")
	g.Write(".gitignore", ".evolve/*\n")
	g.Git("add", ".")
	g.Git("commit", "-q", "-m", "base")
	consoleDir := filepath.Join(t.TempDir(), "console")
	g.Git("worktree", "add", "-q", "-b", "console", consoleDir)
	return localHub{g: g, console: Repo{Dir: consoleDir, Git: SysGit()}, base: headOf(g)}
}

func (h localHub) commitOn(t *testing.T, branch, name, body string) string {
	t.Helper()
	run := func(args ...string) string {
		out, err := h.console.Git(context.Background(), h.console.Dir, "", args...)
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(out)
	}
	run("checkout", "-q", "-B", branch, h.base)
	if err := os.WriteFile(filepath.Join(h.console.Dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-q", "-m", "add "+name)
	return run("rev-parse", "HEAD")
}

func TestLocalMainFastForwardFromAnotherWorktreeMovesThePlaneThatHoldsMain(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")

	err := LocalMain{Repo: h.console}.FastForward(context.Background(), tip)

	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); err != nil || got != tip {
		t.Fatalf("FastForward = %v, main = %s; want main moved to %s in the plane that holds it", err, got, tip)
	}
}

func TestLocalMainFastForwardRefusesAPlaneWhoseDirectoryIsGone(t *testing.T) {
	t.Parallel()
	seed := gittest.Fixture(t)
	seed.Write("base.txt", "base\n")
	seed.Git("add", ".")
	seed.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	bare := seed.CloneBare(seed.Dir, filepath.Join(root, ".repo.git"))
	plane, unit := filepath.Join(root, "runtime"), filepath.Join(root, "console")
	bare.Git("worktree", "add", "-q", plane, "main")
	bare.Git("worktree", "add", "-q", "-b", "console", unit, "main")
	if err := os.RemoveAll(plane); err != nil {
		t.Fatal(err)
	}

	err := LocalMain{Repo: Repo{Dir: unit, Git: SysGit()}}.FastForward(context.Background(), sha('a'))

	if !errors.Is(err, mainsource.ErrPlaneMissing) {
		t.Fatalf("FastForward = %v; want mainsource.ErrPlaneMissing and no merge", err)
	}
}

func TestLocalMainHeadReadsTheLocalMainRef(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)

	head, err := LocalMain{Repo: h.console}.Head(context.Background())

	if err != nil || head != h.base {
		t.Fatalf("Head = %q, %v; want %q", head, err, h.base)
	}
}

func TestLocalMainFastForwardMovesCheckedOutWorktree(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")

	if err := (LocalMain{Repo: h.console}).FastForward(context.Background(), tip); err != nil {
		t.Fatalf("FastForward: %v", err)
	}

	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); got != tip {
		t.Errorf("refs/heads/main = %s, want %s", got, tip)
	}
	if _, err := os.Stat(filepath.Join(h.g.Dir, "unit.txt")); err != nil {
		t.Errorf("the worktree that holds main did not get the file: %v", err)
	}
	if status := strings.TrimSpace(h.g.Git("status", "--porcelain")); status != "" {
		t.Errorf("git status --porcelain of the plane = %q, want empty", status)
	}
}

func TestLocalMainFastForwardRefusesMovedBase(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")
	h.g.Write("moved.txt", "moved\n")
	h.g.Git("add", ".")
	h.g.Git("commit", "-q", "-m", "main moved")
	moved := headOf(h.g)

	err := LocalMain{Repo: h.console}.FastForward(context.Background(), tip)

	if err == nil {
		t.Fatal("FastForward of a tip whose base is not the head must fail")
	}
	if got := strings.TrimSpace(h.g.Git("rev-parse", "refs/heads/main")); got != moved {
		t.Errorf("refs/heads/main = %s, want it unmoved at %s", got, moved)
	}
	if _, statErr := os.Stat(filepath.Join(h.g.Dir, "unit.txt")); statErr == nil {
		t.Error("the refused landing wrote a file into the plane")
	}
}

func TestLocalMainFastForwardRefusesATipThatIsNotAFullObjectID(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)

	if err := (LocalMain{Repo: h.console}).FastForward(context.Background(), "main"); err == nil {
		t.Fatal("a ref name is not a tip")
	}
}

func TestLocalMainFastForwardNeedsAWorktreeThatHoldsMain(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)
	tip := h.commitOn(t, "unit", "unit.txt", "unit\n")
	h.g.Git("checkout", "-q", "--detach")

	err := LocalMain{Repo: h.console}.FastForward(context.Background(), tip)

	if !errors.Is(err, mainsource.ErrNoPlane) {
		t.Fatalf("FastForward = %v, want the refusal that no worktree holds main", err)
	}
}

func TestLocalMainFastForwardFailsWhenTheWorktreesCannotBeListed(t *testing.T) {
	t.Parallel()
	notARepo := LocalMain{Repo: Repo{Dir: t.TempDir(), Git: SysGit()}}

	err := notARepo.FastForward(context.Background(), sha('a'))

	var gitErr *GitError
	if !errors.As(err, &gitErr) {
		t.Fatalf("FastForward = %v, want the failure of git worktree list", err)
	}
}

func TestLocalMainHeadFailsWhenTheRefIsAbsent(t *testing.T) {
	t.Parallel()
	g := gittest.Fixture(t)

	if _, err := (LocalMain{Repo: Repo{Dir: g.Dir, Git: SysGit()}}).Head(context.Background()); err == nil {
		t.Fatal("a hub with no main commit has no head")
	}
}
