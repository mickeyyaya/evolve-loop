package main

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestWatchOptimisticAdmission_AnEnvDeclineIsNeverPublishedAsARealFailure(t *testing.T) {
	t.Parallel()
	env := map[string]string{ipcenv.FleetScopeKey: "router-todo", ipcenv.FleetReachHolderKey: "core-lane"}

	got := optimisticFailures(t, env,
		orchestratorEvent(core.CodeComposedGateDeclined, signalcenter.KindGateRejected, map[string]string{"gates": "compile", "gate_class": "env"}))

	for _, e := range got {
		if e.Fields["gate_class"] != "env" {
			t.Errorf("failure = %+v, want it to carry gate_class=env so the wave measure leaves it out", e)
		}
	}
}

func TestWatchOptimisticAdmission_ARealDeclineStillPublishesTheFailureWithItsClass(t *testing.T) {
	t.Parallel()
	env := map[string]string{ipcenv.FleetScopeKey: "router-todo", ipcenv.FleetReachHolderKey: "core-lane"}

	got := optimisticFailures(t, env,
		orchestratorEvent(core.CodeComposedGateDeclined, signalcenter.KindGateRejected, map[string]string{"gates": "test", "gate_class": "real"}))

	if len(got) != 1 || got[0].Fields["gate"] != "test" || got[0].Fields["gate_class"] == "env" {
		t.Fatalf("failures = %+v, want one failure on gate test that is not classed env", got)
	}
}
