package core

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func recoveryWindowEvents(center *signalcenter.Center) chan signalcenter.Event {
	events := make(chan signalcenter.Event, 8)
	watched := map[signalcenter.Code]bool{signalcenter.CodeShipWindowAcquired: true, signalcenter.CodeShipWindowReleased: true}
	center.Subscribe(func(e signalcenter.Event) {
		if watched[e.Code] {
			events <- e
		}
	})
	return events
}

func nextRecoveryWindowEvent(t *testing.T, events chan signalcenter.Event) signalcenter.Event {
	t.Helper()
	select {
	case e := <-events:
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("the recovery holder emitted no further ship-window signal")
	}
	return signalcenter.Event{}
}

func TestHoldShipWindow_EmitsTheGrantAndTheReleaseWithHolderRecovery(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := recoveryWindowEvents(center)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithSignalCenter(center), WithShipWindowOptions(windowFor(clock, beats, 101)))

	o.holdShipWindow(context.Background(), root, 11, "run-11")
	clock.Advance(37 * time.Minute)
	o.releaseShipWindow()

	granted := nextRecoveryWindowEvent(t, events)
	if granted.Code != signalcenter.CodeShipWindowAcquired || granted.Module != signalcenter.ModuleShip || granted.Kind != signalcenter.KindShipWarning ||
		granted.Severity != signalcenter.SeverityInfo || granted.Cycle != 11 || granted.RunID != "run-11" ||
		granted.Fields["holder"] != "recovery" || granted.Fields["wait_ms"] != "0" || granted.Fields["outcome"] != "acquired" {
		t.Errorf("grant signal = %+v, want an INFO ship.warning of holder recovery, wait_ms 0, outcome acquired", granted)
	}
	released := nextRecoveryWindowEvent(t, events)
	if released.Code != signalcenter.CodeShipWindowReleased || released.Module != signalcenter.ModuleShip || released.Cycle != 11 ||
		released.Severity != signalcenter.SeverityInfo ||
		released.Fields["holder"] != "recovery" || released.Fields["hold_ms"] != "2220000" || released.Fields["outcome"] != "released" {
		t.Errorf("release signal = %+v, want an INFO release of holder recovery with hold_ms 2220000", released)
	}
}

func TestShipWindowSignal_EachReportGetsOneKindModuleAndSeverityRule(t *testing.T) {
	t.Parallel()
	s := ShipWindowSignal{Cycle: 4, RunID: "run-4", Origin: "probe", Holder: shipwindow.HolderShip}
	for name, tc := range map[string]struct {
		got      signalcenter.Event
		code     signalcenter.Code
		severity signalcenter.Severity
		reason   string
		fields   map[string]string
	}{
		"acquired": {s.Acquired(shipwindow.Acquired{Wait: 1500 * time.Millisecond, Outcome: shipwindow.OutcomeAcquired}), signalcenter.CodeShipWindowAcquired, signalcenter.SeverityInfo,
			"the ship holder asked for the ship window: acquired", map[string]string{"holder": "ship", "wait_ms": "1500", "outcome": "acquired"}},
		"cancelled": {s.Acquired(shipwindow.Acquired{Wait: time.Second, Outcome: shipwindow.OutcomeCancelled}), signalcenter.CodeShipWindowAcquired, signalcenter.SeverityWarn,
			"the ship holder asked for the ship window: cancelled", map[string]string{"holder": "ship", "wait_ms": "1000", "outcome": "cancelled"}},
		"error": {s.Acquired(shipwindow.Acquired{Outcome: shipwindow.OutcomeError}), signalcenter.CodeShipWindowAcquired, signalcenter.SeverityWarn,
			"the ship holder asked for the ship window: error", map[string]string{"holder": "ship", "wait_ms": "0", "outcome": "error"}},
		"released": {s.Released(shipwindow.Released{Hold: 2 * time.Second, Outcome: shipwindow.OutcomeReleased}), signalcenter.CodeShipWindowReleased, signalcenter.SeverityInfo,
			"the ship holder released the ship window: released", map[string]string{"holder": "ship", "hold_ms": "2000", "outcome": "released"}},
		"lost": {s.Released(shipwindow.Released{Hold: 3 * time.Second, Outcome: shipwindow.OutcomeLost}), signalcenter.CodeShipWindowReleased, signalcenter.SeverityWarn,
			"the ship holder released the ship window: lost", map[string]string{"holder": "ship", "hold_ms": "3000", "outcome": "lost"}},
	} {
		t.Run(name, func(t *testing.T) {
			want := signalcenter.Event{Cycle: 4, RunID: "run-4", Phase: "ship", Module: signalcenter.ModuleShip, Origin: "probe",
				Kind: signalcenter.KindShipWarning, Code: tc.code, Severity: tc.severity, Reason: tc.reason, Fields: tc.fields}

			if !reflect.DeepEqual(tc.got, want) {
				t.Errorf("event = %+v, want %+v", tc.got, want)
			}
		})
	}
}

