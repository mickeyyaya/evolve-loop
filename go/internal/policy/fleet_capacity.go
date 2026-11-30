package policy

import (
	"errors"
	"fmt"
	"math"
)

var ErrFleetCapacity = errors.New("fleet.orchestrator.capacity")

var MeasureLockTimeoutsPerCycle = "lock_timeouts_per_cycle"

const (
	MeasureMeasuredCycles = "measured_cycles"
	CheckCapacity         = "capacity"

	defaultLockTimeoutsPerCycleMax = 2.0
	capacityCheckMinWidth          = 12
)

const capacityBoundKey = "lock_timeouts_per_cycle_max"

func validateCapacity(block map[string]float64) error {
	for key, value := range block {
		switch {
		case key != capacityBoundKey:
			return fmt.Errorf("%w: unknown key %q, the block holds only %q", ErrFleetCapacity, key, capacityBoundKey)
		case value < 0:
			return fmt.Errorf("%w: %s must not be negative", ErrFleetCapacity, key)
		}
	}
	return nil
}

type CapacityMeasure struct {
	Width        int
	Cycles       int
	LockTimeouts int
}

type CapacityError struct {
	Measure  string
	Target   int
	Capacity int
	Bound    float64
	PerCycle float64
}

func (e *CapacityError) Error() string {
	if e.Measure == MeasureMeasuredCycles {
		return fmt.Sprintf("%s: width %d has no measured cycle to prove its capacity", ErrFleetCapacity, e.Target)
	}
	return fmt.Sprintf("%s: width %d is over the capacity %d: %s is %.2f for each cycle, and the bound is %v at the measured width", ErrFleetCapacity, e.Target, e.Capacity, e.Measure, e.PerCycle, e.Bound)
}

func (c OrchestratorConfig) lockTimeoutBound() float64 {
	if c.lockTimeoutsPerCycleMax > 0 {
		return c.lockTimeoutsPerCycleMax
	}
	return defaultLockTimeoutsPerCycleMax
}

func (c FleetConfig) AdmitWidth(target int, m CapacityMeasure) error {
	if m.Cycles <= 0 || m.Width <= 0 {
		return &CapacityError{Measure: MeasureMeasuredCycles, Target: target}
	}
	if m.LockTimeouts <= 0 {
		return nil
	}
	bound := c.Orchestrator.lockTimeoutBound()
	capacity := max(int(math.Floor(float64(m.Width)*bound*float64(m.Cycles)/float64(m.LockTimeouts))), 1)
	if target <= capacity {
		return nil
	}
	return &CapacityError{Measure: MeasureLockTimeoutsPerCycle, Target: target, Capacity: capacity, Bound: bound, PerCycle: float64(m.LockTimeouts) / float64(m.Cycles)}
}

func (c FleetConfig) EnforceFlipChecks(width int) []string {
	if width >= capacityCheckMinWidth {
		return []string{CheckCapacity}
	}
	return nil
}
