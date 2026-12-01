package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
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

func TestMainPlaneFindsTheWorktreeThatHoldsMainFromAnotherWorktree(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t)

	plane, err := MainPlane(context.Background(), h.console)

	want, _ := filepath.EvalSymlinks(h.g.Dir)
	got, _ := filepath.EvalSymlinks(plane)
	if err != nil || got != want {
		t.Fatalf("MainPlane = %q, %v; want the worktree %q that holds main", plane, err, want)
	}
}

type bareHub struct {
	hub     Repo
	mainDir string
	console Repo
}

func newBareHub(t *testing.T) bareHub {
	t.Helper()
	g := gittest.Fixture(t)
	g.Write("base.txt", "base\n")
	g.Git("add", ".")
	g.Git("commit", "-q", "-m", "base")
	root := t.TempDir()
	hubDir := filepath.Join(root, ".repo.git")
	run := func(dir string, args ...string) {
		t.Helper()
		if _, err := SysGit()(context.Background(), dir, "", args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	g.CloneBare(g.Dir, hubDir)
	mainDir := filepath.Join(root, "runtime")
	consoleDir := filepath.Join(root, "console")
	run(hubDir, "worktree", "add", "-q", mainDir, "main")
	run(hubDir, "worktree", "add", "-q", "-b", "console", consoleDir, "main")
	return bareHub{hub: Repo{Dir: hubDir, Git: SysGit()}, mainDir: mainDir, console: Repo{Dir: consoleDir, Git: SysGit()}}
}

func TestMainPlaneOnABareHubFindsTheLinkedWorktreeThatHoldsMain(t *testing.T) {
	t.Parallel()
	h := newBareHub(t)
	want, _ := filepath.EvalSymlinks(h.mainDir)

	for name, repo := range map[string]Repo{"from the bare hub": h.hub, "from a linked worktree": h.console} {
		plane, err := MainPlane(context.Background(), repo)

		got, _ := filepath.EvalSymlinks(plane)
		if err != nil || got != want {
			t.Errorf("%s: MainPlane = %q, %v; want the linked worktree %q and never the bare repository", name, plane, err, want)
		}
	}
}

func TestMainPlaneOnABareHubWithNoWorktreeOnMainHasNoPlane(t *testing.T) {
	t.Parallel()
	h := newBareHub(t)
	if _, err := SysGit()(context.Background(), h.hub.Dir, "", "worktree", "remove", "--force", h.mainDir); err != nil {
		t.Fatal(err)
	}

	plane, err := MainPlane(context.Background(), h.hub)

	if !errors.Is(err, ErrNoPlane) || plane != "" {
		t.Errorf("MainPlane = %q, %v; want ErrNoPlane, because the bare repository holds no checkout of main", plane, err)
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

	if !errors.Is(err, ErrNoPlane) {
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
