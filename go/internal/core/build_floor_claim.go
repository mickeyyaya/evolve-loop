package core

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func LockClaimContext(ctx context.Context, in ReviewInput, caller signalcenter.LockCaller, signals *signalcenter.Center) context.Context {
	tree := ""
	if in.Worktree != "" {
		tree, _ = worktreeTreeDigest(ctx, in.Worktree)
	}
	return verifylock.WithSignals(verifylock.WithCaller(ctx, caller, tree), signals)
}
