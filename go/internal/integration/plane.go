package integration

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/mainsource"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

type PlaneSyncFunc func(ctx context.Context) (SyncOutcome, error)

func (f PlaneSyncFunc) Sync(ctx context.Context) (SyncOutcome, error) { return f(ctx) }

func PlaneOf(repo Repo, main mainsource.Main) PlaneSync {
	return PlaneSyncFunc(func(ctx context.Context) (SyncOutcome, error) {
		if main.Source == policy.MainSourceLocal {
			return SyncCurrent, nil
		}
		return SyncToOrigin(ctx, repo)
	})
}
