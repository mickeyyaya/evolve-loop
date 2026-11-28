package main

import (
	"context"
	"fmt"
	"io"
	"syscall"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

func sweepSealedCycleGC(cfg loopConfig, cycle int, stderr io.Writer) {
	in, mode, ok := loopGCMode(cfg, stderr)
	if !ok || mode != "enforce" || cfg.ProjectRoot == "" {
		return
	}
	host := gccmd.Processes()
	opts := worktreeGCOptions(cfg.ProjectRoot, cfg.EvolveDir, in.Policy.Worktrees, stderr)
	opts.PidAlive = host.Alive
	opts.LeaseTTL = runlease.DefaultTTL
	rep := gc.SweepSealedCycle(context.Background(), opts, cycle, func(pid int) error { return host.Signal(pid, syscall.SIGTERM) })
	fmt.Fprintf(stderr, "[gc] sealed cycle %d: %s\n", cycle, rep.Summary())
}
