package mainsource

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParseWorktreesKeepsThePathTheBranchAndThePrunableFlag(t *testing.T) {
	t.Parallel()
	out := strings.Join([]string{
		"worktree /hub/.repo.git", "bare", "",
		"worktree /hub/runtime", "HEAD aaaa", "branch refs/heads/main", "prunable gitdir file points to non-existent location", "",
		"worktree /hub/detached", "HEAD bbbb", "detached", "locked rebuild", "",
		"worktree /hub/console", "HEAD cccc", "branch refs/heads/console", "",
	}, "\n")

	got := ParseWorktrees(out)

	want := []Worktree{
		{Path: "/hub/.repo.git", Bare: true},
		{Path: "/hub/runtime", Branch: "refs/heads/main", Prunable: true},
		{Path: "/hub/detached"},
		{Path: "/hub/console", Branch: "refs/heads/console"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseWorktrees = %+v; want %+v", got, want)
	}
}

func TestParseWorktreesOfAnEmptyListIsEmpty(t *testing.T) {
	t.Parallel()
	if got := ParseWorktrees(""); len(got) != 0 {
		t.Fatalf("ParseWorktrees(\"\") = %+v; want none", got)
	}
}

func TestPlaneOnABareHubFindsTheLinkedWorktreeThatHoldsMain(t *testing.T) {
	t.Parallel()
	h := newScratchHub(t)

	for name, dir := range map[string]string{"from the bare hub": h.bare.Dir, "from a linked worktree": h.unit} {
		plane, err := Plane(context.Background(), SysGit(), dir)

		if err != nil || !sameDir(t, plane, h.plane) {
			t.Errorf("%s: Plane = %q, %v; want %q and never the bare repository", name, plane, err, h.plane)
		}
	}
}

func TestPlaneWithNoWorktreeOnMainHasNoPlane(t *testing.T) {
	t.Parallel()
	h := newScratchHub(t)
	h.bare.Git("worktree", "remove", "--force", h.plane)

	plane, err := Plane(context.Background(), SysGit(), h.bare.Dir)

	if !errors.Is(err, ErrNoPlane) || plane != "" {
		t.Fatalf("Plane = %q, %v; want ErrNoPlane", plane, err)
	}
}

func TestPlaneFailsWhenGitCannotListTheWorktrees(t *testing.T) {
	t.Parallel()
	failing := Git(func(context.Context, string, ...string) (string, int, error) { return "", 128, nil })

	_, err := Plane(context.Background(), failing, t.TempDir())

	if err == nil || errors.Is(err, ErrNoPlane) {
		t.Fatalf("err = %v; want the list failure", err)
	}
}

func TestSetHubDeclarationRefusesAnyValueButGitHubAndLocal(t *testing.T) {
	t.Parallel()
	h := newScratchHub(t)

	for _, bad := range []string{"", "origin", "LOCAL"} {
		if err := SetHubDeclaration(context.Background(), SysGit(), h.unit, bad); err == nil {
			t.Errorf("value %q was accepted", bad)
		}
	}
	if got := h.hubValues(); got != "" {
		t.Fatalf("hub values = %q after only refusals", got)
	}
	if err := SetHubDeclaration(context.Background(), SysGit(), h.unit, "local"); err != nil {
		t.Fatal(err)
	}
	if err := SetHubDeclaration(context.Background(), SysGit(), h.unit, "github"); err != nil {
		t.Fatal(err)
	}
	if got := h.hubValues(); got != "github" {
		t.Fatalf("hub values = %q; want one value, replaced", got)
	}
}
