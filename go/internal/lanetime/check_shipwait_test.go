package lanetime

import (
	"math"
	"testing"
	"time"
)

type shipWaveShape struct {
	buildMinutes      int
	buildModelMinutes int
	shipMinutes       int
	shipLockWait      time.Duration
}

func shipWave(s shipWaveShape) WaveInput {
	start := at("10:00")
	buildEnd := start.Add(time.Duration(s.buildMinutes) * time.Minute)
	shipEnd := buildEnd.Add(time.Duration(s.shipMinutes) * time.Minute)
	cycle := Cycle{
		ID: 1,
		Spans: []Span{
			{Phase: "build", Start: start, End: buildEnd, Verdict: "PASS"},
			{Phase: "ship", Start: buildEnd, End: shipEnd, Verdict: "PASS"},
		},
		Calls: []Call{{Phase: "build", Start: start, End: start.Add(time.Duration(s.buildModelMinutes) * time.Minute)}},
	}
	if s.shipLockWait > 0 {
		cycle.LockWaits = []LockWait{{At: buildEnd.Add(time.Minute), Wait: s.shipLockWait}}
	}
	return WaveInput{
		Number: 1, PID: 7, Start: start, End: at("23:00"),
		Samples: []Sample{{At: start, Live: 4, Target: 4, PID: 7}},
		Cycles:  []Cycle{cycle},
	}
}

func TestCheck_ShipTimeWithNoModelCallIsNotHostGateTime(t *testing.T) {
	got := Check(shipWave(shipWaveShape{buildMinutes: 60, buildModelMinutes: 60, shipMinutes: 40}), checkBounds)
	if got.Status != StatusOK || got.GateShare != 0 {
		t.Errorf("a build of pure model time and a 40 minute ship: status %q gate_share %v, want ok at 0", got.Status, got.GateShare)
	}
}

func TestCheck_BuildHostGatesStillBreachBesideAShipSpan(t *testing.T) {
	got := Check(shipWave(shipWaveShape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20}), checkBounds)
	want := 70.0 / 120.0
	if got.Status != StatusBreach || math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("a build with 70 host minutes and a 20 minute ship: status %q gate_share %v, want a breach at %v", got.Status, got.GateShare, want)
	}
}

func TestCheck_ALockWaitInsideShipDoesNotDiscountTheBuildHostGates(t *testing.T) {
	got := Check(shipWave(shipWaveShape{buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 30, shipLockWait: 20 * time.Minute}), checkBounds)
	want := 70.0 / 130.0
	if math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("a ship lock wait of 20 minutes: gate_share %v, want %v (build host 70 of 130, none of it lock wait)", got.GateShare, want)
	}
}
