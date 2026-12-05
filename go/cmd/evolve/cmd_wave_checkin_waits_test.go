package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/wave"
	"github.com/mickeyyaya/evolve-loop/go/internal/wavehealth"
)

var wave197Fixture = checkinFixture{name: "wave197", pid: 97000}

const wave197CheckinAt = "2026-12-04T03:25:00Z"

func TestWaveCheckin_Wave197LanesThatWaitAreListedAndDoNotBrake(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave197Fixture)

	run := p.run(at(t, wave197CheckinAt), checkinGreenCI, "--json")
	reading := stepReading(t, run, "A5")

	if got := rowResult(p.run(at(t, wave197CheckinAt), checkinGreenCI).stdout, "A5"); got != "OK" {
		t.Fatalf("A5 = %q, want OK for lanes that wait behind a live holder: %s", got, reading)
	}
	for _, want := range []string{
		"5 LOOP_ORCH_LANE_STALLED line(s) in the wave; 5 line(s) recovered",
		"3 lane(s) waiting for the ship window",
		"killed-pack-leaves-a-stale-index-lock-that-fails-ship (2 of 4, waited 75m, owner 96739)",
		"local-boundary-stamp-commit-leaves-the-head-without-a-record (3 of 4, waited 60m, owner 96739)",
		"marketplace-poll-claims-a-refresh-that-production-never-runs (4 of 4, waited 40m, owner 96739)",
	} {
		if !strings.Contains(reading, want) {
			t.Errorf("A5 reading lacks %q:\n%s", want, reading)
		}
	}
	for _, granted := range []string{"every-build-tag-in-the-tree-compiles-in-ci (", "claude-usage-probe-readings-disagree ("} {
		if strings.Contains(reading, granted) {
			t.Errorf("a lane that holds or held the window is listed as waiting (%s):\n%s", granted, reading)
		}
	}
}

func TestWaveCheckin_Wave197WithoutTheBeatsIsTheBrakeOfTheWave(t *testing.T) {
	t.Parallel()
	p := newCheckinPlane(t, wave197Fixture)
	for _, cycle := range []string{"2766", "2768", "2769", "2770"} {
		path := filepath.Join(p.evolveDir(), "runs", "cycle-"+cycle, signalcenter.StreamFileName)
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var kept []string
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			if !strings.Contains(line, "SHIP_WINDOW_WAITING") && !strings.Contains(line, "SHIP_WINDOW_ACQUIRED") {
				kept = append(kept, line)
			}
		}
		if err := os.WriteFile(path, []byte(strings.Join(kept, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	run := p.run(at(t, wave197CheckinAt), checkinGreenCI)

	if got := rowResult(run.stdout, "A5"); got != "BRAKE" {
		t.Fatalf("A5 = %q, want BRAKE for four silent lanes with no beat:\n%s", got, run.stdout)
	}
}

func TestLaneWaitsOf_ListsEachBeatenCycleUnderItsLane(t *testing.T) {
	t.Parallel()
	beaten := wave.Cycle{ID: 1, Todo: "lane-x", ShipWait: wave.ShipWait{
		LastBeat: at(t, "2026-12-04T03:20:00Z"), LastActive: at(t, "2026-12-04T03:01:00Z"),
		Beat: 5 * time.Minute, Wait: 90 * time.Second, Position: 2, QueueLen: 5, OwnerPID: 77,
	}}
	granted := wave.Cycle{ID: 2, Todo: "lane-y", ShipWait: wave.ShipWait{LastActive: at(t, "2026-12-04T03:01:00Z")}}

	got := laneWaitsOf(wave.WaveRead{Cycles: []wave.Cycle{beaten, granted, {ID: 3, Todo: "lane-z"}}})

	want := []wavehealth.LaneWait{{
		Lane: "lane-x", LastBeat: beaten.ShipWait.LastBeat, LastActive: beaten.ShipWait.LastActive,
		Beat: 5 * time.Minute, Wait: 90 * time.Second, Position: 2, QueueLen: 5, OwnerPID: 77,
	}}
	if !got.Known || len(got.Value) != 1 || got.Value[0] != want[0] {
		t.Fatalf("waits = %+v, want only the beaten lane: %+v", got, want)
	}
}

func TestLaneWaitsOf_AnUnreadableCycleStreamMakesTheWaitsUnknown(t *testing.T) {
	t.Parallel()
	failed := wave.WaveRead{Failures: []wave.ReadFailure{{Path: filepath.Join("runs", "cycle-7", signalcenter.StreamFileName), Err: errors.New("torn")}}}

	if got := laneWaitsOf(failed); got.Known {
		t.Fatalf("waits = %+v, want unknown: a lane with an unreadable stream must not read as not waiting", got)
	}
}

func TestLaneWaitsOf_AFailureOnAnotherFileKeepsTheWaitsKnown(t *testing.T) {
	t.Parallel()
	other := wave.WaveRead{Failures: []wave.ReadFailure{{Path: filepath.Join("runs", "cycle-7", "cycle-state.json"), Err: errors.New("torn")}}}

	if got := laneWaitsOf(other); !got.Known || len(got.Value) != 0 {
		t.Fatalf("waits = %+v, want known and empty", got)
	}
}
