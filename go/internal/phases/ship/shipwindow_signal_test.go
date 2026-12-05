package ship

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func windowEvents(center *signalcenter.Center) chan signalcenter.Event {
	events := make(chan signalcenter.Event, 8)
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == signalcenter.CodeShipWindowAcquired || e.Code == signalcenter.CodeShipWindowReleased {
			events <- e
		}
	})
	return events
}

func nextWindowEvent(t *testing.T, events chan signalcenter.Event) signalcenter.Event {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("the ship holder emitted no further ship-window signal")
	}
	return signalcenter.Event{}
}

func TestEnterShipWindow_EmitsTheGrantAndTheReleaseWithTheHolderAndTheClockTimes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := windowEvents(center)
	opts := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 7, RunID: "run-7", Signals: center, ShipWindow: windowOptions(clock, beats, nil, 101)}

	_, release := enterShipWindow(context.Background(), opts, &RunResult{})
	clock.Advance(5 * time.Minute)
	release()

	granted := nextWindowEvent(t, events)
	if granted.Code != signalcenter.CodeShipWindowAcquired || granted.Module != signalcenter.ModuleShip || granted.Kind != signalcenter.KindShipWarning ||
		granted.Severity != signalcenter.SeverityInfo || granted.Cycle != 7 || granted.RunID != "run-7" ||
		granted.Fields["holder"] != "ship" || granted.Fields["wait_ms"] != "0" || granted.Fields["outcome"] != "acquired" {
		t.Errorf("grant signal = %+v, want an INFO ship.warning of holder ship, wait_ms 0, outcome acquired", granted)
	}
	released := nextWindowEvent(t, events)
	if released.Code != signalcenter.CodeShipWindowReleased || released.Module != signalcenter.ModuleShip || released.Kind != signalcenter.KindShipWarning ||
		released.Severity != signalcenter.SeverityInfo || released.Cycle != 7 ||
		released.Fields["holder"] != "ship" || released.Fields["hold_ms"] != "300000" || released.Fields["outcome"] != "released" {
		t.Errorf("release signal = %+v, want an INFO ship.warning of holder ship, hold_ms 300000, outcome released", released)
	}
}

func TestEnterShipWindow_EmitsTheEventsOfTheSharedShipWindowSignal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := windowEvents(center)
	opts := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 10, RunID: "run-10", Signals: center, ShipWindow: windowOptions(clock, beats, nil, 101)}

	_, release := enterShipWindow(context.Background(), opts, &RunResult{})
	clock.Advance(2 * time.Minute)
	release()

	s := core.ShipWindowSignal{Cycle: 10, RunID: "run-10", Origin: "enterShipWindow", Holder: shipwindow.HolderShip}
	for _, built := range []signalcenter.Event{
		s.Acquired(shipwindow.Acquired{Outcome: shipwindow.OutcomeAcquired}),
		s.Released(shipwindow.Released{Hold: 2 * time.Minute, Outcome: shipwindow.OutcomeReleased}),
	} {
		want, _ := signalcenter.Normalize(built)
		got := nextWindowEvent(t, events)
		got.Seq, got.PID, got.SchemaVersion, got.TS = 0, 0, "", ""
		if !reflect.DeepEqual(got, want) {
			t.Errorf("the ship holder emitted %+v, want the shared ship-window event %+v", got, want)
		}
	}
}

func TestEnterShipWindow_ACancelledWaitEmitsAWarnWithTheWaitAndNoRelease(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	evolveDir := filepath.Join(root, ".evolve")
	peer, err := shipwindow.Acquire(context.Background(), evolveDir, windowOptions(clock, beats, nil, 101))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Release() }()
	center := signalcenter.New()
	events := windowEvents(center)
	probe := shipwindowtest.NewProbe()
	opts := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 8, Signals: center, ShipWindow: windowOptions(clock, beats, probe, 202)}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	probe.Drain()
	go func() {
		_, release := enterShipWindow(ctx, opts, &RunResult{})
		release()
		close(done)
	}()
	probe.WaitPolls(t, 2)
	clock.Advance(30 * time.Second)
	cancel()
	<-done

	e := nextWindowEvent(t, events)
	if e.Code != signalcenter.CodeShipWindowAcquired || e.Severity != signalcenter.SeverityWarn || e.Fields["wait_ms"] != "30000" || e.Fields["outcome"] != "cancelled" {
		t.Errorf("signal = %+v, want a WARN grant signal with wait_ms 30000 and outcome cancelled", e)
	}
	select {
	case extra := <-events:
		t.Errorf("a lane that never held the window emitted %+v", extra)
	default:
	}
}

func TestEnterShipWindow_AShipWaitEmitsTheWaitBeat(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beatsA, beatsB, probeB := shipwindowtest.NewClock(), shipwindowtest.NewBeats(), shipwindowtest.NewBeats(), shipwindowtest.NewProbe()
	laneA := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 1, ShipWindow: windowOptions(clock, beatsA, nil, 101)}
	center := signalcenter.New()
	waiting := make(chan signalcenter.Event, 8)
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == signalcenter.CodeShipWindowWaiting {
			waiting <- e
		}
	})
	laneB := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 2, Signals: center, ShipWindow: windowOptions(clock, beatsB, probeB, 202)}
	_, releaseA := enterShipWindow(context.Background(), laneA, &RunResult{})
	entered := make(chan func(), 1)
	probeB.Drain()
	go func() {
		_, releaseB := enterShipWindow(context.Background(), laneB, &RunResult{})
		entered <- releaseB
	}()

	probeB.WaitPolls(t, 1)
	shipwindowtest.Lanes{Clock: clock, Holder: beatsA, Waiter: probeB}.Step(t, 5*time.Minute)

	select {
	case e := <-waiting:
		if e.Cycle != 2 || e.Fields["holder"] != "ship" || e.Fields["wait_ms"] != "300000" || e.Fields["owner_pid"] != "101" {
			t.Errorf("wait beat = %+v, want cycle 2, holder ship, wait_ms 300000, owner 101", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the ship waiter emitted no wait beat")
	}
	releaseA()
	releaseB := <-entered
	releaseB()
}

func TestEnterShipWindow_ALostLeaseReleasesWithAWarn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := windowEvents(center)
	lost := make(chan struct{}, 1)
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == CodeShipWindowLeaseBroken {
			lost <- struct{}{}
		}
	})
	opts := &Options{Class: ClassCycle, ProjectRoot: root, CycleID: 9, Signals: center, ShipWindow: windowOptions(clock, beats, nil, 101)}
	_, release := enterShipWindow(context.Background(), opts, &RunResult{})
	clock.Advance(shipwindow.DefaultMaxHold)
	beats.Tick(t, clock.Now())
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("the holder was not told that its lease passed the hard cap")
	}

	release()

	nextWindowEvent(t, events)
	e := nextWindowEvent(t, events)
	if e.Code != signalcenter.CodeShipWindowReleased || e.Severity != signalcenter.SeverityWarn || e.Fields["outcome"] != "lost" {
		t.Errorf("signal = %+v, want a WARN release signal with outcome lost", e)
	}
}
