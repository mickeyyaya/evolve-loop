package main

import (
	"context"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

func init() {
	gccmd.InjectedReapers = &gccmd.Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{} },
		Sockets:  swarm.ExecReapOrphanSockets,
	}
}
