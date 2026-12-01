package core

import (
	"context"
	"testing"
)

func TestRepairRound_RebuildsInTheWorktreeOfTheFirstBuild(t *testing.T) {
	t.Parallel()
	runners := buildRunners(nil)
	ar := &findingsAuditRunner{t: t}
	runners[PhaseAudit] = ar
	worktree := &fakeWorktree{path: t.TempDir()}
	o := NewOrchestrator(&fakeStorage{state: State{LastCycleNumber: 0}}, &fakeLedger{}, runners, WithWorktreeProvisioner(worktree))

	if _, err := o.RunCycle(context.Background(), CycleRequest{ProjectRoot: t.TempDir()}); err != nil {
		t.Fatalf("RunCycle: %v", err)
	}

	builds := runners[PhaseBuild].(*fakeRunner).requests
	if ar.runs < 2 || len(builds) < 2 {
		t.Fatalf("audit ran %d times and build %d times, want a repair round", ar.runs, len(builds))
	}
	if len(worktree.createdCycles) != 1 {
		t.Errorf("worktree created %d times, want 1: a repair round must not provision a new tree", len(worktree.createdCycles))
	}
	for i, req := range builds {
		if req.Worktree != worktree.path {
			t.Errorf("build dispatch %d ran in %q, want the one worktree %q", i, req.Worktree, worktree.path)
		}
	}
}
