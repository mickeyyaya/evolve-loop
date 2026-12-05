package orchestrator

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const waitLane = "lane-w"

type waitRig struct {
	evolveDir   string
	runs        string
	clock       *fakeClock
	center      *signalcenter.Center
	events      *eventLog
	holderBeats *shipwindowtest.Beats
	probe       *shipwindowtest.Probe
	waiterBeats chan shipwindow.Waiting
	laneDone    chan struct{}
	finishLane  func()
}

func aliveAlways(int) bool { return true }

func newWaitRig(t *testing.T) *waitRig {
	t.Helper()
	root := t.TempDir()
	r := &waitRig{
		evolveDir: filepath.Join(root, ".evolve"), runs: filepath.Join(root, ".evolve", "runs"), clock: newFakeClock(), events: &eventLog{},
		holderBeats: shipwindowtest.NewBeats(), probe: shipwindowtest.NewProbe(), waiterBeats: make(chan shipwindow.Waiting, 64),
	}
	writeCycle(t, r.runs, 1, []string{waitLane})
	r.center = signalcenter.New(signalcenter.WithClock(r.clock.Now))
	r.center.Subscribe(r.center.NDJSONSink(func(cycle int) string {
		return filepath.Join(r.runs, "cycle-"+strconv.Itoa(cycle), signalcenter.StreamFileName)
	}))
	return r
}

func (r *waitRig) watchLane(t *testing.T) {
	t.Helper()
	g := newGatedLaunch()
	leases := NewLeases(LeaseConfig{Stage: StageEnforce, Deadline: 5 * time.Hour, Stall: 30 * time.Minute}, r.clock, RunsHeartbeat(r.runs), r.events.publish)
	done := runLane(leases.Watch(g.launch, nil), waitLane)
	waitStart(t, g)
	r.laneDone = make(chan struct{})
	r.finishLane = func() {
		g.finish(waitLane, 0)
		<-done
		close(r.laneDone)
	}
	t.Cleanup(func() {
		if r.laneDone != nil {
			select {
			case <-r.laneDone:
			default:
				r.finishLane()
			}
		}
	})
}

func (r *waitRig) holdWindow(t *testing.T) *shipwindow.Lease {
	t.Helper()
	holder, err := shipwindow.Acquire(context.Background(), r.evolveDir, shipwindow.Options{
		Now: r.clock.Now, Ticker: r.holderBeats.Ticker, Alive: aliveAlways, OwnerPID: 101,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Release() })
	return holder
}

func (r *waitRig) startWaiter(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r.probe.Drain()
	go func() {
		defer close(done)
		l, err := shipwindow.Acquire(ctx, r.evolveDir, shipwindow.Options{
			Now: r.clock.Now, Alive: r.probe.Alive, Poll: time.Millisecond, OwnerPID: 202,
			OnWaiting: func(w shipwindow.Waiting) {
				r.center.Emit(waitBeatEvent(1, w))
				r.waiterBeats <- w
			},
		})
		if err == nil {
			_ = l.Release()
		}
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	r.probe.WaitPolls(t, 1)
}

func waitBeatEvent(cycle int, w shipwindow.Waiting) signalcenter.Event {
	return signalcenter.Event{
		Cycle: cycle, Phase: "ship", Module: signalcenter.ModuleShip, Origin: "lease_wait_test", Kind: signalcenter.KindShipWarning,
		Severity: signalcenter.SeverityInfo, Code: signalcenter.CodeShipWindowWaiting,
		Reason: "the recovery holder waits for the ship window behind a live holder", Fields: w.Fields(shipwindow.HolderRecovery),
	}
}

func (r *waitRig) step(t *testing.T, d time.Duration, wantBeat bool) {
	t.Helper()
	r.clock.Advance(d)
	r.holderBeats.Tick(t, r.clock.Now())
	if !wantBeat {
		return
	}
	select {
	case <-r.waiterBeats:
	case <-time.After(5 * time.Second):
		t.Fatalf("the waiter emitted no wait beat at +%v", r.clock.Now().Sub(epoch))
	}
}

func TestLease_ALaneThatWaits45MinutesBehindALiveHolderIsNotStalled(t *testing.T) {
	r := newWaitRig(t)
	r.holdWindow(t)
	r.watchLane(t)
	r.startWaiter(t)

	for range 9 {
		r.step(t, 5*time.Minute, true)
	}

	if got := r.events.withCode(CodeLaneStalled); len(got) != 0 {
		t.Fatalf("stall events = %+v after a 45-minute wait behind a live holder, want none", got)
	}
}

func TestLease_ALaneWithNoEventAndNoLiveWaitIsStalledAt30Minutes(t *testing.T) {
	r := newWaitRig(t)
	r.holdWindow(t)
	r.watchLane(t)

	for range 7 {
		r.step(t, 5*time.Minute, false)
	}

	got := r.events.withCode(CodeLaneStalled)
	if len(got) != 1 || got[0].Fields["todo"] != waitLane {
		t.Fatalf("stall events = %+v at 35 minutes with no event and no wait beat, want one for %s", got, waitLane)
	}
}

func TestLease_AWaiterThatStopsItsBeatsIsStalled30MinutesAfterTheLastBeat(t *testing.T) {
	r := newWaitRig(t)
	r.watchLane(t)
	r.center.Emit(waitBeatEvent(1, shipwindow.Waiting{Wait: 5 * time.Minute, Beat: shipwindow.DefaultWaitBeat, Position: 2, QueueLen: 3, OwnerPID: 101}))

	r.clock.Advance(29 * time.Minute)
	if got := r.events.withCode(CodeLaneStalled); len(got) != 0 {
		t.Fatalf("stall events = %+v 29 minutes after the last beat, want none", got)
	}
	r.clock.Advance(2 * time.Minute)

	if got := r.events.withCode(CodeLaneStalled); len(got) != 1 {
		t.Fatalf("stall events = %+v 31 minutes after the last beat, want one", got)
	}
}

func TestLease_AHolderHeartbeatIsNotLiveEvidenceOfTheHolderLane(t *testing.T) {
	r := newWaitRig(t)
	r.holdWindow(t)
	r.watchLane(t)

	for range 7 {
		r.step(t, 5*time.Minute, false)
	}

	got := r.events.withCode(CodeLaneStalled)
	if len(got) != 1 {
		t.Fatalf("stall events = %+v: a lease record that stays fresh must not hide a silent holder lane", got)
	}
}