func TestShipWindowSignal_WaitingUsesWaitMsAndTheLockQueueFields(t *testing.T) {
	t.Parallel()
	s := ShipWindowSignal{Cycle: 4, RunID: "run-4", Origin: "probe", Holder: shipwindow.HolderRecovery}
	got := s.Waiting(shipwindow.Waiting{
		Wait: 5 * time.Minute, Beat: shipwindow.DefaultWaitBeat, Position: 3, QueueLen: 4, OwnerPID: 96739, OwnerHeartbeatAt: "2026-12-04T03:23:31Z",
	})
	want := signalcenter.Event{
		Cycle: 4, RunID: "run-4", Phase: "ship", Module: signalcenter.ModuleShip, Origin: "probe", Kind: signalcenter.KindShipWarning,
		Code: signalcenter.CodeShipWindowWaiting, Severity: signalcenter.SeverityInfo,
		Reason: "the recovery holder waits for the ship window behind a live holder",
		Fields: map[string]string{
			"holder": "recovery", "wait_ms": "300000", "beat_ms": "300000", "position": "3", "queue_len": "4",
			"owner_pid": "96739", "owner_heartbeat_at": "2026-12-04T03:23:31Z",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("event = %+v, want %+v", got, want)
	}
}

func TestHoldShipWindow_ARecoveryWaitEmitsTheWaitBeat(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beatsA, beatsB, probeB := shipwindowtest.NewClock(), shipwindowtest.NewBeats(), shipwindowtest.NewBeats(), shipwindowtest.NewProbe()
	laneA := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithShipWindowOptions(windowFor(clock, beatsA, 101)))
	optsB := windowFor(clock, beatsB, 202)
	optsB.Alive = probeB.Alive
	center := signalcenter.New()
	waiting := make(chan signalcenter.Event, 8)
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == signalcenter.CodeShipWindowWaiting {
			waiting <- e
		}
	})
	laneB := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithSignalCenter(center), WithShipWindowOptions(optsB))
	laneA.holdShipWindow(context.Background(), root, 1, "run-1")
	entered := make(chan struct{})
	probeB.Drain()
	go func() {
		laneB.holdShipWindow(context.Background(), root, 2, "run-2")
		close(entered)
	}()

	probeB.WaitPolls(t, 1)
	lanes := shipwindowtest.Lanes{Clock: clock, Holder: beatsA, Waiter: probeB}
	lanes.Step(t, 5*time.Minute)

	e := nextRecoveryWindowEvent(t, waiting)
	if e.Cycle != 2 || e.Fields["holder"] != "recovery" || e.Fields["wait_ms"] != "300000" || e.Fields["position"] != "1" || e.Fields["owner_pid"] != "101" {
		t.Errorf("wait beat = %+v, want cycle 2, holder recovery, wait_ms 300000, position 1, owner 101", e)
	}
	laneA.releaseShipWindow()
	<-entered
	laneB.releaseShipWindow()
}

