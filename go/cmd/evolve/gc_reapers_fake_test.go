package main

import (
	"context"
	"regexp"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

var testFolderSocketDirRE = regexp.MustCompile(`/Test[^/]*/\d{3}(/|$)`)

func testFolderSocketReaper(ctx context.Context) swarm.OrphanSocketReport {
	if !testFolderSocketDirRE.MatchString(bridge.TmuxSocketDir()) {
		return swarm.OrphanSocketReport{}
	}
	return swarm.ReapOrphanSockets(ctx, swarm.ExecListBridgeSockets, swarm.ExecPidAlive, swarm.ExecKillServer)
}

func testBinaryReapers() *gccmd.Reapers {
	return &gccmd.Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{} },
		Sockets:  testFolderSocketReaper,
	}
}

func init() {
	gccmd.InjectedReapers = testBinaryReapers()
}
