package verifylock

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func CallerOf(ctx context.Context) signalcenter.LockCaller {
	tag, _ := ctx.Value(claimTagKey{}).(claimTag)
	return tag.caller
}
