package main

import (
	"io"
	"os"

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
		TempRoot:             os.TempDir(),
	}
}

func runGC(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return gccmd.Run(args, stdin, stdout, stderr, gcDeps())
}

func init() {
	registerVerb(subcommand{Name: "gc", Summary: "Release the sessions, processes, worktrees and run dirs of finished cycles", Group: "setup", Run: runGC})
}
