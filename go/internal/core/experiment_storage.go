package core

import (
	"context"
	"fmt"
	"strconv"

	"github.com/mickeyyaya/evolve-loop/go/internal/experiment"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const armValuesOpenSlice = "eval-p0b2-arm-values-reach-each-phase"

type armValuesNotWiredError struct {
	row   string
	slice string
}

func (e armValuesNotWiredError) Error() string {
	return fmt.Sprintf("a live experiment row %q with unit cycle is refused: no phase reads the arm values yet (open slice %s)", e.row, e.slice)
}

type experimentStorage struct {
	Storage
	base       policy.Policy
	policyPath string
}

type experimentUpdaterStorage struct {
	experimentStorage
	updater StateUpdater
}

func (s experimentUpdaterStorage) UpdateState(ctx context.Context, mutate func(*State)) (State, error) {
	return s.updater.UpdateState(ctx, mutate)
}

func WithExperiments(base policy.Policy, policyPath string) Option {
	return func(o *Orchestrator) {
		wrapped := experimentStorage{Storage: o.storage, base: base, policyPath: policyPath}
		if updater, ok := o.storage.(StateUpdater); ok {
			o.storage = experimentUpdaterStorage{experimentStorage: wrapped, updater: updater}
			return
		}
		o.storage = wrapped
	}
}

func (s experimentStorage) WriteCycleState(ctx context.Context, cs CycleState) error {
	if cs.CycleID > 0 && cs.ConfigHash == "" {
		stamped, err := s.stamp(cs)
		if err != nil {
			return fmt.Errorf("experiments: %w", err)
		}
		cs = stamped
	}
	return s.Storage.WriteCycleState(ctx, cs)
}

func (s experimentStorage) stamp(cs CycleState) (CycleState, error) {
	for _, row := range s.base.Experiments {
		if row.Unit == policy.UnitCycle {
			return cs, armValuesNotWiredError{row: row.ID, slice: armValuesOpenSlice}
		}
	}
	resolved, err := experiment.Resolve(s.base, policy.UnitCycle, strconv.Itoa(cs.CycleID))
	if err != nil {
		return cs, err
	}
	if err := policy.RegisterExperiments(s.policyPath, s.base.Experiments); err != nil {
		return cs, err
	}
	cs.Experiments = resolved.Arms
	cs.ConfigHash = resolved.ConfigHash
	return cs, nil
}
