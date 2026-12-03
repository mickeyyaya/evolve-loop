package wavehealth

import (
	"fmt"
	"sort"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

const (
	RuleSharedFault = "shared-fault"
	RuleNoShipAge   = "no-ship-age"
)

type InWaveFinding struct {
	Rule     string
	Kind     string
	Evidence string
	Lanes    []string
	Cycles   []int
}

func InWaveVerdict(s Snapshot, th policy.FailureThresholds) (InWaveFinding, bool) {
	if !s.Wave.Known || s.Wave.Value.Shipped > 0 {
		return InWaveFinding{}, false
	}
	if f, ok := sharedFault(s, th); ok {
		return f, true
	}
	return noShipAge(s, th)
}

func sharedFault(s Snapshot, th policy.FailureThresholds) (InWaveFinding, bool) {
	if !s.Abnormal.Known || !s.Stalls.Known {
		return InWaveFinding{}, false
	}
	window := time.Duration(th.InWaveWindowMinutes) * time.Minute
	lanes := silentLanesIn(s, window)
	if len(lanes) < th.InWaveStallLines {
		return InWaveFinding{}, false
	}
	for _, t := range tallyKinds(eventsIn(s, window), s.Now) {
		if len(t.cycles) >= th.InWaveSharedFaultLanes {
			return sharedFaultFinding(t, lanes, window), true
		}
	}
	return InWaveFinding{}, false
}

func sharedFaultFinding(t *kindTally, lanes []string, window time.Duration) InWaveFinding {
	cycles := make([]int, 0, len(t.cycles))
	for id := range t.cycles {
		cycles = append(cycles, id)
	}
	sort.Ints(cycles)
	return InWaveFinding{
		Rule: RuleSharedFault, Kind: t.kind, Lanes: lanes, Cycles: cycles,
		Evidence: fmt.Sprintf("%s: %d event(s) in %d cycle(s) %v within %s with %d silent lane stall(s) %v and no ship in the wave", t.kind, t.events, len(cycles), cycles, window, len(lanes), lanes),
	}
}

func noShipAge(s Snapshot, th policy.FailureThresholds) (InWaveFinding, bool) {
	w := s.Wave.Value
	age := s.Now.Sub(w.Start)
	limit := time.Duration(th.InWaveNoShipMinutes) * time.Minute
	if age < limit || !w.PoolLive.Known || w.PoolLive.Value < th.InWaveMinLiveLanes {
		return InWaveFinding{}, false
	}
	return InWaveFinding{
		Rule:     RuleNoShipAge,
		Evidence: fmt.Sprintf("wave age %s with %d live lane(s) and no ship (limit %s)", age.Truncate(time.Minute), w.PoolLive.Value, limit),
	}, true
}

func eventsIn(s Snapshot, window time.Duration) []CycleEvent {
	var out []CycleEvent
	for _, e := range s.Abnormal.Value {
		at, err := time.Parse(time.RFC3339, e.Event.Timestamp)
		if err == nil && inWindow(at, s, window) {
			out = append(out, e)
		}
	}
	return out
}

func silentLanesIn(s Snapshot, window time.Duration) []string {
	seen := map[string]bool{}
	var lanes []string
	for _, line := range stillSilent(stallsInWave(s), s.Now) {
		if !inWindow(line.At, s, window) {
			continue
		}
		if !seen[line.Lane] {
			seen[line.Lane] = true
			lanes = append(lanes, line.Lane)
		}
	}
	sort.Strings(lanes)
	return lanes
}

func inWindow(at time.Time, s Snapshot, window time.Duration) bool {
	return !at.Before(s.Now.Add(-window)) && !at.After(s.Now) && !at.Before(s.Wave.Value.Start)
}
