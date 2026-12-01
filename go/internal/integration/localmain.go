package integration

import (
	"context"
	"fmt"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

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
	plane, err := mainsource.Plane(ctx, planeGit(m.Repo.Git), m.Repo.Dir)
	if err != nil {
		return err
	}
	if _, err := m.Repo.Git(ctx, plane, "", "merge", "--ff-only", "--end-of-options", tip); err != nil {
		return fmt.Errorf("integration: fast-forward local main to %s: %w", tip, err)
	}
	return nil
}

func planeGit(git GitFunc) mainsource.Git {
	return func(ctx context.Context, dir string, args ...string) (string, int, error) {
		out, err := git(ctx, dir, "", args...)
		return out, 0, err
	}
}
