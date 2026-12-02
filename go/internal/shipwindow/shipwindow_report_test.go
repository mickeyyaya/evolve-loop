package shipwindow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
)

func waitUntilQueued(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if entries, err := os.ReadDir(filepath.Join(dir, queueDirName)); err == nil && len(entries) > 0 {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the waiting lane never queued its ticket")
}

type queuedAcquire struct {
	lease *Lease
	err   error
	got   []Acquired
	rel   []Released
}

func acquireBehindAPeer(t *testing.T, clock *shipwindowtest.Clock, beats *shipwindowtest.Beats, ctx context.Context, dir string, end func(peer *Lease)) *queuedAcquire {
	t.Helper()
	peer := mustAcquire(t, context.Background(), dir, beatOptions(clock, beats, 101))
	t.Cleanup(func() { _ = peer.Release() })
	out := &queuedAcquire{}
	opts := beatOptions(clock, beats, 202)
	opts.OnAcquired = func(a Acquired) { out.got = append(out.got, a) }
	opts.OnReleased = func(r Released) { out.rel = append(out.rel, r) }
	done := make(chan struct{})
	go func() {
		out.lease, out.err = Acquire(ctx, dir, opts)
		close(done)
	}()
	waitUntilQueued(t, dir)
	end(peer)
	<-done
	return out
}

func TestAcquire_ReportsTheWaitBehindAPeerOnTheClockOfThePackage(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()

	out := acquireBehindAPeer(t, clock, beats, context.Background(), dir, func(peer *Lease) {
		clock.Advance(90 * time.Second)
		if err := peer.Release(); err != nil {
			t.Fatal(err)
		}
	})

	if out.err != nil {
		t.Fatalf("Acquire: %v", out.err)
	}
	defer func() { _ = out.lease.Release() }()
	if len(out.got) != 1 || out.got[0].Wait != 90*time.Second || out.got[0].Outcome != OutcomeAcquired {
		t.Fatalf("OnAcquired = %+v, want one report of a 90s wait with outcome acquired", out.got)
	}
}

func TestAcquire_ReportsACancelledWaitAndStillReturnsTheContextError(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	out := acquireBehindAPeer(t, clock, beats, ctx, dir, func(*Lease) {
		clock.Advance(30 * time.Second)
		cancel()
	})

	if !errors.Is(out.err, context.Canceled) || out.lease != nil {
		t.Fatalf("Acquire = (%v, %v), want a nil lease and context.Canceled", out.lease, out.err)
	}
	if len(out.got) != 1 || out.got[0].Wait != 30*time.Second || out.got[0].Outcome != OutcomeCancelled {
		t.Fatalf("OnAcquired = %+v, want one report of a 30s wait with outcome cancelled", out.got)
	}
}

func TestAcquire_ReportsAFailedAcquisitionAsAnError(t *testing.T) {
	dir := t.TempDir()
	clock := shipwindowtest.NewClock()
	prev := marshalRecord
	t.Cleanup(func() { marshalRecord = prev })
	marshalRecord = func(any) ([]byte, error) { return nil, errors.New("boom") }
	var got []Acquired

	_, err := Acquire(context.Background(), dir, Options{Now: clock.Now, OnAcquired: func(a Acquired) { got = append(got, a) }})

	if err == nil {
		t.Fatal("Acquire succeeded with a failing record writer")
	}
	if len(got) != 1 || got[0].Outcome != OutcomeError || got[0].Wait != 0 {
		t.Fatalf("OnAcquired = %+v, want one report with outcome error", got)
	}
}

func TestAcquire_ReportsAnUncontestedGrantWithAZeroWait(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	var got []Acquired
	o := beatOptions(clock, beats, 101)
	o.OnAcquired = func(a Acquired) { got = append(got, a) }

	l := mustAcquire(t, context.Background(), dir, o)
	defer func() { _ = l.Release() }()

	if len(got) != 1 || got[0].Wait != 0 || got[0].Outcome != OutcomeAcquired {
		t.Fatalf("OnAcquired = %+v, want one report of a zero wait", got)
	}
}

func TestRelease_ReportsTheHoldFromTheGrant(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	var got []Released
	o := beatOptions(clock, beats, 101)
	o.OnReleased = func(r Released) { got = append(got, r) }
	l := mustAcquire(t, context.Background(), dir, o)

	clock.Advance(7 * time.Minute)
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].Hold != 7*time.Minute || got[0].Outcome != OutcomeReleased {
		t.Fatalf("OnReleased = %+v, want one report of a 7m hold with outcome released", got)
	}
}

