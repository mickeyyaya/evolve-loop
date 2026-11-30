package policy_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

var (
	wave185Measure = policy.CapacityMeasure{Width: 8, Cycles: 9, LockTimeouts: 88}
	wave184Measure = policy.CapacityMeasure{Width: 8, Cycles: 7, LockTimeouts: 7}
)

func fleetConfigOf(t *testing.T, raw string) policy.FleetConfig {
	t.Helper()
	p, err := policy.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return p.FleetConfig()
}

func capacityRefusal(t *testing.T, err error) *policy.CapacityError {
	t.Helper()
	var refusal *policy.CapacityError
	if !errors.As(err, &refusal) {
		t.Fatalf("err = %v, want a *policy.CapacityError", err)
	}
	return refusal
}

func TestAdmitWidth_RefusesAWidthOverTheMeasuredCapacityAndNamesTheMeasure(t *testing.T) {
	t.Parallel()
	cfg := fleetConfigOf(t, `{"fleet":{"count":8}}`)
	refusal := capacityRefusal(t, cfg.AdmitWidth(8, wave185Measure))
	if refusal.Measure != policy.MeasureLockTimeoutsPerCycle {
		t.Errorf("Measure = %q, want %q", refusal.Measure, policy.MeasureLockTimeoutsPerCycle)
	}
	if refusal.Target != 8 || refusal.Capacity != 1 {
		t.Errorf("Target, Capacity = %d, %d, want 8, 1 (8 lanes x bound 2 / 9.78 timeouts per cycle)", refusal.Target, refusal.Capacity)
	}
}

func TestAdmitWidth_AdmitsAWidthUpToTheMeasuredCapacity(t *testing.T) {
	t.Parallel()
	cfg := fleetConfigOf(t, `{"fleet":{"count":8}}`)
	for name, tc := range map[string]struct {
		target  int
		measure policy.CapacityMeasure
	}{
		"wave 184 data at width 5":                   {5, wave184Measure},
		"wave 184 data at its capacity of 16":        {16, wave184Measure},
		"wave 185 data below its capacity (shrink)":  {1, wave185Measure},
		"no lock timeout at all has no width limit":  {64, policy.CapacityMeasure{Width: 8, Cycles: 5}},
		"wave 185 data at a width under the measure": {4, policy.CapacityMeasure{Width: 8, Cycles: 9, LockTimeouts: 18}},
	} {
		if err := cfg.AdmitWidth(tc.target, tc.measure); err != nil {
			t.Errorf("%s: AdmitWidth(%d) = %v, want admitted", name, tc.target, err)
		}
	}
}

func TestAdmitWidth_RefusesOneLaneOverTheCapacity(t *testing.T) {
	t.Parallel()
	cfg := fleetConfigOf(t, `{"fleet":{"count":8}}`)
	refusal := capacityRefusal(t, cfg.AdmitWidth(17, wave184Measure))
	if refusal.Measure != policy.MeasureLockTimeoutsPerCycle || refusal.Capacity != 16 {
		t.Errorf("Measure, Capacity = %q, %d, want %q, 16", refusal.Measure, refusal.Capacity, policy.MeasureLockTimeoutsPerCycle)
	}
}

func TestAdmitWidth_RefusesWhenNoCycleWasMeasured(t *testing.T) {
	t.Parallel()
	cfg := fleetConfigOf(t, `{"fleet":{"count":8}}`)
	refusal := capacityRefusal(t, cfg.AdmitWidth(12, policy.CapacityMeasure{Width: 8}))
	if refusal.Measure != policy.MeasureMeasuredCycles {
		t.Errorf("Measure = %q, want %q: a record with no cycle proves no capacity", refusal.Measure, policy.MeasureMeasuredCycles)
	}
}

func TestAdmitWidth_TheBoundComesFromThePolicyKey(t *testing.T) {
	t.Parallel()
	loose := fleetConfigOf(t, `{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_timeouts_per_cycle_max":20}}}}`)
	if err := loose.AdmitWidth(8, wave185Measure); err != nil {
		t.Errorf("bound 20: AdmitWidth(8) on wave 185 data = %v, want admitted (capacity 16)", err)
	}
	tight := fleetConfigOf(t, `{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_timeouts_per_cycle_max":0.5}}}}`)
	refusal := capacityRefusal(t, tight.AdmitWidth(5, wave184Measure))
	if refusal.Measure != policy.MeasureLockTimeoutsPerCycle || refusal.Capacity != 4 || refusal.Bound != 0.5 {
		t.Errorf("bound 0.5: Measure, Capacity, Bound = %q, %d, %v, want %q, 4, 0.5", refusal.Measure, refusal.Capacity, refusal.Bound, policy.MeasureLockTimeoutsPerCycle)
	}
}

func TestParse_ARejectedCapacityBoundNamesTheCapacityError(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"negative bound": `{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_timeouts_per_cycle_max":-1}}}}`,
		"unknown key":    `{"fleet":{"count":8,"orchestrator":{"capacity":{"lock_wait_seconds":9}}}}`,
	} {
		if _, err := policy.Parse([]byte(raw)); !errors.Is(err, policy.ErrFleetCapacity) {
			t.Errorf("%s: err = %v, want policy.ErrFleetCapacity", name, err)
		}
	}
}

func TestEnforceFlipChecks_TheFlipAtTwelveLanesNeedsTheCapacityCheck(t *testing.T) {
	t.Parallel()
	cfg := fleetConfigOf(t, `{"fleet":{"count":8}}`)
	if got := cfg.EnforceFlipChecks(12); !slices.Contains(got, policy.CheckCapacity) {
		t.Errorf("EnforceFlipChecks(12) = %v, want it to hold %q", got, policy.CheckCapacity)
	}
	if got := cfg.EnforceFlipChecks(4); len(got) != 0 {
		t.Errorf("EnforceFlipChecks(4) = %v, want no check below the widths that need a capacity record", got)
	}
}
