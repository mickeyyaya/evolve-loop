package orchestrator

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const finalDiffFile = "go/internal/inboxrank/f.go"

func inboxrankTodo(id, file string) fleet.Todo {
	return fleet.Todo{ID: id, Files: []string{"go/internal/inboxrank/" + file}}
}

func releasingAdmit(t *testing.T, events *eventLog, phases *LanePhases) Admit {
	t.Helper()
	return AdmitByCellPhased(admission.Admitter{Graph: cellGraph(t, "inboxrank"), OnRelease: RecordRelease(events.publish)}, phases)
}

func shipWindowWaitingEvent(cycle int) signalcenter.Event {
	return signalcenter.Event{Cycle: cycle, Module: signalcenter.ModuleShip, Kind: signalcenter.KindShipWarning, Code: signalcenter.CodeShipWindowWaiting}
}

func TestCellRelease_AShipPhaseLaneNoLongerBlocksAPendingTodoOnItsBareCell(t *testing.T) {
	g, events, phases := newGatedLaunch(), &eventLog{}, NewLanePhases()
	admit, refused := refusals(releasingAdmit(t, events, phases))
	pool := Pool{Target: 2, Admit: admit, Phases: phases, Launch: g.launch, Publish: events.publish, Intake: NewIntake(2)}
	done := runPool(pool, []fleet.Todo{inboxrankTodo("a", "f.go"), inboxrankTodo("b", "g.go")})
	if first := waitStart(t, g); first != "a" {
		t.Fatalf("first launch = %q, want a", first)
	}
	<-refused

	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})

	if next := waitStart(t, g); next != "b" {
		t.Fatalf("launch after a queued for the ship window = %q, want b on the cell that a released", next)
	}
	g.finish("a", 0)
	g.finish("b", 0)
	<-done
	if got := len(events.withCode(CodeCellReleased)); got != 1 {
		t.Errorf("cell-released events = %d, want 1", got)
	}
}

func TestCellRelease_ABuildPhaseLaneStillBlocksThePendingTodo(t *testing.T) {
	events, phases := &eventLog{}, NewLanePhases()
	admit := releasingAdmit(t, events, phases)
	a, b := inboxrankTodo("a", "f.go"), inboxrankTodo("b", "g.go")

	if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != -1 {
		t.Errorf("admit beside a lane with no phase on record = %d, want -1", got)
	}
	phases.Set("a", admission.PhaseBuild, []string{finalDiffFile})
	if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != -1 {
		t.Errorf("admit beside a lane in phase build = %d, want -1", got)
	}
	if got := len(events.withCode(CodeCellReleased)); got != 0 {
		t.Errorf("cell-released events = %d, want 0 while the lane builds", got)
	}
	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})
	if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != 0 {
		t.Errorf("admit once the lane moved to phase ship = %d, want 0", got)
	}
}

func TestCellRelease_AReleasedLaneIsAdmittedBesideOnceAndSignalsOnce(t *testing.T) {
	events, phases := &eventLog{}, NewLanePhases()
	admit := releasingAdmit(t, events, phases)
	a, b := inboxrankTodo("a", "f.go"), inboxrankTodo("b", "g.go")

	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})
	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})
	for range 3 {
		if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != 0 {
			t.Fatalf("admit beside the released lane = %d, want 0", got)
		}
	}
	if got := len(events.withCode(CodeCellReleased)); got != 1 {
		t.Errorf("cell-released events = %d, want 1 for the pair a and b however often the admit runs", got)
	}
}

func TestCellRelease_ASecondLaneOnAFileOfTheFinalDiffIsHeldUntilTheFirstLands(t *testing.T) {
	events, phases := &eventLog{}, NewLanePhases()
	admit := releasingAdmit(t, events, phases)
	a := inboxrankTodo("a", "f.go")
	sameFile, otherFile := inboxrankTodo("c", "f.go"), inboxrankTodo("b", "g.go")
	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})

	if got := admit([]fleet.Todo{a}, []fleet.Todo{sameFile}); got != -1 {
		t.Errorf("admit of a todo on a file of the final diff while a ships = %d, want -1", got)
	}
	if got := admit([]fleet.Todo{a}, []fleet.Todo{sameFile, otherFile}); got != 1 {
		t.Errorf("admit of [c on f.go, b on g.go] while a ships = %d, want 1: c stays held, b takes the freed cell", got)
	}
	if got := admit(nil, []fleet.Todo{sameFile}); got != 0 {
		t.Errorf("admit of the todo on the final-diff file after a landed = %d, want 0", got)
	}
}

func TestCellRelease_TheSignalNamesTheHolderTheFreedCellAndTheAdmittedTodo(t *testing.T) {
	events, phases := &eventLog{}, NewLanePhases()
	admit := releasingAdmit(t, events, phases)
	phases.Set("a", admission.PhaseShip, []string{finalDiffFile})

	if got := admit([]fleet.Todo{inboxrankTodo("a", "f.go")}, []fleet.Todo{inboxrankTodo("b", "g.go")}); got != 0 {
		t.Fatalf("admit = %d, want 0", got)
	}

	released := events.withCode(CodeCellReleased)
	if len(released) != 1 {
		t.Fatalf("cell-released events = %+v, want exactly one", released)
	}
	e := released[0]
	if e.Module != signalcenter.ModuleLoop || e.Fields["holder"] != "a" || e.Fields["todo"] != "b" || !strings.Contains(e.Fields["cell"], "internal/inboxrank") {
		t.Errorf("event = %+v, want a loop event with holder a, todo b and the cell internal/inboxrank", e)
	}
}

func TestCellRelease_TheCodeIsRegisteredToTheLoopModule(t *testing.T) {
	if m, ok := signalcenter.IsRegistered(CodeCellReleased); !ok || m != signalcenter.ModuleLoop || string(CodeCellReleased) != "LOOP_ORCH_CELL_RELEASED" {
		t.Errorf("IsRegistered(%q) = %q, %v, want LOOP_ORCH_CELL_RELEASED in the loop module", CodeCellReleased, m, ok)
	}
}

func TestCellRelease_AShipWindowWaitingSignalOfALaneReleasesItsCellThroughTheOversight(t *testing.T) {
	f := newFixture(t, StageEnforce)
	phases := NewLanePhases()
	f.over.Phases = phases
	f.over.FinalDiff = func(Lane) []string { return []string{finalDiffFile} }
	f.addLane("a", 41)
	f.start()
	admit := f.intake.Gate(releasingAdmit(t, f.events, phases))
	a, b := inboxrankTodo("a", "f.go"), inboxrankTodo("b", "g.go")

	if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != -1 {
		t.Fatalf("admit before the lane queued for the window = %d, want -1", got)
	}
	f.send("ship", shipWindowWaitingEvent(41))

	if got := admit([]fleet.Todo{a}, []fleet.Todo{b}); got != 0 {
		t.Errorf("admit after the ship-window waiting signal of lane a = %d, want 0", got)
	}
	if got := admit([]fleet.Todo{a}, []fleet.Todo{inboxrankTodo("c", "f.go")}); got != -1 {
		t.Errorf("admit of a todo on the final-diff file after the signal = %d, want -1", got)
	}
}
