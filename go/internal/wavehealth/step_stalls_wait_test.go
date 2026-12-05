package wavehealth

import (
	"strings"
	"testing"
	"time"
)

func waitingLane(name string, lastBeatAge time.Duration) LaneWait {
	return LaneWait{
		Lane: name, LastBeat: checkTime.Add(-lastBeatAge), Beat: 5 * time.Minute, Wait: 56 * time.Minute,
		Position: 3, QueueLen: 6, OwnerPID: 96739,
	}
}

func TestEvaluate_A5ListsTheLanesThatWaitForTheShipWindow(t *testing.T) {
	t.Parallel()
	s := healthy()
	s.Waits = Have([]LaneWait{waitingLane("lane-w", 2*time.Minute)})

	r := Evaluate(s)

	wantStep(t, r, "A5", ResultOK, "0 LOOP_ORCH_LANE_STALLED line(s) in the wave; 1 lane(s) waiting for the ship window: lane-w (3 of 6, waited 56m, owner 96739)")
}

func TestEvaluate_A5GivesBrakeOnlyForSilentLanesWithNoLiveWait(t *testing.T) {
	t.Parallel()
	s := healthy()
	s.Waits = Have([]LaneWait{waitingLane("wait-a", time.Minute), waitingLane("wait-b", time.Minute), waitingLane("wait-c", time.Minute)})
	s.Stalls = Have(stallLines(2))
	wantStep(t, Evaluate(s), "A5", ResultOK, "3 lane(s) waiting for the ship window")

	s.Stalls = Have(stallLines(3))
	r := Evaluate(s)

	wantStep(t, r, "A5", ResultBrake, "lanes lane-0, lane-1, lane-2; STALL; 3 lane(s) waiting for the ship window")
}

func TestEvaluate_A5DoesNotListALaneGrantedAfterItsLastBeat(t *testing.T) {
	t.Parallel()
	s := healthy()
	granted := waitingLane("lane-g", 2*time.Minute)
	granted.LastActive = granted.LastBeat.Add(time.Second)
	s.Waits = Have([]LaneWait{granted})

	if reading := step(t, Evaluate(s), "A5").Reading; strings.Contains(reading, "waiting") {
		t.Errorf("a lane granted after its last beat holds the window and does not wait: %q", reading)
	}
}

func TestEvaluate_A5DoesNotListALaneWhoseLastBeatIsOlderThanTwoBeats(t *testing.T) {
	t.Parallel()
	s := healthy()
	s.Waits = Have([]LaneWait{waitingLane("lane-fresh", 10*time.Minute-time.Second), waitingLane("lane-old", 10*time.Minute)})

	reading := step(t, Evaluate(s), "A5").Reading

	if !strings.Contains(reading, "1 lane(s) waiting for the ship window: lane-fresh") || strings.Contains(reading, "lane-old") {
		t.Errorf("only the lane with a beat younger than two beats waits: %q", reading)
	}
}

func TestLaneWait_WaitingNeedsABeatAfterTheGrantYoungerThanTwoBeats(t *testing.T) {
	t.Parallel()
	beat := 5 * time.Minute
	for name, tc := range map[string]struct {
		w    LaneWait
		want bool
	}{
		"no beat":                  {LaneWait{Beat: beat}, false},
		"a fresh beat":             {LaneWait{LastBeat: checkTime.Add(-time.Minute), Beat: beat}, true},
		"beat at the activity":     {LaneWait{LastBeat: checkTime.Add(-time.Minute), LastActive: checkTime.Add(-time.Minute), Beat: beat}, false},
		"activity before the beat": {LaneWait{LastBeat: checkTime.Add(-time.Minute), LastActive: checkTime.Add(-time.Hour), Beat: beat}, true},
		"a beat of two beats ago":  {LaneWait{LastBeat: checkTime.Add(-2 * beat), Beat: beat}, false},
		"no beat interval":         {LaneWait{LastBeat: checkTime.Add(-time.Second)}, false},
	} {
		if got := tc.w.Waiting(checkTime); got != tc.want {
			t.Errorf("%s: Waiting = %v, want %v", name, got, tc.want)
		}
	}
}

func TestEvaluate_A5ShowsAtMostFiveWaitingLanes(t *testing.T) {
	t.Parallel()
	s := healthy()
	var lanes []LaneWait
	for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		lanes = append(lanes, waitingLane("wait-"+n, time.Minute))
	}
	s.Waits = Have(lanes)

	reading := step(t, Evaluate(s), "A5").Reading

	if !strings.Contains(reading, "7 lane(s) waiting for the ship window: ") || !strings.Contains(reading, "wait-e") || strings.Contains(reading, "wait-f") {
		t.Errorf("the reading counts every waiting lane and names five: %q", reading)
	}
}
