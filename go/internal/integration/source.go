package integration

import (
	"context"
	"errors"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
)

func (r Repo) ResolveMain(ctx context.Context) (mainsource.Main, error) {
	return mainsource.ResolveWith(ctx, exitCodeGit(r.Git), r.Dir)
}

func exitCodeGit(git GitFunc) mainsource.Git {
	return func(ctx context.Context, dir string, args ...string) (string, int, error) {
		out, err := git(ctx, dir, "", args...)
		var ge *GitError
		if errors.As(err, &ge) && ge.Err == nil {
			return out, ge.Code, nil
		}
		return out, 0, err
	}
}
