package main

import (
	"io"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
)

func gcDeps() gccmd.Deps {
	return gccmd.Deps{
		PrintVerbJSON:        printVerbJSON,
		RootWarner:           rootWarner,
		Getwd:                processGetwd,
		PlanRunDirGC:         planRunDirGC,
		WorktreeGCOptions:    worktreeGCOptions,
		DevWorktreeGCOptions: devWorktreeGCOptions,
		LastCycleNumber:      readLastCycleNumber,
		PlanStaleLanes:       gcPlanStaleLanes,
		RemoveStaleLane:      gcRemoveStaleLane,
	}
}

func runGC(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return gccmd.Run(args, stdin, stdout, stderr, gcDeps())
}
