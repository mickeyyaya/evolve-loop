//go:build acs

package cycle2846

import (
	"context"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	gcPkg      = "./internal/gc"
	gccmdPkg   = "./internal/cli/gccmd"
	project    = "/work/project"
	finished   = "01R/1700/build/p999n1"
	live       = "01R/1800/build/p4242n1"
	liveOwner  = 4242
	finishedID = 9101
	liveID     = 9102
	plainCatID = 9103
	concatID   = 9104
)

func reader(pid, ppid int, comm, lease string) proctree.Process {
	env := map[string]string{gc.ProjectRootEnvKey: project}
	if lease != "" {
		env[ipcenv.DispatchIDKey] = lease
	}
	return proctree.Process{Pid: pid, Ppid: ppid, Comm: comm, Args: []string{comm}, Started: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Env: env}
}

func table() []proctree.Process {
	return []proctree.Process{
		reader(finishedID, 1, "cat", finished),
		reader(liveID, 1, "cat", live),
		reader(plainCatID, 1, "cat", ""),
		reader(concatID, 1, "concat", finished),
	}
}

func options() gc.DispatchProcessOptions {
	return gc.DispatchProcessOptions{ProjectRoot: project, PidAlive: func(pid int) bool { return pid == liveOwner }, Now: time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)}
}

type host struct {
	table []proctree.Process
	sent  []int
}

func (h *host) reaper() proctree.Reaper {
	return proctree.Reaper{
		List: func(context.Context) ([]proctree.Process, error) {
			var out []proctree.Process
			for _, p := range h.table {
				if !slices.Contains(h.sent, p.Pid) {
					out = append(out, p)
				}
			}
			return out, nil
		},
		Signal: func(pid int, _ syscall.Signal) error {
			h.sent = append(h.sent, pid)
			return nil
		},
		Sleep: func(time.Duration) {},
	}
}

func TestC2846_001_GCStopsByPidACatOfPpidOneWhoseSeatLeaseIsFinished(t *testing.T) {
	h := &host{table: table()}
	rep := gc.ReapSeatPipeReaders(context.Background(), h.reaper(), options())
	var stopped []int
	for _, p := range rep.Stopped {
		stopped = append(stopped, p.Pid)
	}
	if want := []int{finishedID}; !slices.Equal(h.sent, want) || !slices.Equal(stopped, want) {
		t.Errorf("signals=%v stopped=%v, want exactly pid %d", h.sent, stopped, finishedID)
	}
	nonOrphan := table()
	nonOrphan[0].Ppid = 4321
	plan := gc.PlanSeatPipeReaders(nonOrphan, options())
	for _, p := range plan.Stop {
		if p.Pid == finishedID {
			t.Errorf("a cat whose parent is not init is planned for a stop: pid %d", p.Pid)
		}
	}
}

func TestC2846_002_GCNeverSelectsAProcessByNameOnlyOrByANamePattern(t *testing.T) {
	h := &host{table: table()}
	rep := gc.ReapSeatPipeReaders(context.Background(), h.reaper(), options())
	for _, pid := range []int{plainCatID, concatID} {
		if slices.Contains(h.sent, pid) {
			t.Errorf("pid %d was signalled: an unrelated cat or a name near cat is never selected", pid)
		}
		for _, p := range rep.Stopped {
			if p.Pid == pid {
				t.Errorf("pid %d is reported stopped: an unrelated cat or a name near cat is never selected", pid)
			}
		}
	}
	otherProgram := []proctree.Process{reader(9201, 1, "node", finished), reader(9202, 1, "tail", finished)}
	if plan := gc.PlanSeatPipeReaders(otherProgram, options()); len(plan.Stop) != 0 {
		t.Errorf("a program that is not a cat with a finished lease is planned for a stop: %v", plan.Stop)
	}
}

