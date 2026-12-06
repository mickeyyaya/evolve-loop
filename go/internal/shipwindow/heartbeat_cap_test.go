package shipwindow

import (
	"context"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
)

const landGraceUnderTest = 10 * time.Minute

type cappedHolder struct {
	dir   string
	clock *shipwindowtest.Clock
	beats *shipwindowtest.Beats
	lease *Lease
	lost  chan *LostError
}

func holdUnderCap(t *testing.T) *cappedHolder {
	t.Helper()
	h := &cappedHolder{dir: t.TempDir(), clock: shipwindowtest.NewClock(), beats: shipwindowtest.NewBeats(), lost: make(chan *LostError, 1)}
	o := beatOptions(h.clock, h.beats, 101)
	o.LandGrace = landGraceUnderTest
	o.OnLost = func(e *LostError) { h.lost <- e }
	h.lease = mustAcquire(t, context.Background(), h.dir, o)
	t.Cleanup(func() { _ = h.lease.Release() })
	return h
}

func (h *cappedHolder) beatAfter(t *testing.T, d time.Duration) {
	t.Helper()
	h.clock.Advance(d)
	h.beats.Tick(t, h.clock.Now())
}

func (h *cappedHolder) awaitBeatRecorded(t *testing.T) {
	t.Helper()
	want := h.clock.Now().UTC().Format(time.RFC3339Nano)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if rec, ok, err := readRecord(PathIn(h.dir)); err == nil && ok && rec.HeartbeatAt == want {
			return
		}
		runtime.Gosched()
	}
	t.Fatalf("the heartbeat record never took the beat stamped %s", want)
}

func (h *cappedHolder) requireStillHeldAfter(t *testing.T, d time.Duration, elapsed string) {
	t.Helper()
	h.beatAfter(t, d)
	h.awaitBeatRecorded(t)
	if err := h.lease.Err(); err != nil {
		t.Fatalf("the lease was lost %s: %v", elapsed, err)
	}
	select {
	case e := <-h.lost:
		t.Fatalf("OnLost fired %s: %v", elapsed, e)
	default:
	}
	if _, err := os.Stat(PathIn(h.dir)); err != nil {
		t.Fatalf("the lease file is gone %s: %v", elapsed, err)
	}
}

func (h *cappedHolder) awaitLost(t *testing.T) *LostError {
	t.Helper()
	select {
	case e := <-h.lost:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("the beat did not mark the lease lost")
		return nil
	}
}

func (h *cappedHolder) requireLeaseFileRemoved(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(PathIn(h.dir)); !os.IsNotExist(err) {
		t.Fatalf("the lost holder left the lease file in place (stat err=%v)", err)
	}
}

func TestHeartbeatCap_ALandingHolderThatBeatsIsNotBrokenAtMaxHold(t *testing.T) {
	h := holdUnderCap(t)
	MarkLanding(WithHeld(context.Background(), h.lease))

	h.requireStillHeldAfter(t, DefaultMaxHold, "at MaxHold")
	h.requireStillHeldAfter(t, landGraceUnderTest-time.Minute, "one minute before MaxHold plus the land grace")

	h.beatAfter(t, time.Minute)
	e := h.awaitLost(t)
	if !strings.Contains(e.Reason, "hard cap") {
		t.Fatalf("reason = %q, want the hard cap", e.Reason)
	}
	h.requireLeaseFileRemoved(t)
	if h.lease.Err() == nil {
		t.Fatal("Err() is nil after the cap plus the land grace")
	}
}

func TestHeartbeatCap_AHolderThatIsNotLandingIsBrokenAtMaxHold(t *testing.T) {
	h := holdUnderCap(t)

	h.beatAfter(t, DefaultMaxHold)

	e := h.awaitLost(t)
	if !strings.Contains(e.Reason, "hard cap") {
		t.Fatalf("reason = %q, want the hard cap", e.Reason)
	}
	h.requireLeaseFileRemoved(t)
}

func TestHeartbeatCap_AHolderThatMarkedLandingAfterTheCapStaysLost(t *testing.T) {
	h := holdUnderCap(t)
	h.beatAfter(t, DefaultMaxHold)
	h.awaitLost(t)

	MarkLanding(WithHeld(context.Background(), h.lease))

	if h.lease.Err() == nil {
		t.Fatal("marking the land step revived a lease the cap had already taken")
	}
	h.requireLeaseFileRemoved(t)
}

