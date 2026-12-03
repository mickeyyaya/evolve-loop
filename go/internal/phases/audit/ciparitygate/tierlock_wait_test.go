package ciparitygate

import (
	"reflect"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/flock"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

type steppedClock struct{ elapsed time.Duration }

func (c *steppedClock) now() time.Time {
	return time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC).Add(c.elapsed)
}

func (c *steppedClock) sleep(d time.Duration) { c.elapsed += d }

func holdTierLock(t *testing.T, root string) (release func()) {
	t.Helper()
	rel, held, err := flock.TryLock(ciparity.TierLockPath(root))
	if err != nil || held {
		t.Fatalf("test could not take the tier lock: held=%v err=%v", held, err)
	}
	return rel
}

func lockWaitEvents(events []signalcenter.Event) []signalcenter.Event {
	var found []signalcenter.Event
	for _, e := range events {
		if e.Code == signalcenter.CodeHostVerifyLockWait {
			found = append(found, e)
		}
	}
	return found
}

func TestAcquireLock_AcquiredAfterWaitEmitsHostVerifyLockWait(t *testing.T) {
	root := t.TempDir()
	releaseHolder := holdTierLock(t, root)
	clock := &steppedClock{}
	released := false
	sleep := func(d time.Duration) {
		clock.sleep(d)
		if !released {
			released = true
			releaseHolder()
		}
	}
	g, events := observed(t, nil, nil, WithClock(clock.now, sleep))

	release, note := g.acquireLock(gateTier, Request{7, root, "", ""})
	release()

	waits := lockWaitEvents(*events)
	if note != "" || len(waits) != 1 {
		t.Fatalf("note=%q, want one %s, got %v", note, signalcenter.CodeHostVerifyLockWait, codesOf(*events))
	}
	assertLockWaitEvent(t, waits[0], signalcenter.SeverityInfo, "2000", "acquired", "audit-ciparity-gate waited 2s at the host verification lock: acquired")
}

func assertLockWaitEvent(t *testing.T, e signalcenter.Event, severity signalcenter.Severity, waitMS, outcome, reason string) {
	t.Helper()
	wantFields := map[string]string{"source": "audit-ciparity-gate", "wait_ms": waitMS, "outcome": outcome, "gate": gateTier.gate}
	if e.Cycle != 7 || e.Phase != "audit" || e.Module != signalcenter.ModuleHost || e.Origin != gateTier.origin ||
		e.Kind != signalcenter.KindLoopWarning || e.Code != signalcenter.CodeHostVerifyLockWait || e.Severity != severity || e.Reason != reason {
		t.Errorf("lock wait envelope: %+v", e)
	}
	if !reflect.DeepEqual(e.Fields, wantFields) {
		t.Errorf("lock wait fields = %v, want %v", e.Fields, wantFields)
	}
}

func TestAcquireLock_TimedOutWaitEmitsHostVerifyLockWait(t *testing.T) {
	root := t.TempDir()
	releaseHolder := holdTierLock(t, root)
	defer releaseHolder()
	clock := &steppedClock{}
	timeouts := DefaultTimeouts()
	timeouts.TierLockWait = 10 * time.Second
	g, events := observed(t, nil, nil, WithTimeouts(timeouts), WithClock(clock.now, clock.sleep))

	release, note := g.acquireLock(gateTier, Request{7, root, "", ""})
	release()

	waits := lockWaitEvents(*events)
	if note != ", lock wait timed out (retake unserialized)" || len(waits) != 1 {
		t.Fatalf("note=%q, want one %s, got %v", note, signalcenter.CodeHostVerifyLockWait, codesOf(*events))
	}
	assertLockWaitEvent(t, waits[0], signalcenter.SeverityWarn, "12000", "unserialized", "audit-ciparity-gate waited 12s at the host verification lock: unserialized")
}

func TestAcquireLock_TheWaitIsMeasuredFromOneClockReadPerDecision(t *testing.T) {
	root := t.TempDir()
	releaseHolder := holdTierLock(t, root)
	defer releaseHolder()
	reads := 0
	base := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	now := func() time.Time {
		reads++
		return base.Add(time.Duration(reads) * time.Minute)
	}
	timeouts := DefaultTimeouts()
	timeouts.TierLockWait = 90 * time.Second
	g, events := observed(t, nil, nil, WithTimeouts(timeouts), WithClock(now, func(time.Duration) {}))

	release, _ := g.acquireLock(gateTier, Request{7, root, "", ""})
	release()

	waits := lockWaitEvents(*events)
	if reads != 3 || len(waits) != 1 || waits[0].Fields["wait_ms"] != "120000" {
		t.Fatalf("clock reads = %d, want 3 (start, first poll, second poll); waits = %+v", reads, waits)
	}
}

func TestAcquireLock_UncontendedAcquireEmitsNoLockWait(t *testing.T) {
	root := t.TempDir()
	clock := &steppedClock{}
	g, events := observed(t, nil, nil, WithClock(clock.now, clock.sleep))

	release, note := g.acquireLock(gateTier, Request{7, root, "", ""})
	release()

	if note != "" || len(lockWaitEvents(*events)) != 0 {
		t.Fatalf("an uncontended acquire waited zero: note=%q events=%v", note, codesOf(*events))
	}
}
