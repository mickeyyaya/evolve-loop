package core

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/docrefs"
)

func docrefsFloorFailures(ctx context.Context, in ReviewInput) []string {
	return baselineFloor(ctx, in, baselineFloorSpec{
		name:    "doc citation",
		relPath: docrefs.BaselineRelPath,
		hint:    "fix the cite, link or anchor in the doc",
		check:   docrefs.CheckAgainstBase,
	})
}
