package orchestrator

import (
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func TestLanePhases_NilAndLifecycle(t *testing.T) {
	var nilPhases *LanePhases
	nilPhases.Set("a", admission.PhaseShip, []string{"x.go"})
	nilPhases.delete("a")
	if ph, diff := nilPhases.get("a"); ph != "" || diff != nil || nilPhases.isPhase("a", admission.PhaseShip) {
		t.Fatalf("nil LanePhases = (%q, %v), want zero", ph, diff)
	}

	p := NewLanePhases()
	p.Set("a", admission.PhaseShip, []string{"x.go"})
	if !p.isPhase("a", admission.PhaseShip) {
		t.Fatal("expected phase ship")
	}
	p.delete("a")
	if ph, _ := p.get("a"); ph != "" {
		t.Fatalf("after delete got %q, want empty", ph)
	}
}

func TestOversight_ShipWaitingIgnoresMissingUnknownOrAlreadyShippedAndEjectionResets(t *testing.T) {
	f := newFixture(t, StageEnforce)
	f.start()
	f.send("ship", shipWindowWaitingEvent(999))

	phases := NewLanePhases()
	f.over.Phases = phases
	f.over.FinalDiff = func(Lane) []string { return []string{finalDiffFile} }
	f.addLane("a", 41)

	f.send("ship", shipWindowWaitingEvent(41))
	f.send("ship", shipWindowWaitingEvent(41))
	if !phases.isPhase("a", admission.PhaseShip) {
		t.Fatal("expected lane a in ship phase")
	}

	f.over.Brief = func(string, string) error { return nil }
	f.send("errors", signalcenter.Event{
		Cycle: 41, Module: signalcenter.ModuleShip, Kind: signalcenter.KindShipWarning,
		Code:   CodeIntegrationEjected,
		Fields: map[string]string{integration.FieldCause: integration.CauseConflict},
	})
	if !phases.isPhase("a", admission.PhaseBuild) {
		t.Fatal("expected ejection to reset lane a to build phase")
	}

	f.send("ship", shipWindowWaitingEvent(41))
	f.send("ship", signalcenter.Event{Cycle: 41, Module: signalcenter.ModuleShip, Kind: signalcenter.KindShipMerged, Code: integration.CodeMerged})
	if ph, _ := phases.get("a"); ph != "" {
		t.Fatalf("expected merged to clear lane a phase, got %q", ph)
	}
}

func TestOversight_ShipWaitingWithNilOrEmptyFinalDiffFailsClosedAndWarns(t *testing.T) {
	for _, tc := range []struct {
		name      string
		finalDiff func(Lane) []string
	}{
		{name: "nil_port", finalDiff: nil},
		{name: "nil_diff", finalDiff: func(Lane) []string { return nil }},
		{name: "blank_diff", finalDiff: func(Lane) []string { return []string{" "} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, StageEnforce)
			phases := NewLanePhases()
			f.over.Phases = phases
			f.over.FinalDiff = tc.finalDiff
			f.addLane("a", 41)
			f.start()
			admit := f.intake.Gate(releasingAdmit(t, f.events, phases))
			a, b := inboxrankTodo("a", "f.go"), inboxrankTodo("b", "g.go")

			f.send("ship", shipWindowWaitingEvent(41))

			if phases.isPhase("a", admission.PhaseShip) {
				t.Fatal("lane a transitioned to PhaseShip despite unresolved FinalDiff")
			}
			if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != -1 {
				t.Errorf("admit after unresolved FinalDiff = %d, want -1 (fail closed)", got)
			}
			var warns []signalcenter.Event
			f.events.mu.Lock()
			allEvents := slices.Clone(f.events.events)
			f.events.mu.Unlock()
			for _, e := range allEvents {
				if e.Severity == signalcenter.SeverityWarn && e.Fields["lane"] == "a" {
					warns = append(warns, e)
				}
			}
			if len(warns) != 1 || warns[0].Code != CodeCellReleaseSkipped || warns[0].Fields["cycle"] != "41" {
				t.Errorf("warn signals for lane a = %+v, want 1 CodeCellReleaseSkipped warn naming lane a and cycle 41", warns)
			}
		})
	}
}
