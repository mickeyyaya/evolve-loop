//go:build integration

package core

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

func TestRunCycleFromPhase_TheBoundLogRunIDIsWrittenIntoTheResumedLease(t *testing.T) {
	t.Parallel()
	repo, ws := initBindingRepo(t, "cycle-7")
	st := &fakeStorage{
		state:      State{LastCycleNumber: 7},
		cycleState: CycleState{CycleID: 7, RunID: "resumed-run", WorkspacePath: ws},
	}
	release := runlease.BindLogRun(runsDirOf(repo), requestLogRunID)
	defer release()
	o := NewOrchestrator(st, &fakeLedger{}, buildRunners(nil))

	if _, err := o.RunCycleFromPhase(context.Background(),
		CycleRequest{ProjectRoot: repo},
		&ResumePoint{Phase: string(PhaseAudit), CycleID: 7}); err != nil {
		t.Fatalf("RunCycleFromPhase: %v", err)
	}

	lease, ok, err := runlease.Read(ws)
	if err != nil || !ok || lease.RunID != "resumed-run" || lease.LogRunID != requestLogRunID {
		t.Fatalf("lease on disk = (%+v, %v, %v), want run resumed-run linked to log run %q", lease, ok, err, requestLogRunID)
	}
}
