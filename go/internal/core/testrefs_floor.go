package core

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/testrefs"
)

func testrefsFloorFailures(ctx context.Context, in ReviewInput) []string {
	return baselineFloor(ctx, in, baselineFloorSpec{
		name:    "named-test",
		relPath: testrefs.BaselineRelPath,
		hint:    "write the test the doc names or fix the name in the doc",
		check:   testrefs.CheckAgainstBase,
	})
}
