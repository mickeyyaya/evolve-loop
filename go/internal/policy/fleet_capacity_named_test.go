package policy_test

import (
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func TestAdmitWidth_DecodesTheBoundAndNamesItInTheRefusal(t *testing.T) {
	t.Parallel()
	p, err := policy.Parse([]byte(`{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_timeouts_per_cycle_max":1}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	refusal := capacityRefusal(t, p.FleetConfig().AdmitWidth(9, wave184Measure))
	if refusal.Bound != 1 || refusal.PerCycle != 1 || refusal.Capacity != 8 {
		t.Errorf("Bound, PerCycle, Capacity = %v, %v, %d, want 1, 1, 8", refusal.Bound, refusal.PerCycle, refusal.Capacity)
	}
	if text := refusal.Error(); !strings.Contains(text, policy.MeasureLockTimeoutsPerCycle) {
		t.Errorf("Error() = %q, want it to name %q", text, policy.MeasureLockTimeoutsPerCycle)
	}
	unmeasured := capacityRefusal(t, p.FleetConfig().AdmitWidth(2, policy.CapacityMeasure{}))
	if text := unmeasured.Error(); !strings.Contains(text, "no measured cycle") {
		t.Errorf("Error() = %q, want it to say that no cycle was measured", text)
	}
}
