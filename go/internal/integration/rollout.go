package integration

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const RolloutNeed = 2

type RolloutError struct {
	Clean    []int
	Need     int
	Excluded map[int]string
	Fault    error
	Bar      []BarItem
}

var ErrEnforceAtLocal = errors.New("integration: the stage enforce is refused at integration.main_source local, because the enforce merger pushes GitHub main")

var ErrDeciderVersion = errors.New("the decider version is unreadable")

func FaultLine(fault error) string {
	if errors.Is(fault, ErrDeciderVersion) {
		return fault.Error()
	}
	return "the evidence chain is unreadable: " + fault.Error()
}

func (e *RolloutError) Error() string {
	msg := "integration: " + ReadyLine(e.Clean, e.Need) + ", so the driver does not run at enforce"
	if e.Fault != nil {
		msg += "; " + FaultLine(e.Fault)
	}
	for _, pool := range slices.Sorted(maps.Keys(e.Excluded)) {
		msg += fmt.Sprintf("; pool %d is excluded: %s", pool, e.Excluded[pool])
	}
	for _, item := range e.Bar {
		msg += fmt.Sprintf("; bar item %s refuses: %s", item.Name, item.Reason)
	}
	return msg
}

func (e *RolloutError) Unwrap() error { return e.Fault }

func ReadyLine(clean []int, need int) string {
	return fmt.Sprintf("enforce ready: %d/%d clean shadow waves (pools %s)", len(clean), need, joinPools(clean))
}

type PoolHeldError struct {
	Pool int
	By   int
}

func (e *PoolHeldError) Error() string {
	return fmt.Sprintf("integration: pool %d waits, because the first enforce pool %d has not ended", e.Pool, e.By)
}

func joinPools(pools []int) string {
	if len(pools) == 0 {
		return "none"
	}
	parts := make([]string, len(pools))
	for i, p := range pools {
		parts[i] = fmt.Sprint(p)
	}
	return strings.Join(parts, ", ")
}

type RolloutCount struct {
	Root    string
	Chain   ChainPort
	Version func() (string, error)
	Gather  func(pool int) PoolEvidence
}

type Readiness struct {
	Clean    []int
	Excluded map[int]string
	Fault    error
	Bar      []BarItem
}

type onceVersion struct {
	read func() (string, error)
	done bool
	v    string
	err  error
}

func (o *onceVersion) get() (string, error) {
	if !o.done {
		o.done = true
		if o.read == nil {
			o.err = errors.New("no version port")
		} else {
			o.v, o.err = o.read()
		}
		if o.err != nil {
			o.err = fmt.Errorf("%w: %w", ErrDeciderVersion, o.err)
		}
	}
	return o.v, o.err
}

type walkStop struct {
	reason string
	stops  bool
}

func (c RolloutCount) Count(ctx context.Context, pools []int) Readiness {
	ready := Readiness{Excluded: map[int]string{}}
	sealed := map[int]string{}
	if c.Chain != nil {
		var err error
		if sealed, err = c.Chain.SealedAll(ctx); err != nil {
			ready.Fault = err
			return ready
		}
	}
	version := &onceVersion{read: c.Version}
	var measures []PoolMeasure
	stoppedBy := 0
	for _, pool := range slices.Backward(slices.Sorted(slices.Values(pools))) {
		if stoppedBy == 0 && len(ready.Clean) >= RolloutNeed && SumMeasures(measures).Decided >= SampleNeed {
			break
		}
		ev := c.Gather(pool)
		if ev.Record.Stage == policy.FleetIntegrationEnforce {
			continue
		}
		verdict := c.verdictOf(ev, sealed, pool)
		switch {
		case stoppedBy != 0:
			ready.Excluded[pool] = cmp.Or(verdict.reason, fmt.Sprintf("behind pool %d, which stops the walk", stoppedBy))
		case verdict.stops:
			ready.Excluded[pool], stoppedBy = verdict.reason, pool
		case verdict.reason != "":
			ready.Excluded[pool] = verdict.reason
		default:
			m, err := measureOfPool(ev.Record, version)
			if err != nil {
				ready.Fault, ready.Clean = err, nil
				ready.Bar = barOf(PoolMeasure{})
				return ready
			}
			if m.Decided == 0 {
				ready.Excluded[pool] = "not measured: 0 decided members"
				continue
			}
			ready.Clean = append(ready.Clean, pool)
			measures = append(measures, m)
		}
	}
	slices.Sort(ready.Clean)
	ready.Bar = barOf(SumMeasures(measures))
	return ready
}

func (c RolloutCount) verdictOf(ev PoolEvidence, sealed map[int]string, pool int) walkStop {
	verdict, failed := PoolVerdict(ev)
	if verdict != PoolClean {
		return walkStop{reason: strings.Join(append([]string{verdict}, failed...), ": "), stops: verdict == PoolNotClean}
	}
	chained, err := Chained(sealed, c.Root, pool)
	switch {
	case err != nil:
		return walkStop{reason: "the record digest is unreadable: " + err.Error(), stops: true}
	case !chained:
		return walkStop{reason: "the wave record is not chained", stops: true}
	}
	return walkStop{}
}

func MeasureOf(rec WaveRecord, version func() (string, error)) (PoolMeasure, error) {
	return measureOfPool(rec, &onceVersion{read: version})
}

func measureOfPool(rec WaveRecord, version *onceVersion) (PoolMeasure, error) {
	if !rec.HoldsVerify() {
		return PoolMeasure{}, nil
	}
	v, err := version.get()
	if err != nil {
		return PoolMeasure{}, err
	}
	return PoolMeasureOf(rec, v), nil
}

func firstEnforcePool(store WaveStore) (pool int, ended bool, found bool, err error) {
	for _, p := range slices.Sorted(slices.Values(store.Pools())) {
		rec, ok, err := store.Read(p)
		if err != nil {
			return 0, false, false, fmt.Errorf("integration: read the record of pool %d: %w", p, err)
		}
		if !ok || rec.Stage != policy.FleetIntegrationEnforce {
			continue
		}
		return p, rec.Ended, true, nil
	}
	return 0, false, false, nil
}

func HeldBy(store WaveStore, pool int) (by int, held bool, err error) {
	first, ended, found, err := firstEnforcePool(store)
	if err != nil {
		return 0, false, err
	}
	return first, found && first != pool && !ended, nil
}

func (d *Driver) admitStage(stage string) error {
	if stage != policy.FleetIntegrationEnforce {
		return nil
	}
	if d.Source == policy.MainSourceLocal {
		return ErrEnforceAtLocal
	}
	ready := d.readiness()
	if !ready.Admits() {
		return &RolloutError{Clean: ready.Clean, Need: RolloutNeed, Excluded: ready.Excluded, Fault: ready.Fault, Bar: ready.Refusals()}
	}
	by, held, err := HeldBy(d.Store, d.Pool)
	if err != nil {
		return err
	}
	if held {
		return &PoolHeldError{Pool: d.Pool, By: by}
	}
	return nil
}

func (d *Driver) readiness() Readiness {
	if d.ready == nil {
		var ready Readiness
		if d.Clean != nil {
			ready = d.Clean()
		}
		d.ready = &ready
	}
	return *d.ready
}
