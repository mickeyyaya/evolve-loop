package verifylock

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

func heldEvents(c *signalcenter.Center) []signalcenter.Event {
	return eventsOf(c, signalcenter.CodeHostVerifyLockHeld)
}

func TestObserverAcquire_ACallerThatNamesNoClassIsTheGateOnTheWaitTheHeldSignalAndTheHolderRecord(t *testing.T) {
	center := signalcenter.New()
	root := t.TempDir()
	release, err := Observer{Signals: center, Source: "build-floor"}.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := LockPath(root)
	rec, ok := readHolder(lock)
	release()

	if !ok || rec.Caller != string(signalcenter.LockCallerGate) {
		t.Errorf("holder record = %+v (found %t), want caller gate", rec, ok)
	}
	for _, e := range append(lockWaitEvents(center), heldEvents(center)...) {
		if e.Fields["caller"] != "gate" {
			t.Errorf("%s fields = %v, want caller gate", e.Code, e.Fields)
		}
		if _, has := e.Fields["tree"]; has {
			t.Errorf("%s carries a tree that nobody gave: %v", e.Code, e.Fields)
		}
	}
}

func TestObserverAcquire_TheClassAndTheTreeOfTheContextRideTheWaitTheHeldSignalAndTheHolderRecord(t *testing.T) {
	center := signalcenter.New()
	root := t.TempDir()
	ctx := WithCaller(context.Background(), signalcenter.LockCallerSeat, "tree-abc")
	release, err := Observer{Signals: center, Source: "build-floor"}.Acquire(ctx, root, nil)
	if err != nil {
		t.Fatal(err)
	}
	lock, _ := LockPath(root)
	rec, _ := readHolder(lock)
	release()

	if rec.Caller != "seat" || rec.Tree != "tree-abc" {
		t.Errorf("holder record = %+v, want caller seat and tree tree-abc", rec)
	}
	for _, e := range append(lockWaitEvents(center), heldEvents(center)...) {
		if e.Fields["caller"] != "seat" || e.Fields["tree"] != "tree-abc" {
			t.Errorf("%s fields = %v, want caller seat and tree tree-abc", e.Code, e.Fields)
		}
	}
}

