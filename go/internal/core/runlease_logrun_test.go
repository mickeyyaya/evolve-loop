package core

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

const requestLogRunID = "20261209T101500Z"

func runsDirOf(projectRoot string) string {
	return filepath.Join(projectRoot, ".evolve", "runs")
}

func TestRunCycle_TheBoundLogRunIDIsWrittenIntoTheLeaseOnDisk(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	release := runlease.BindLogRun(runsDirOf(root), requestLogRunID)
	defer release()
	o := NewOrchestrator(&fakeStorage{state: State{LastCycleNumber: 9}}, &fakeLedger{}, buildRunners(nil))

	res, err := o.RunCycle(context.Background(), CycleRequest{ProjectRoot: root, GoalHash: "g"})
	if err != nil {
		t.Fatalf("RunCycle: %v", err)
	}

	lease, ok, err := runlease.Read(RunWorkspacePath(root, res.Cycle))
	if err != nil || !ok || lease.RunID == "" || lease.LogRunID != requestLogRunID {
		t.Fatalf("lease on disk = (%+v, %v, %v), want the cycle's run id and log run id %q", lease, ok, err, requestLogRunID)
	}
	if got := runlease.RunsForLog(runsDirOf(root), requestLogRunID); !slices.Equal(got, []string{lease.RunID}) {
		t.Errorf("RunsForLog = %v, want [%s]", got, lease.RunID)
	}
}

func TestRunCycle_ALogRunBoundForAnotherRunsDirWritesAnUnlinkedLease(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	release := runlease.BindLogRun(runsDirOf(t.TempDir()), requestLogRunID)
	defer release()
	o := NewOrchestrator(&fakeStorage{state: State{LastCycleNumber: 9}}, &fakeLedger{}, buildRunners(nil))

	res, err := o.RunCycle(context.Background(), CycleRequest{ProjectRoot: root, GoalHash: "g"})
	if err != nil {
		t.Fatalf("RunCycle: %v", err)
	}

	lease, ok, err := runlease.Read(RunWorkspacePath(root, res.Cycle))
	if err != nil || !ok || lease.RunID == "" || lease.LogRunID != "" {
		t.Fatalf("lease on disk = (%+v, %v, %v), want the cycle's run id and no log run id", lease, ok, err)
	}
	if got := runlease.RunsForLog(runsDirOf(root), requestLogRunID); len(got) != 0 {
		t.Errorf("RunsForLog = %v, want nothing for a log run that no lease names", got)
	}
}