func TestRelease_ReportsALeaseThatPassedTheHardCapAsLost(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	lost := make(chan *LostError, 1)
	var got []Released
	o := beatOptions(clock, beats, 101)
	o.OnLost = func(e *LostError) { lost <- e }
	o.OnReleased = func(r Released) { got = append(got, r) }
	l := mustAcquire(t, context.Background(), dir, o)
	clock.Advance(DefaultMaxHold)
	beats.Tick(t, clock.Now())
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("a holder at the hard cap was not marked lost")
	}

	if err := l.Release(); err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 || got[0].Hold != DefaultMaxHold || got[0].Outcome != OutcomeLost {
		t.Fatalf("OnReleased = %+v, want one report of a hold of the hard cap with outcome lost", got)
	}
}

func TestRelease_NeedsNoCallbackAndStillReleases(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	l := mustAcquire(t, context.Background(), dir, beatOptions(clock, beats, 101))

	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(PathIn(dir)); !os.IsNotExist(err) {
		t.Fatalf("Release left the lease in place (stat err=%v)", err)
	}
}

func TestRelease_TheHoldStartsAtTheGrantAndNotAtTheRequest(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()

	out := acquireBehindAPeer(t, clock, beats, context.Background(), dir, func(peer *Lease) {
		clock.Advance(90 * time.Second)
		if err := peer.Release(); err != nil {
			t.Fatal(err)
		}
	})
	if out.err != nil {
		t.Fatalf("Acquire: %v", out.err)
	}
	clock.Advance(7 * time.Minute)
	if err := out.lease.Release(); err != nil {
		t.Fatal(err)
	}

	if len(out.rel) != 1 || out.rel[0].Hold != 7*time.Minute {
		t.Fatalf("OnReleased = %+v, want one report of a 7m hold that excludes the 90s wait", out.rel)
	}
}

func TestRelease_ReportsOnlyTheFirstCall(t *testing.T) {
	dir := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	var got []Released
	o := beatOptions(clock, beats, 101)
	o.OnReleased = func(r Released) { got = append(got, r) }
	l := mustAcquire(t, context.Background(), dir, o)

	for range 2 {
		if err := l.Release(); err != nil {
			t.Fatal(err)
		}
	}

	if len(got) != 1 {
		t.Fatalf("OnReleased fired %d times for two Release calls, want 1", len(got))
	}
}

func TestAcquireOutcome_ADeadlineIsACancelledWaitAndOtherErrorsAreErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"none":             {nil, OutcomeAcquired},
		"canceled":         {context.Canceled, OutcomeCancelled},
		"deadline":         {context.DeadlineExceeded, OutcomeCancelled},
		"wrapped deadline": {fmt.Errorf("wait: %w", context.DeadlineExceeded), OutcomeCancelled},
		"other":            {errors.New("boom"), OutcomeError},
	} {
		t.Run(name, func(t *testing.T) {
			if got := acquireOutcome(tc.err); got != tc.want {
				t.Errorf("acquireOutcome(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestAcquired_FieldsAndAbnormalAreTheOneSchemaOfBothHolders(t *testing.T) {
	ok := Acquired{Wait: 1500 * time.Millisecond, Outcome: OutcomeAcquired}
	bad := Acquired{Outcome: OutcomeCancelled}

	got := ok.Fields(HolderRecovery)

	want := map[string]string{"holder": "recovery", "wait_ms": "1500", "outcome": "acquired"}
	if len(got) != len(want) || got["holder"] != want["holder"] || got["wait_ms"] != want["wait_ms"] || got["outcome"] != want["outcome"] {
		t.Errorf("Fields = %v, want %v", got, want)
	}
	if ok.Abnormal() || !bad.Abnormal() {
		t.Errorf("Abnormal: acquired %v, cancelled %v; want false and true", ok.Abnormal(), bad.Abnormal())
	}
}

func TestReleased_FieldsAndAbnormalAreTheOneSchemaOfBothHolders(t *testing.T) {
	ok := Released{Hold: 2 * time.Second, Outcome: OutcomeReleased}
	bad := Released{Outcome: OutcomeLost}

	got := ok.Fields(HolderShip)

	want := map[string]string{"holder": "ship", "hold_ms": "2000", "outcome": "released"}
	if len(got) != len(want) || got["holder"] != want["holder"] || got["hold_ms"] != want["hold_ms"] || got["outcome"] != want["outcome"] {
		t.Errorf("Fields = %v, want %v", got, want)
	}
	if ok.Abnormal() || !bad.Abnormal() {
		t.Errorf("Abnormal: released %v, lost %v; want false and true", ok.Abnormal(), bad.Abnormal())
	}
}