func TestC2846_003_GCLeavesTheReaderOfALiveSeatAlone(t *testing.T) {
	h := &host{table: table()}
	rep := gc.ReapSeatPipeReaders(context.Background(), h.reaper(), options())
	if slices.Contains(h.sent, liveID) {
		t.Errorf("signals=%v: the reader of a live lease was signalled", h.sent)
	}
	for _, p := range rep.Stopped {
		if p.Pid == liveID {
			t.Errorf("the reader of a live lease is reported stopped: pid %d", p.Pid)
		}
	}
	if len(rep.Spared) != 1 || rep.Spared[0].Pid != liveID {
		t.Errorf("Spared = %v, want only pid %d", rep.Spared, liveID)
	}
}

func TestC2846_004_AFakeProcessTableTestCoversFinishedOrphanLiveReaderAndUnrelatedCat(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gcPkg,
		Pattern: "^(TestPlanSeatPipeReaders_StopsOnlyACatOfAFinishedLeaseWhoseParentIsInit|TestPlanSeatPipeReaders_SparesTheReaderOfALiveSeatAndReportsItApart|TestPlanSeatPipeReaders_AnUnrelatedCatIsNeitherStoppedNorSpared|TestPlanSeatPipeReaders_ANameCloseToCatOrAnotherProgramOfAFinishedLeaseIsNeverSelected|TestReapSeatPipeReaders_SignalsByPidOnlyTheFinishedLeaseOrphansAndCountsThem|TestReapSeatPipeReaders_ALiveSeatReaderIsNeverSignalled|TestReapSeatPipeReaders_AFailedSignalIsAnErrorAndTheOtherReaderIsStillStopped)$",
		Names: []string{
			"TestPlanSeatPipeReaders_StopsOnlyACatOfAFinishedLeaseWhoseParentIsInit",
			"TestPlanSeatPipeReaders_SparesTheReaderOfALiveSeatAndReportsItApart",
			"TestPlanSeatPipeReaders_AnUnrelatedCatIsNeitherStoppedNorSpared",
			"TestPlanSeatPipeReaders_ANameCloseToCatOrAnotherProgramOfAFinishedLeaseIsNeverSelected",
			"TestReapSeatPipeReaders_SignalsByPidOnlyTheFinishedLeaseOrphansAndCountsThem",
			"TestReapSeatPipeReaders_ALiveSeatReaderIsNeverSignalled",
			"TestReapSeatPipeReaders_AFailedSignalIsAnErrorAndTheOtherReaderIsStillStopped",
		},
	})
}

func TestC2846_005_TheGCVerbPrintsTheCountOfStoppedReadersAndPreviewsItInDryRun(t *testing.T) {
	acsassert.GoTests(t, acsassert.GoTestSpec{
		Dir:     acsassert.GoModuleDir(t),
		Package: gccmdPkg,
		Pattern: "^(TestGCSeatPipeReaders_DryRunNamesTheOrphanCountsItAndSignalsNothing|TestGCSeatPipeReaders_ApplyStopsByPidOnlyTheFinishedLeaseOrphanAndPrintsTheCount|TestGCSeatPipeReaders_NoReaderPrintsAZeroCount|TestGCSeatPipeReaders_AListFailureFailsTheStepAndSignalsNothing|TestRunGC_TheGCVerbRunsTheSeatPipeReaderSweepAndSparesALiveSeat)$",
		Names: []string{
			"TestGCSeatPipeReaders_DryRunNamesTheOrphanCountsItAndSignalsNothing",
			"TestGCSeatPipeReaders_ApplyStopsByPidOnlyTheFinishedLeaseOrphanAndPrintsTheCount",
			"TestGCSeatPipeReaders_NoReaderPrintsAZeroCount",
			"TestGCSeatPipeReaders_AListFailureFailsTheStepAndSignalsNothing",
			"TestRunGC_TheGCVerbRunsTheSeatPipeReaderSweepAndSparesALiveSeat",
		},
	})
}