func unstamped(e signalcenter.Event) signalcenter.Event {
	e.Seq, e.PID, e.SchemaVersion, e.TS = 0, 0, "", ""
	return e
}

func TestHoldShipWindow_EmitsTheEventsOfTheSharedShipWindowSignal(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := recoveryWindowEvents(center)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithSignalCenter(center), WithShipWindowOptions(windowFor(clock, beats, 101)))

	o.holdShipWindow(context.Background(), root, 14, "run-14")
	clock.Advance(3 * time.Minute)
	o.releaseShipWindow()

	s := ShipWindowSignal{Cycle: 14, RunID: "run-14", Origin: "Orchestrator.holdShipWindow", Holder: shipwindow.HolderRecovery}
	for _, built := range []signalcenter.Event{
		s.Acquired(shipwindow.Acquired{Outcome: shipwindow.OutcomeAcquired}),
		s.Released(shipwindow.Released{Hold: 3 * time.Minute, Outcome: shipwindow.OutcomeReleased}),
	} {
		want, _ := signalcenter.Normalize(built)
		if got := unstamped(nextRecoveryWindowEvent(t, events)); !reflect.DeepEqual(got, want) {
			t.Errorf("the recovery holder emitted %+v, want the shared ship-window event %+v", got, want)
		}
	}
}

func TestHoldShipWindow_ACancelledWaitEmitsAWarnAndNoRelease(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	evolveDir := filepath.Join(root, ".evolve")
	peer, err := shipwindow.Acquire(context.Background(), evolveDir, windowFor(clock, beats, 101))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = peer.Release() }()
	center := signalcenter.New()
	events := recoveryWindowEvents(center)
	probe := shipwindowtest.NewProbe()
	waiter := windowFor(clock, beats, 202)
	waiter.Alive = probe.Alive
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithSignalCenter(center), WithShipWindowOptions(waiter))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	probe.Drain()
	go func() {
		o.holdShipWindow(ctx, root, 12, "run-12")
		o.releaseShipWindow()
		close(done)
	}()
	probe.WaitPolls(t, 2)
	clock.Advance(45 * time.Second)
	cancel()
	<-done

	e := nextRecoveryWindowEvent(t, events)
	if e.Code != signalcenter.CodeShipWindowAcquired || e.Severity != signalcenter.SeverityWarn || e.Fields["holder"] != "recovery" ||
		e.Fields["wait_ms"] != "45000" || e.Fields["outcome"] != "cancelled" {
		t.Errorf("signal = %+v, want a WARN grant signal of holder recovery with wait_ms 45000 and outcome cancelled", e)
	}
	select {
	case extra := <-events:
		t.Errorf("a lane that never held the window emitted %+v", extra)
	default:
	}
}

func TestHoldShipWindow_ALostLeaseReleasesWithAWarn(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	clock, beats := shipwindowtest.NewClock(), shipwindowtest.NewBeats()
	center := signalcenter.New()
	events := recoveryWindowEvents(center)
	lost := make(chan struct{}, 1)
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == CodeShipWindowLeaseBroken {
			lost <- struct{}{}
		}
	})
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), WithSignalCenter(center), WithShipWindowOptions(windowFor(clock, beats, 101)))
	o.holdShipWindow(context.Background(), root, 13, "run-13")
	clock.Advance(shipwindow.DefaultMaxHold)
	beats.Tick(t, clock.Now())
	select {
	case <-lost:
	case <-time.After(5 * time.Second):
		t.Fatal("the holder was not told that its lease passed the hard cap")
	}

	o.releaseShipWindow()

	nextRecoveryWindowEvent(t, events)
	e := nextRecoveryWindowEvent(t, events)
	if e.Code != signalcenter.CodeShipWindowReleased || e.Severity != signalcenter.SeverityWarn || e.Fields["outcome"] != "lost" {
		t.Errorf("signal = %+v, want a WARN release signal with outcome lost", e)
	}
}
