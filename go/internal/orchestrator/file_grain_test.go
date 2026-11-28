package orchestrator

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestFileGrainCode_IsRegisteredToTheLoopModule(t *testing.T) {
	if m, ok := signalcenter.IsRegistered(CodeAdmissionFileGrain); !ok || m != signalcenter.ModuleLoop || string(CodeAdmissionFileGrain) != "LOOP_ORCH_ADMISSION_FILE_GRAIN" {
		t.Errorf("IsRegistered(%q) = %q, %v, want LOOP_ORCH_ADMISSION_FILE_GRAIN in the loop module", CodeAdmissionFileGrain, m, ok)
	}
}

func TestPool_FileGrainALaneAdmittedBesideAnotherFileOfOnePackageEmitsItsPairAndCells(t *testing.T) {
	events, holders, launched := &eventLog{}, NewReachHolders(), &specLog{specs: map[string]fleet.CycleSpec{}}
	secondUp := make(chan struct{})
	pool := Pool{
		Target:  2,
		Admit:   AdmitByCell(admission.Admitter{Graph: importGraph(t), FileCells: []string{"cmd/evolve"}, OnFileGrain: holders.RecordFileGrain}),
		Holders: holders,
		Launch: func(ctx context.Context, s fleet.CycleSpec) (int, error) {
			rc, err := launched.launch(ctx, s)
			switch s.Scope[0] {
			case "alpha-todo":
				<-secondUp
			case "beta-todo":
				close(secondUp)
			}
			return rc, err
		},
		Publish: events.publish,
	}
	pool.Run(context.Background(), []fleet.Todo{
		{ID: "alpha-todo", Files: []string{"go/cmd/evolve/a.go"}},
		{ID: "beta-todo", Files: []string{"go/cmd/evolve/b.go"}},
	})

	recorded := events.withCode(CodeAdmissionFileGrain)
	if len(recorded) != 1 {
		t.Fatalf("file-grain admissions = %+v, want exactly one for beta-todo", recorded)
	}
	got := recorded[0]
	if got.Fields["todo"] != "beta-todo" || got.Fields["held_by"] != "alpha-todo" || !strings.Contains(got.Fields["cells"], "cmd/evolve/b.go") || got.Module != signalcenter.ModuleLoop {
		t.Errorf("event = %+v, want a loop event for beta-todo beside alpha-todo with the cells field naming cmd/evolve/b.go", got)
	}
	if env := launched.specs["beta-todo"].Env[ipcenv.FleetReachHolderKey]; env != "alpha-todo" {
		t.Errorf("beta-todo env %s = %q, want alpha-todo: the lane's own failure watcher needs its holder to report the outcome", ipcenv.FleetReachHolderKey, env)
	}
	if _, ok := launched.specs["alpha-todo"].Env[ipcenv.FleetReachHolderKey]; ok {
		t.Error("alpha-todo carries a holder, want none: nothing was in flight beside it")
	}
	if got := events.withCode(CodeAdmissionOptimistic); len(got) != 0 {
		t.Errorf("optimistic admissions = %+v, want none: a file-grain admission is not a reach admission", got)
	}
}

func TestPool_FileGrainAFreshenDropKeepsNoFileGrainRecord(t *testing.T) {
	events, holders := &eventLog{}, NewReachHolders()
	holders.RecordFileGrain(admission.ShadowAdmission{ID: "stale", HeldBy: "alpha-todo", Cells: []string{"cmd/evolve/b.go"}})
	pool := Pool{Target: 1, Holders: holders, Publish: events.publish,
		Freshen: func(fleet.CycleSpec) (fleet.CycleSpec, bool) { return fleet.CycleSpec{}, false },
		Launch:  func(context.Context, fleet.CycleSpec) (int, error) { return 0, nil },
	}
	pool.Run(context.Background(), []fleet.Todo{{ID: "stale"}})
	if got := events.withCode(CodeAdmissionFileGrain); len(got) != 0 {
		t.Errorf("file-grain admissions = %+v, want none for a todo that never launched", got)
	}
}
