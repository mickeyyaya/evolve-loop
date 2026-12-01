package poolrotation_test

import (
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/poolrotation"
)

func observeAll(t *testing.T, steps []step) {
	t.Helper()
	var tr poolrotation.Tracker
	for i, s := range steps {
		var fired bool
		tr, fired = tr.Observe(s.kind, s.close)
		if fired != s.fires {
			t.Errorf("step %d (%q, close %q): fired = %v, want %v", i, s.kind, s.close, fired, s.fires)
		}
	}
}

type step struct {
	kind  string
	close poolrotation.Close
	fires bool
}

func TestTracker_TheFirstFreeTransitionWithACloseFiresOnce(t *testing.T) {
	t.Parallel()
	observeAll(t, []step{
		{poolrotation.KindLaunched, poolrotation.CloseRunCap, false},
		{poolrotation.KindExited, poolrotation.CloseRunCap, false},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, true},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, false},
		{poolrotation.KindHeld, poolrotation.CloseOperatorStop, false},
	})
}

func TestTracker_APoolThatOpensAgainRecordsTheNextClose(t *testing.T) {
	t.Parallel()
	observeAll(t, []step{
		{poolrotation.KindIdle, poolrotation.CloseDiskFloor, true},
		{poolrotation.KindIdle, poolrotation.CloseNone, false},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, true},
	})
	observeAll(t, []step{
		{poolrotation.KindHeld, poolrotation.CloseDiskFloor, true},
		{poolrotation.KindBackfilled, poolrotation.CloseNone, false},
		{poolrotation.KindHeld, poolrotation.CloseRunCap, true},
	})
	observeAll(t, []step{
		{poolrotation.KindIdle, poolrotation.CloseDiskFloor, true},
		{poolrotation.KindLaunched, poolrotation.CloseNone, false},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, true},
	})
}

func TestTracker_OtherTransitionsChangeNothing(t *testing.T) {
	t.Parallel()
	observeAll(t, []step{
		{poolrotation.KindIdle, poolrotation.CloseRunCap, true},
		{poolrotation.KindResupplied, poolrotation.CloseNone, false},
		{poolrotation.KindFloorHold, poolrotation.CloseNone, false},
		{poolrotation.KindExited, poolrotation.CloseNone, false},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, false},
	})
	observeAll(t, []step{
		{poolrotation.KindResupplied, poolrotation.CloseRunCap, false},
		{poolrotation.KindIdle, poolrotation.CloseRunCap, true},
	})
}

func TestTracker_AFreeTransitionWithNoCloseFiresNothing(t *testing.T) {
	t.Parallel()
	observeAll(t, []step{
		{poolrotation.KindIdle, poolrotation.CloseNone, false},
		{poolrotation.KindHeld, poolrotation.CloseNone, false},
	})
}

func TestTracker_ADecisionDoesNotChangeTheReceiver(t *testing.T) {
	t.Parallel()
	var tr poolrotation.Tracker
	next, fired := tr.Observe(poolrotation.KindIdle, poolrotation.CloseRunCap)
	if !fired {
		t.Fatal("the first close must fire")
	}
	if again, fired := tr.Observe(poolrotation.KindIdle, poolrotation.CloseRunCap); !fired || again != next {
		t.Fatalf("the receiver changed: fired %v, state %+v, want the same result as before", fired, again)
	}
}
