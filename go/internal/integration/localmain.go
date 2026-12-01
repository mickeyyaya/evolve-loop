package integration

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

const worktreeKey = "worktree "

var ErrNoPlane = errors.New("integration: no worktree holds main, so local main cannot move")

type LocalMain struct {
	Repo Repo
}

func (m LocalMain) Head(ctx context.Context) (string, error) {
	out, err := m.Repo.Git(ctx, m.Repo.Dir, "", "rev-parse", "--verify", branchRef(mainBranch)+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("integration: read local main: %w", err)
	}
	head := strings.TrimSpace(out)
	return head, fullObjectID(head)
}

func (m LocalMain) FastForward(ctx context.Context, tip string) error {
	if err := fullObjectID(tip); err != nil {
		return err
	}
	plane, err := MainPlane(ctx, m.Repo)
	if err != nil {
		return err
	}
	if _, err := m.Repo.Git(ctx, plane, "", "merge", "--ff-only", "--end-of-options", tip); err != nil {
		return fmt.Errorf("integration: fast-forward local main to %s: %w", tip, err)
	}
	return nil
}

func MainPlane(ctx context.Context, repo Repo) (string, error) {
	out, err := repo.Git(ctx, repo.Dir, "", "worktree", "list", "--porcelain")
	if err != nil {
		return "", fmt.Errorf("integration: list the worktrees: %w", err)
	}
	dir := ""
	for _, line := range strings.Split(out, "\n") {
		if path, ok := strings.CutPrefix(line, worktreeKey); ok {
			dir = path
		}
		if strings.TrimSpace(line) == "branch "+branchRef(mainBranch) {
			return dir, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrNoPlane, branchRef(mainBranch))
}
