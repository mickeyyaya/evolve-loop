package wave_test

import (
	"encoding/json"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
)

func movedMainCountsOf(t *testing.T, cycle wave.Cycle) map[string]any {
	t.Helper()
	body, err := json.Marshal(cycle)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(body, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

func TestReadCycles_ACycleCountsTheCarriesAndTheReauditsThatAMovedMainCaused(t *testing.T) {
	t.Parallel()
	p := newPlane(t)
	p.write(".evolve/runs/cycle-6/cycle-state.json", `{"cycle_id":6,"phase":"retrospective"}`)
	p.write(".evolve/runs/cycle-6/signals.ndjson",
		eventAt(1, "phase.outcome", string(core.CodeShipRecoveryPath), `"`+core.FieldRecoveryPath+`":"rebind","original_code":"AUDIT_BINDING_HEAD_MOVED"`)+
			eventAt(2, "phase.outcome", string(core.CodeShipRecoveryPath), `"`+core.FieldRecoveryPath+`":"rebind","original_code":"AUDIT_BINDING_HEAD_MOVED"`)+
			eventAt(3, "phase.outcome", string(core.CodeShipRecoveryPath), `"`+core.FieldRecoveryPath+`":"rebind","original_code":"GIT_FLEET_REBASE_NEEDED"`)+
			eventAt(4, "phase.outcome", string(core.CodeShipRecoveryPath), `"`+core.FieldRecoveryPath+`":"`+core.RecoveryPathReaudit+`","original_code":"AUDIT_BINDING_HEAD_MOVED"`)+
			eventAt(5, "phase.outcome", "REPAIR_HANDOFF", `"path":"rebind"`))

	got, _ := wave.ReadCycles(p.root, 0, 0)

	if len(got) != 1 {
		t.Fatalf("ReadCycles = %+v, want one cycle", got)
	}
	fields := movedMainCountsOf(t, got[0])
	if fields["moved_main_carries"] != float64(3) || fields["moved_main_reaudits"] != float64(1) {
		t.Errorf("cycle = %v, want moved_main_carries 3 and moved_main_reaudits 1: each rebind path is a carry, each reaudit path a re-audit, other codes neither", fields)
	}
}

func TestReadCycles_ACycleWithoutAMovedMainReportsNoCarryCount(t *testing.T) {
	t.Parallel()
	p := newPlane(t)
	p.write(".evolve/runs/cycle-6/cycle-state.json", `{"cycle_id":6,"phase":"retrospective"}`)
	p.write(".evolve/runs/cycle-6/signals.ndjson", eventAt(1, "phase.outcome", "REPAIR_HANDOFF", `"path":"rebind"`))

	got, _ := wave.ReadCycles(p.root, 0, 0)

	if len(got) != 1 {
		t.Fatalf("ReadCycles = %+v, want one cycle", got)
	}
	if _, counted := movedMainCountsOf(t, got[0])["moved_main_carries"]; counted {
		t.Errorf("a cycle with no moved main must omit moved_main_carries, like moved_main_reaudits")
	}
}
