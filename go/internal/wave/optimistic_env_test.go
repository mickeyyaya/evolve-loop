package wave_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
)

func TestMeasureFacts_AnOptimisticFailureOfAnEnvGateIsNotCounted(t *testing.T) {
	t.Parallel()
	optimistic, failed := string(orchestrator.CodeAdmissionOptimistic), string(orchestrator.CodeOptimisticAdmissionFailed)
	facts := optimisticFacts(t,
		eventAt(2, "loop.wave", optimistic, `"todo":"env-lane"`)+
			eventAt(3, "loop.wave", optimistic, `"todo":"real-lane"`)+
			eventAt(4, "loop.wave", optimistic, `"todo":"plain-lane"`)+
			eventAt(20, "loop.wave", failed, `"todo":"env-lane","gate":"compile","gate_class":"env"`)+
			eventAt(21, "loop.wave", failed, `"todo":"real-lane","gate":"test","gate_class":"real"`)+
			eventAt(22, "loop.wave", failed, `"todo":"plain-lane","gate":"rebase"`))

	if facts.OptimisticAdmissions != 3 || facts.OptimisticFailures != 2 {
		t.Fatalf("facts = %+v, want 3 admissions and 2 failures: the env lane is no failure of the optimistic rule", facts)
	}
}

func TestMeasureFacts_AnEnvFailureDoesNotHideARealFailureOfTheSameLane(t *testing.T) {
	t.Parallel()
	optimistic, failed := string(orchestrator.CodeAdmissionOptimistic), string(orchestrator.CodeOptimisticAdmissionFailed)
	facts := optimisticFacts(t,
		eventAt(2, "loop.wave", optimistic, `"todo":"a"`)+
			eventAt(20, "loop.wave", failed, `"todo":"a","gate_class":"env"`)+
			eventAt(30, "loop.wave", failed, `"todo":"a","gate_class":"real"`))

	if facts.OptimisticFailures != 1 {
		t.Fatalf("facts = %+v, want 1 failure: the later real failure of the lane counts", facts)
	}
}
