package panestream

import (
	"testing"
	"time"
)

func TestSeatHealth_ClassifySeatNamesAWaitOnTheVerificationLock(t *testing.T) {
	t.Parallel()
	window := 10 * time.Minute
	cases := []struct {
		name  string
		facts SeatFacts
		want  SeatHealth
	}{
		{"a live seat at its prompt that waits on the lock is waiting-on-lock", SeatFacts{SessionAlive: true, RunOpen: true, Busy: false, WaitingOnLock: true, StallWindow: window}, SeatWaitingOnLock},
		{"a live seat at its prompt with no wait note stays blocked", SeatFacts{SessionAlive: true, RunOpen: true, Busy: false, StallWindow: window}, SeatBlocked},
		{"a deliverable outranks the wait note", SeatFacts{SessionAlive: true, RunOpen: true, DeliverableExists: true, WaitingOnLock: true, StallWindow: window}, SeatIdle},
		{"a dead session with an open run is a zombie whatever its last pane said", SeatFacts{SessionAlive: false, RunOpen: true, WaitingOnLock: true, StallWindow: window}, SeatZombie},
		{"a dead session whose run closed is idle whatever its last pane said", SeatFacts{SessionAlive: false, RunOpen: false, WaitingOnLock: true, StallWindow: window}, SeatIdle},
	}
	for _, c := range cases {
		if got := ClassifySeat(c.facts); got != c.want {
			t.Errorf("%s: ClassifySeat(%+v) = %s, want %s", c.name, c.facts, got, c.want)
		}
	}
}

func TestSeatHealth_TheWaitingStateIsNamedWaitingOnLock(t *testing.T) {
	t.Parallel()
	if got := SeatWaitingOnLock.String(); got != "waiting-on-lock" {
		t.Errorf("SeatWaitingOnLock.String() = %q, want %q", got, "waiting-on-lock")
	}
	for _, other := range []SeatHealth{SeatWorking, SeatBlocked, SeatStalled, SeatZombie, SeatIdle} {
		if other == SeatWaitingOnLock {
			t.Errorf("SeatWaitingOnLock shares its value with %s", other)
		}
	}
}