func TestHeartbeatCap_AHolderThatDoesNotBeatIsBrokenByAWaiterAtMaxHoldEvenWhenLanding(t *testing.T) {
	dir := t.TempDir()
	clock := shipwindowtest.NewClock()
	silent := mustAcquire(t, context.Background(), dir, beatOptions(clock, shipwindowtest.NewBeats(), 101))
	defer func() { _ = silent.Release() }()
	MarkLanding(WithHeld(context.Background(), silent))
	clock.Advance(DefaultMaxHold)

	var broken []StaleHolder
	sibOpts := beatOptions(clock, shipwindowtest.NewBeats(), 202)
	sibOpts.OnStaleBreak = func(h StaleHolder) { broken = append(broken, h) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sibling, err := Acquire(ctx, dir, sibOpts)
	if err != nil {
		t.Fatalf("a waiter could not take the lease of a holder that stopped beating: %v", err)
	}
	defer func() { _ = sibling.Release() }()

	if len(broken) != 1 || broken[0].OwnerPID != 101 {
		t.Fatalf("stale breaks = %+v, want one break of pid 101", broken)
	}
}

func TestHeartbeatCap_TheLostErrorNamesTheStepOfTheHolder(t *testing.T) {
	cases := map[string]struct {
		mark      bool
		advance   time.Duration
		foreign   bool
		wantStep  string
		wantField string
	}{
		"hold at the cap":           {advance: DefaultMaxHold, wantStep: StepHold, wantField: "hold"},
		"land past the cap":         {mark: true, advance: DefaultMaxHold + landGraceUnderTest, wantStep: StepLand, wantField: "land"},
		"land with a foreign token": {mark: true, advance: 5 * time.Minute, foreign: true, wantStep: StepLand, wantField: "land"},
		"hold with a foreign token": {advance: 5 * time.Minute, foreign: true, wantStep: StepHold, wantField: "hold"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := holdUnderCap(t)
			if tc.mark {
				MarkLanding(WithHeld(context.Background(), h.lease))
			}
			if tc.foreign {
				foreign := `{"owner_pid":202,"heartbeat_at":"2026-11-21T00:00:00Z","token":"foreign"}` + "\n"
				if err := os.WriteFile(PathIn(h.dir), []byte(foreign), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			h.beatAfter(t, tc.advance)

			e := h.awaitLost(t)
			if e.Step != tc.wantStep {
				t.Errorf("LostError.Step = %q, want %q", e.Step, tc.wantStep)
			}
			f := e.Fields()
			if f["step"] != tc.wantField || f["role"] != "holder" || f["reason"] != e.Reason {
				t.Errorf("Fields() = %v, want step=%s with role=holder and the reason", f, tc.wantField)
			}
			if got, ok := h.lease.Err().(*LostError); !ok || got.Step != tc.wantStep {
				t.Errorf("lease.Err() = %v, want a *LostError of step %q", h.lease.Err(), tc.wantStep)
			}
		})
	}
}

func TestHeartbeatCap_MarkLandingWithoutALeaseInTheContextChangesNothing(t *testing.T) {
	MarkLanding(context.Background())
	if err := HeldErr(context.Background()); err != nil {
		t.Fatalf("HeldErr = %v for a context with no lease", err)
	}
}

func TestHeartbeatCap_TheLandGraceHasOneDefaultHome(t *testing.T) {
	if DefaultLandGrace <= 0 {
		t.Fatalf("DefaultLandGrace = %v, want a positive grace", DefaultLandGrace)
	}
	if got := (Options{}).normalized().LandGrace; got != DefaultLandGrace {
		t.Fatalf("normalized LandGrace = %v, want DefaultLandGrace %v", got, DefaultLandGrace)
	}
	if got := (Options{LandGrace: landGraceUnderTest}).normalized().LandGrace; got != landGraceUnderTest {
		t.Fatalf("an explicit LandGrace became %v, want %v", got, landGraceUnderTest)
	}
}
