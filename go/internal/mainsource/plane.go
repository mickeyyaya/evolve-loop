package mainsource

import (
	"context"
	"fmt"
	"os"
	"strings"
)

const (
	worktreeLine = "worktree "
	branchLine   = "branch "
	prunableLine = "prunable"
	bareLine     = "bare"
)

type Worktree struct {
	Path     string
	Branch   string
	Prunable bool
	Bare     bool
}

func ParseWorktrees(out string) []Worktree {
	var list []Worktree
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		switch {
		case strings.HasPrefix(line, worktreeLine):
			list = append(list, Worktree{Path: strings.TrimPrefix(line, worktreeLine)})
		case len(list) == 0:
		case strings.HasPrefix(line, branchLine):
			list[len(list)-1].Branch = strings.TrimPrefix(line, branchLine)
		case line == bareLine:
			list[len(list)-1].Bare = true
		case line == prunableLine || strings.HasPrefix(line, prunableLine+" "):
			list[len(list)-1].Prunable = true
		}
	}
	return list
}

func (w Worktree) holdsMain() bool { return w.Branch == localMainRef }

func (w Worktree) missing() bool {
	if w.Prunable {
		return true
	}
	info, err := os.Stat(w.Path)
	return err != nil || !info.IsDir()
}

func listWorktrees(ctx context.Context, git Git, dir string) ([]Worktree, error) {
	out, code, err := git(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("mainsource: list the worktrees: %w", err)
	}
	if code != 0 {
		return nil, fmt.Errorf("mainsource: list the worktrees: git exit %d", code)
	}
	return ParseWorktrees(out), nil
}

func planeOf(list []Worktree) (Worktree, bool) {
	for _, w := range list {
		if w.holdsMain() {
			return w, true
		}
	}
	return Worktree{}, false
}

func Plane(ctx context.Context, git Git, dir string) (string, error) {
	list, err := listWorktrees(ctx, git, dir)
	if err != nil {
		return "", err
	}
	plane, ok := planeOf(list)
	switch {
	case !ok:
		return "", fmt.Errorf("%w: %s", ErrNoPlane, localMainRef)
	case plane.missing():
		return "", fmt.Errorf("%w: %s", ErrPlaneMissing, plane.Path)
	}
	return plane.Path, nil
}