func TestObserverAcquire_ACallerSetOnTheObserverBeatsTheContext(t *testing.T) {
	center := signalcenter.New()
	ctx := WithCaller(context.Background(), signalcenter.LockCallerSeat, "")
	release, err := Observer{Signals: center, Source: "wave-suite", Caller: signalcenter.LockCallerConsole}.Acquire(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if got := lockWaitEvents(center)[0].Fields["caller"]; got != "console" {
		t.Errorf("caller = %q, want console", got)
	}
}

func TestObserverAcquire_ACenterInTheContextServesAClaimThatHasNoneAndNeverReplacesTheOneItHas(t *testing.T) {
	own, fromCtx := signalcenter.New(), signalcenter.New()
	ctx := WithSignals(WithCaller(context.Background(), signalcenter.LockCallerSeat, "t"), fromCtx)

	release, err := Observer{Source: "build-floor"}.Acquire(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
	release, err = Observer{Signals: own, Source: "build-floor"}.Acquire(ctx, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()

	if got := len(lockWaitEvents(fromCtx)); got != 1 {
		t.Errorf("context center got %d waits, want 1 (the claim with no center of its own)", got)
	}
	if got := len(lockWaitEvents(own)); got != 1 {
		t.Errorf("own center got %d waits, want 1", got)
	}
}

func TestObserverAcquire_EveryOutcomeOfAClaimCarriesItsClass(t *testing.T) {
	root := t.TempDir()
	hold, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	center := signalcenter.New()
	ctx, cancel := context.WithTimeout(WithCaller(context.Background(), signalcenter.LockCallerBeforeClose, ""), 100*time.Millisecond)
	defer cancel()
	_, _ = Observer{Signals: center, Source: "build-floor"}.Acquire(ctx, root, nil)

	events := lockWaitEvents(center)
	if len(events) != 1 || events[0].Fields["outcome"] != "abandoned" || events[0].Fields["caller"] != "before-close" {
		t.Errorf("events = %+v, want one abandoned wait of caller before-close", events)
	}

	blocked := t.TempDir()
	if err := os.WriteFile(filepath.Join(blocked, ".evolve"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	center = signalcenter.New()
	_, _ = Observer{Signals: center, Source: "build-floor"}.Acquire(WithCaller(context.Background(), signalcenter.LockCallerSeat, ""), blocked, nil)
	events = lockWaitEvents(center)
	if len(events) != 1 || events[0].Fields["outcome"] != "unserialized" || events[0].Fields["caller"] != "seat" {
		t.Errorf("events = %+v, want one unserialized wait of caller seat", events)
	}
}

func TestObserverAcquire_TheLongWaitNamesTheClassOfTheWaiterAndOfTheHolder(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	root := t.TempDir()
	hold, err := Observer{Source: "acs-suite", Caller: signalcenter.LockCallerSeat}.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	done := make(chan func(), 1)
	go func() {
		release, _ := Observer{Signals: center, Source: "build-floor", LongWaitAfter: 50 * time.Millisecond}.Acquire(context.Background(), root, nil)
		done <- release
	}()
	waitFor(t, "the long-wait signal", func() bool { return len(eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)) == 1 })
	hold()
	(<-done)()

	e := eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)[0]
	if e.Fields["caller"] != "gate" || e.Fields["holder_caller"] != "seat" {
		t.Errorf("long-wait fields = %v, want caller gate and holder_caller seat", e.Fields)
	}
}

func TestObserverAcquire_TheHeldSignalCarriesTheChildCPUOfTheHoldAndTheLoadPerCoreAtTheGrant(t *testing.T) {
	cpu := []time.Duration{2 * time.Second, 4500 * time.Millisecond}
	prevCPU, prevLoad := childCPUTime, loadPerCore
	childCPUTime = func() time.Duration { c := cpu[0]; cpu = cpu[1:]; return c }
	loadPerCore = func() (float64, bool) { return 1.256, true }
	t.Cleanup(func() { childCPUTime, loadPerCore = prevCPU, prevLoad })
	center := signalcenter.New()

	release, err := Observer{Signals: center, Source: "build-floor"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()

	e := heldEvents(center)[0]
	if e.Fields["cpu_ms"] != "2500" || e.Fields["load_per_core"] != "1.26" {
		t.Errorf("held fields = %v, want cpu_ms 2500 and load_per_core 1.26", e.Fields)
	}
}

func TestObserverAcquire_TheLoadIsSampledWhileQueuedAndNothingReadsTheHostAfterTheGrant(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	var loadReads atomic.Int32
	prevLoad := loadPerCore
	loadPerCore = func() (float64, bool) { loadReads.Add(1); return 0.5, true }
	t.Cleanup(func() { loadPerCore = prevLoad })
	root := t.TempDir()
	hold, err := Observer{Source: "acs-suite"}.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	done := make(chan func(), 1)
	go func() {
		release, _ := Observer{Signals: center, Source: "build-floor"}.Acquire(context.Background(), root, nil)
		done <- release
	}()
	waitFor(t, "the load sample while the claim is queued", func() bool { return loadReads.Load() == 1 })

	hold()
	release := <-done
	release()

	if got := loadReads.Load(); got != 1 {
		t.Errorf("load reads = %d, want 1: the sample is taken while queued and none runs in the hold", got)
	}
	if fields := heldEvents(center)[0].Fields; fields["load_per_core"] != "0.50" {
		t.Errorf("held fields = %v, want the queued sample 0.50", fields)
	}
}

func TestObserverAcquire_AHostThatReportsNoLoadLeavesTheLoadFieldOutAndNoCenterMeasuresNothing(t *testing.T) {
	calls := 0
	prevCPU, prevLoad := childCPUTime, loadPerCore
	childCPUTime = func() time.Duration { calls++; return 0 }
	loadPerCore = func() (float64, bool) { calls++; return 0, false }
	t.Cleanup(func() { childCPUTime, loadPerCore = prevCPU, prevLoad })

	release, err := Observer{Source: "acs-suite"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if calls != 0 {
		t.Errorf("a claim with no signal center read the host %d times, want 0", calls)
	}

	center := signalcenter.New()
	release, err = Observer{Signals: center, Source: "acs-suite"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()
	fields := heldEvents(center)[0].Fields
	if _, has := fields["load_per_core"]; has {
		t.Errorf("held fields = %v, want no load_per_core when the host reports none", fields)
	}
	if fields["cpu_ms"] != "0" {
		t.Errorf("held fields = %v, want cpu_ms 0", fields)
	}
}

func TestChildCPUTime_RisesAfterAChildProcessBurnsCPU(t *testing.T) {
	before := childCPUTime()
	cmd := sysexec.Command(context.Background(), "sh", "-c", "i=0; while [ $i -lt 30000 ]; do i=$((i+1)); done")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if after := childCPUTime(); after <= before {
		t.Errorf("child CPU %v -> %v, want a rise after a child that ran", before, after)
	}
}

func TestLoadPerCore_ReadsTheRealHostOrReportsNone(t *testing.T) {
	if got, ok := loadPerCore(); ok && got < 0 {
		t.Errorf("load per core = %v, want a non-negative value", got)
	}
}
