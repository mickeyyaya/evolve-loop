//go:build acs

package cycle2818

import (
	"math"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanetime"
)

var ceilings = lanetime.Bounds{MinLiveShare: 0.8, MaxGateShare: 0.25}

var waveClock = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

type gateWaveShape struct {
	number            int
	buildMinutes      int
	buildModelMinutes int
	shipMinutes       int
	shipLockWait      time.Duration
	open              bool
}

func gateWave(s gateWaveShape) lanetime.WaveInput {
	start := waveClock.Add(time.Duration(s.number) * 24 * time.Hour)
	buildEnd := start.Add(time.Duration(s.buildMinutes) * time.Minute)
	shipEnd := buildEnd.Add(time.Duration(s.shipMinutes) * time.Minute)
	cycle := lanetime.Cycle{
		ID: s.number,
		Spans: []lanetime.Span{
			{Phase: "build", Start: start, End: buildEnd, Verdict: "PASS"},
			{Phase: "ship", Start: buildEnd, End: shipEnd, Verdict: "PASS"},
		},
		Calls: []lanetime.Call{{Phase: "build", Start: start, End: start.Add(time.Duration(s.buildModelMinutes) * time.Minute)}},
	}
	if s.shipLockWait > 0 {
		cycle.LockWaits = []lanetime.LockWait{{At: buildEnd.Add(time.Minute), Wait: s.shipLockWait}}
	}
	in := lanetime.WaveInput{
		Number:  s.number,
		PID:     7,
		Start:   start,
		Samples: []lanetime.Sample{{At: start, Live: 4, Target: 4, PID: 7}},
		Cycles:  []lanetime.Cycle{cycle},
	}
	if !s.open {
		in.End = start.Add(20 * time.Hour)
	}
	return in
}

func hostBoundWave(number int) lanetime.WaveInput {
	return gateWave(gateWaveShape{number: number, buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20})
}

func healthyWave(number int) lanetime.WaveInput {
	return gateWave(gateWaveShape{number: number, buildMinutes: 100, buildModelMinutes: 95, shipMinutes: 20})
}

func verdictsOf(waves ...lanetime.WaveInput) []lanetime.Verdict {
	out := make([]lanetime.Verdict, len(waves))
	for i, w := range waves {
		out[i] = lanetime.Check(w, ceilings)
	}
	return out
}

func TestC2818_001_NewestWaveOkClosesTheBreachRun(t *testing.T) {
	verdicts := verdictsOf(hostBoundWave(161), hostBoundWave(162), hostBoundWave(163), healthyWave(164))
	if verdicts[2].Status != lanetime.StatusBreach {
		t.Fatalf("wave 163 status %q, want breach: the fixture must model the host-bound waves", verdicts[2].Status)
	}
	if got := verdicts[3].Status; got != lanetime.StatusOK {
		t.Errorf("newest wave status %q, want ok", got)
	}
	if run := lanetime.BreachRun(verdicts); len(run) != 0 {
		t.Errorf("breach run after an ok newest wave has %d wave(s), want 0", len(run))
	}
}

func TestC2818_002_NewestWaveStillOpenIsLeftOutAndDoesNotAlarm(t *testing.T) {
	open := gateWave(gateWaveShape{number: 165, buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 20, open: true})
	verdicts := verdictsOf(hostBoundWave(161), healthyWave(162), open)
	if got := verdicts[2].Status; got != lanetime.StatusLeftOut {
		t.Errorf("open newest wave status %q, want left_out", got)
	}
	if run := lanetime.BreachRun(verdicts); len(run) >= lanetime.BreachRunToAlarm {
		t.Errorf("breach run of %d wave(s) reaches the alarm of %d", len(run), lanetime.BreachRunToAlarm)
	}
}

func TestC2818_003_NewestWaveStillInBreachKeepsTheRunAlarming(t *testing.T) {
	verdicts := verdictsOf(healthyWave(160), hostBoundWave(161), hostBoundWave(162), hostBoundWave(163))
	run := lanetime.BreachRun(verdicts)
	if len(run) != 3 || run[0].Wave != 161 {
		t.Fatalf("breach run = %+v, want waves 161 to 163", run)
	}
	if len(run) < lanetime.BreachRunToAlarm {
		t.Errorf("a run of %d breached waves is below the alarm of %d", len(run), lanetime.BreachRunToAlarm)
	}
}

func TestC2818_004_GateShareCountsBuildHostTimeAndNeitherShipTimeNorShipLockWait(t *testing.T) {
	got := lanetime.Check(gateWave(gateWaveShape{
		number: 170, buildMinutes: 100, buildModelMinutes: 30, shipMinutes: 40, shipLockWait: 20 * time.Minute,
	}), ceilings)
	want := 70.0 / 140.0
	if math.Abs(got.GateShare-want) > 1e-9 {
		t.Errorf("gate share %v, want %v (70 host minutes of build over a 140 minute span)", got.GateShare, want)
	}
	if got.Status != lanetime.StatusBreach {
		t.Errorf("status %q, want breach above the 25%% ceiling", got.Status)
	}
}

func TestC2818_005_ModelBoundBuildWithALongShipIsNotAGateBreach(t *testing.T) {
	got := lanetime.Check(gateWave(gateWaveShape{number: 171, buildMinutes: 60, buildModelMinutes: 60, shipMinutes: 40}), ceilings)
	if got.Status != lanetime.StatusOK || got.GateShare != 0 {
		t.Errorf("status %q gate share %v, want ok at 0: ship time is not host gate time", got.Status, got.GateShare)
	}
}
