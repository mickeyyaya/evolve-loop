package gccmd

import (
	"context"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

func isolateGCHost(tb testing.TB) {
	tb.Helper()
	prevReapers := InjectedReapers
	InjectedReapers = &Reapers{
		Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{} },
		Sockets:  func(context.Context) swarm.OrphanSocketReport { return swarm.OrphanSocketReport{} },
	}
	prevHost := InjectedProcessHost
	InjectedProcessHost = &ProcessHost{
		List:   func(context.Context) ([]proctree.Process, error) { return nil, nil },
		Signal: func(int, syscall.Signal) error { return nil },
		Sleep:  func(time.Duration) {},
		Alive:  func(int) bool { return false },
	}
	tb.Cleanup(func() {
		InjectedReapers = prevReapers
		InjectedProcessHost = prevHost
	})
}

func gcGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
