package integration

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

const planeLockWait = 2 * time.Minute

type LocalMain struct {
	Repo     Repo
	Lock     func(path string) (release func(), err error)
	LockWait time.Duration
}

func (m LocalMain) lockPlane(path string) (func(), error) {
	if m.Lock != nil {
		return m.Lock(path)
	}
	wait := m.LockWait
	if wait <= 0 {
		wait = planeLockWait
	}
	return flock.LockWithin(path, wait, func() {})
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
	release, err := m.lockPlane(flock.ShipLockPath(plane))
	if err != nil {
		return fmt.Errorf("integration: lock the plane %s: %w", plane, err)
	}
	defer release()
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
