//go:build acs

package cycle2694

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavemeasure"
)

const (
	fileA = "go/cmd/evolve/a.go"
	fileB = "go/cmd/evolve/b.go"
)

func moduleGraph(t *testing.T) *admission.ModuleGraph {
	t.Helper()
	listing := admission.ModulePath + "/internal/core|" + admission.ModulePath + "/internal/router\n" +
		admission.ModulePath + "/internal/router|\n" +
		admission.ModulePath + "/internal/quotastate|\n" +
		admission.ModulePath + "/cmd/evolve|" + admission.ModulePath + "/internal/core " + admission.ModulePath + "/internal/router\n"
	g, err := admission.NewModuleGraph(listing, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func todo(id string, files ...string) fleet.Todo { return fleet.Todo{ID: id, Files: files} }

func recordingAdmitter(t *testing.T, optimistic bool, fileCells ...string) (admission.Admitter, *[]admission.ShadowAdmission) {
	t.Helper()
	records := &[]admission.ShadowAdmission{}
	return admission.Admitter{
		Graph: moduleGraph(t), Optimistic: optimistic, FileCells: fileCells,
		OnFileGrain: func(s admission.ShadowAdmission) { *records = append(*records, s) },
	}, records
}

func TestC2694_001_AFileGrainAdmissionRecordsThePairAndItsCells(t *testing.T) {
	for _, optimistic := range []bool{false, true} {
		a, records := recordingAdmitter(t, optimistic, "cmd/evolve")
		held := []admission.Holding{{Lane: "lane-1", Todo: todo("x", fileA)}}

		admitted, waiting := a.Admit(held, []fleet.Todo{todo("y", fileB)}, 32)

		if len(admitted) != 1 || len(waiting) != 0 {
			t.Fatalf("optimistic=%v admitted = %+v waiting = %+v, want y admitted at file grain", optimistic, admitted, waiting)
		}
		if len(*records) != 1 {
			t.Fatalf("optimistic=%v records = %+v, want exactly one", optimistic, *records)
		}
		got := (*records)[0]
		if got.ID != "y" || got.HeldBy != "lane-1" || !strings.Contains(strings.Join(got.Cells, ","), "cmd/evolve/b.go") {
			t.Errorf("optimistic=%v record = %+v, want y beside lane-1 with the cell cmd/evolve/b.go", optimistic, got)
		}
	}
}

func TestC2694_002_NoFileGrainRecordWhenPackageGrainAdmitsOrHoldsTheLaneAnyway(t *testing.T) {
	cases := map[string]struct {
		fileCells []string
		held      []admission.Holding
		cand      fleet.Todo
	}{
		"same file is held":            {[]string{"cmd/evolve"}, []admission.Holding{{Lane: "lane-1", Todo: todo("x", fileA)}}, todo("y", fileA)},
		"another package is admitted":  {[]string{"cmd/evolve"}, []admission.Holding{{Lane: "lane-1", Todo: todo("x", fileA)}}, todo("y", "go/internal/quotastate/q.go")},
		"empty file_cells holds":       {nil, []admission.Holding{{Lane: "lane-1", Todo: todo("x", fileA)}}, todo("y", fileB)},
		"no lane beside the candidate": {[]string{"cmd/evolve"}, nil, todo("y", fileB)},
	}
	for name, tc := range cases {
		for _, optimistic := range []bool{false, true} {
			a, records := recordingAdmitter(t, optimistic, tc.fileCells...)
			a.Admit(tc.held, []fleet.Todo{tc.cand}, 32)
			if len(*records) != 0 {
				t.Errorf("%s (optimistic=%v): records = %+v, want none", name, optimistic, *records)
			}
		}
	}
}

func TestC2694_003_ThePoolLaunchEmitsTheFileGrainSignalAndCarriesTheHolderForTheOutcome(t *testing.T) {
	var mu sync.Mutex
	var events []signalcenter.Event
	specs := map[string]fleet.CycleSpec{}
	holders, secondUp := orchestrator.NewReachHolders(), make(chan struct{})
	pool := orchestrator.Pool{
		Target:  2,
		Admit:   orchestrator.AdmitByCell(admission.Admitter{Graph: moduleGraph(t), FileCells: []string{"cmd/evolve"}, OnFileGrain: holders.RecordFileGrain}),
		Holders: holders,
		Launch: func(_ context.Context, s fleet.CycleSpec) (int, error) {
			mu.Lock()
			specs[s.Scope[0]] = s
			mu.Unlock()
			switch s.Scope[0] {
			case "alpha-todo":
				<-secondUp
			case "beta-todo":
				close(secondUp)
			}
			return 0, nil
		},
		Publish: func(e signalcenter.Event) {
			mu.Lock()
			defer mu.Unlock()
			events = append(events, e)
		},
	}

	pool.Run(context.Background(), []fleet.Todo{todo("alpha-todo", fileA), todo("beta-todo", fileB)})

	mu.Lock()
	defer mu.Unlock()
	var fileGrain []signalcenter.Event
	for _, e := range events {
		if e.Code == orchestrator.CodeAdmissionOptimistic {
			t.Errorf("optimistic admission %+v, want none for a file-grain pair", e)
		}
		if e.Code == orchestrator.CodeAdmissionFileGrain {
			fileGrain = append(fileGrain, e)
		}
	}
	if len(fileGrain) != 1 || fileGrain[0].Fields["todo"] != "beta-todo" || fileGrain[0].Fields["held_by"] != "alpha-todo" || !strings.Contains(fileGrain[0].Fields["cells"], "cmd/evolve/b.go") {
		t.Fatalf("file-grain events = %+v, want one for beta-todo beside alpha-todo with its cells", fileGrain)
	}
	if got := specs["beta-todo"].Env[ipcenv.FleetReachHolderKey]; got != "alpha-todo" {
		t.Errorf("beta-todo launch env %s = %q, want alpha-todo so the lane reports its own outcome", ipcenv.FleetReachHolderKey, got)
	}
}

func signalAt(base time.Time, minutes int, code signalcenter.Code, todoID string) signalcenter.Event {
	return signalcenter.Event{
		SchemaVersion: "1.0", TS: base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano),
		Module: signalcenter.ModuleLoop, Origin: "predicate", Kind: "loop.wave", Code: code, Severity: signalcenter.SeverityInfo,
		Reason: "r", Fields: map[string]string{"todo": todoID},
	}
}

func TestC2694_004_TheWaveCountsFileGrainAdmissionsAndTheirFailuresApartFromTheOptimisticOnes(t *testing.T) {
	base := time.Date(2026, 10, 8, 12, 0, 0, 0, time.UTC)
	loop := []signalcenter.Event{
		signalAt(base, 1, orchestrator.CodeAdmissionFileGrain, "fg-a"),
		signalAt(base, 2, orchestrator.CodeAdmissionFileGrain, "fg-b"),
		signalAt(base, 3, orchestrator.CodeAdmissionFileGrain, "fg-a"),
		signalAt(base, 4, orchestrator.CodeAdmissionOptimistic, "reach-a"),
		signalAt(base, 20, orchestrator.CodeOptimisticAdmissionFailed, "fg-a"),
		signalAt(base, 21, orchestrator.CodeOptimisticAdmissionFailed, "reach-a"),
		signalAt(base, 22, orchestrator.CodeOptimisticAdmissionFailed, "stranger"),
		signalAt(base, 200, orchestrator.CodeOptimisticAdmissionFailed, "fg-b"),
	}
	next := wave.Record{Number: 2, StartedAt: base.Add(60 * time.Minute)}

	facts, _ := wave.MeasureFacts(wave.Record{Number: 1, StartedAt: base}, &next, nil, loop, 4)

	if facts.FileGrainAdmissions != 2 || facts.FileGrainFailures != 1 {
		t.Errorf("file-grain facts = %d admissions, %d failures, want 2 and 1 (a relaunch counts once; a stranger and a late failure add none)", facts.FileGrainAdmissions, facts.FileGrainFailures)
	}
	if facts.OptimisticAdmissions != 1 || facts.OptimisticFailures != 1 {
		t.Errorf("optimistic facts = %d admissions, %d failures, want 1 and 1: the populations stay disjoint", facts.OptimisticAdmissions, facts.OptimisticFailures)
	}
}

func TestC2694_005_TheMeasuresReportTheFileGrainFailRateInJSON(t *testing.T) {
	m := wavemeasure.Compute(wavemeasure.Facts{FileGrainAdmissions: 4, FileGrainFailures: 1}, time.Time{})
	if m.FileGrainFailureRate != 0.25 {
		t.Errorf("rate = %v, want 0.25", m.FileGrainFailureRate)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"file_grain_admissions":4`, `"file_grain_failures":1`, `"file_grain_failure_rate":0.25`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("json = %s, want %s", raw, want)
		}
	}
	if none := wavemeasure.Compute(wavemeasure.Facts{FileGrainFailures: 3}, time.Time{}); none.FileGrainFailureRate != 0 {
		t.Errorf("rate without an admission = %v, want 0", none.FileGrainFailureRate)
	}
}

func TestC2694_006_TheFileGrainSignalCodeIsRegisteredToTheLoopModule(t *testing.T) {
	if m, ok := signalcenter.IsRegistered(orchestrator.CodeAdmissionFileGrain); !ok || m != signalcenter.ModuleLoop {
		t.Errorf("IsRegistered(%q) = %q, %v, want the loop module", orchestrator.CodeAdmissionFileGrain, m, ok)
	}
}
