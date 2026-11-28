package wave_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavemeasure"
)

func TestMeasureFacts_FileGrainCountsAdmissionsAndFailuresInsideTheRunWindow(t *testing.T) {
	t.Parallel()
	fileGrain, failed := string(orchestrator.CodeAdmissionFileGrain), string(orchestrator.CodeOptimisticAdmissionFailed)
	facts := optimisticFacts(t,
		eventAt(2, "loop.wave", fileGrain, `"todo":"a"`)+
			eventAt(3, "loop.wave", fileGrain, `"todo":"b"`)+
			eventAt(4, "loop.wave", fileGrain, `"todo":"a"`)+
			eventAt(20, "loop.wave", failed, `"todo":"a"`)+
			eventAt(21, "loop.wave", failed, `"todo":"a"`)+
			eventAt(61, "loop.wave", failed, `"todo":"b"`)+
			eventAt(62, "loop.wave", failed, `"todo":"stranger"`))

	if facts.FileGrainAdmissions != 2 || facts.FileGrainFailures != 1 {
		t.Errorf("facts = %+v, want 2 file-grain admissions (a relaunch counts once) and 1 failure inside the run", facts)
	}
}

func TestMeasureFacts_FileGrainAndOptimisticPopulationsStayDisjoint(t *testing.T) {
	t.Parallel()
	optimistic, fileGrain, failed := string(orchestrator.CodeAdmissionOptimistic), string(orchestrator.CodeAdmissionFileGrain), string(orchestrator.CodeOptimisticAdmissionFailed)
	facts := optimisticFacts(t,
		eventAt(2, "loop.wave", optimistic, `"todo":"reach-lane"`)+
			eventAt(3, "loop.wave", fileGrain, `"todo":"file-lane"`)+
			eventAt(20, "loop.wave", failed, `"todo":"reach-lane"`)+
			eventAt(21, "loop.wave", failed, `"todo":"file-lane"`))

	want := wavemeasure.Facts{OptimisticAdmissions: 1, OptimisticFailures: 1, FileGrainAdmissions: 1, FileGrainFailures: 1}
	if facts.OptimisticAdmissions != want.OptimisticAdmissions || facts.OptimisticFailures != want.OptimisticFailures ||
		facts.FileGrainAdmissions != want.FileGrainAdmissions || facts.FileGrainFailures != want.FileGrainFailures {
		t.Errorf("facts = %+v, want one of each: a failure counts in the population that admitted its todo", facts)
	}
}

func TestMeasureFacts_FileGrainFailureNeedsItsOwnAdmissionInTheRun(t *testing.T) {
	t.Parallel()
	fileGrain, failed := string(orchestrator.CodeAdmissionFileGrain), string(orchestrator.CodeOptimisticAdmissionFailed)
	facts := optimisticFacts(t,
		eventAt(-1, "loop.wave", fileGrain, `"todo":"early"`)+
			eventAt(2, "loop.wave", fileGrain, `"todo":"b"`)+
			eventAt(20, "loop.wave", failed, `"todo":"early"`)+
			eventAt(25, "loop.wave", failed, `"todo":"b"`)+
			eventAt(27, "loop.wave", fileGrain, ""))

	if facts.FileGrainAdmissions != 1 || facts.FileGrainFailures != 1 {
		t.Fatalf("facts = %+v, want 1 admission and 1 failure: a lane admitted before started_at or with no todo adds neither", facts)
	}
}
