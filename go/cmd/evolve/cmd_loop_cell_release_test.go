package main

import (
	"context"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestOrchestratorPool_AShipPhaseLaneReleasesItsBareCellThroughThePoolsOwnAdmit(t *testing.T) {
	t.Parallel()
	b, console := iscsCoordinator(t.TempDir(), t.TempDir(), nil)
	b.loadGraph = func(context.Context, string, int) (*admission.ModuleGraph, error) {
		return admission.NewModuleGraph(admission.ModulePath+"/internal/x|\n", 120)
	}
	p := b.orchestratorPool(policy.FleetConfig{Count: 2, PlanSource: "triage", Orchestrator: enforceOrchestrator}, nil, 1)
	if p.Admit == nil || p.Phases == nil {
		t.Fatalf("admit set = %v, phases set = %v, console = %q, want the pool to carry the lane phases that its admit reads", p.Admit != nil, p.Phases != nil, console.String())
	}
	holder := fleet.Todo{ID: "x1", Files: []string{"go/internal/x/x.go"}}
	pending := fleet.Todo{ID: "x2", Files: []string{"go/internal/x/y.go"}}
	sameFile := fleet.Todo{ID: "x3", Files: []string{"go/internal/x/x.go"}}

	if got := p.Admit([]fleet.Todo{holder}, []fleet.Todo{pending}); got != -1 {
		t.Fatalf("admit beside a lane in build = %d, want -1", got)
	}
	p.Phases.Set("x1", admission.PhaseShip, []string{"go/internal/x/x.go"})
	if got := p.Admit([]fleet.Todo{holder}, []fleet.Todo{pending}); got != 0 {
		t.Errorf("admit beside a lane in ship = %d, want 0: the pool's own admit must read the phases of the pool", got)
	}
	if got := p.Admit([]fleet.Todo{holder}, []fleet.Todo{sameFile}); got != -1 {
		t.Errorf("admit of a todo on the final-diff file beside a lane in ship = %d, want -1", got)
	}
}
