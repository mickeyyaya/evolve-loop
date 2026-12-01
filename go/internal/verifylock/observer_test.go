package verifylock

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func eventsOf(c *signalcenter.Center, code signalcenter.Code) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range c.Recent() {
		if e.Code == code {
			out = append(out, e)
		}
	}
	return out
}

func lockWaitEvents(c *signalcenter.Center) []signalcenter.Event {
	return eventsOf(c, signalcenter.CodeHostVerifyLockWait)
}

func steppingClock(t *testing.T, step time.Duration) {
	t.Helper()
	prev := now
	at := time.Unix(0, 0)
	now = func() time.Time {
		at = at.Add(step)
		return at
	}
	t.Cleanup(func() { now = prev })
}

func TestObserverAcquire_TheMeasuredWaitIsTheTimeBetweenAskAndAnswerInOneSignalWithPositionAndQueueLength(t *testing.T) {
	steppingClock(t, 400*time.Millisecond)
	center := signalcenter.New()

	release, err := Observer{Signals: center, Cycle: 7, RunID: "r7", Source: "build-floor"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	release()

	events := lockWaitEvents(center)
	if len(events) != 1 {
		t.Fatalf("got %d lock wait signals, want exactly 1", len(events))
	}
	e := events[0]
	if e.Fields["wait_ms"] != "400" || e.Fields["outcome"] != "acquired" || e.Fields["source"] != "build-floor" || e.Fields["position"] != "1" || e.Fields["queue_len"] != "1" || e.Cycle != 7 || e.Module != signalcenter.ModuleHost || e.Severity != signalcenter.SeverityInfo {
		t.Errorf("event = %+v, want an INFO host signal of source build-floor, outcome acquired, wait_ms 400, position 1 and queue_len 1", e)
	}
}

func TestObserverAcquire_TheReleaseEmitsOneHeldSignalWithTheHeldTimeAndOnlyOnce(t *testing.T) {
	center := signalcenter.New()
	steppingClock(t, 700*time.Millisecond)
	release, err := Observer{Signals: center, Cycle: 5, Source: "acs-suite"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}

	release()
	release()

	held := eventsOf(center, signalcenter.CodeHostVerifyLockHeld)
	if len(held) != 1 {
		t.Fatalf("got %d held signals, want exactly 1", len(held))
	}
	e := held[0]
	if e.Fields["held_ms"] != "700" || e.Fields["source"] != "acs-suite" || e.Severity != signalcenter.SeverityInfo || e.Cycle != 5 || e.Module != signalcenter.ModuleHost {
		t.Errorf("event = %+v, want an INFO host signal of source acs-suite with held_ms 700", e)
	}
}

func TestObserverAcquire_AContextThatEndsInTheQueueIsAWarnOfOutcomeAbandonedAndNoHeldSignal(t *testing.T) {
	root := t.TempDir()
	hold, err := Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	center := signalcenter.New()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	release, err := Observer{Signals: center, Cycle: 3, Source: "acs-suite"}.Acquire(ctx, root, nil)

	events := lockWaitEvents(center)
	if err == nil || release != nil || len(events) != 1 || events[0].Fields["outcome"] != "abandoned" || events[0].Severity != signalcenter.SeverityWarn || events[0].Fields["position"] != "1" || events[0].Fields["queue_len"] != "1" {
		t.Fatalf("err = %v, events = %+v, want the context error and one WARN signal of outcome abandoned at position 1 of 1", err, events)
	}
	if held := eventsOf(center, signalcenter.CodeHostVerifyLockHeld); len(held) != 0 {
		t.Errorf("an abandoned wait never held the lock, got held signals %+v", held)
	}
}

func TestObserverAcquire_AnUnusableLockIsAWarnOfOutcomeUnserialized(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".evolve"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()

	_, err := Observer{Signals: center, Cycle: 3, Source: "build-floor"}.Acquire(context.Background(), root, nil)

	events := lockWaitEvents(center)
	if err == nil || len(events) != 1 || events[0].Fields["outcome"] != "unserialized" || events[0].Severity != signalcenter.SeverityWarn {
		t.Fatalf("err = %v, events = %+v, want the lock error and one WARN signal of outcome unserialized", err, events)
	}
}

func TestObserverAcquire_AWaiterPastTheLongWaitMarkEmitsOneLongWaitWarnWithTheHolderAndKeepsItsPlace(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	root := t.TempDir()
	hold, err := Observer{Source: "acs-suite", Cycle: 9}.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	done := make(chan func(), 1)
	go func() {
		release, _ := Observer{Signals: center, Cycle: 4, Source: "build-floor", LongWaitAfter: 100 * time.Millisecond}.Acquire(context.Background(), root, nil)
		done <- release
	}()
	waitFor(t, "the long-wait signal", func() bool { return len(eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)) == 1 })
	pastTheMark := time.Now().Add(200 * time.Millisecond)
	waitFor(t, "200ms more of waiting past the mark", func() bool { return time.Now().After(pastTheMark) })
	hold()
	release := <-done
	release()

	long := eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)
	e := long[0]
	if len(long) != 1 || e.Severity != signalcenter.SeverityWarn || e.Fields["source"] != "build-floor" || e.Fields["position"] != "1" || e.Fields["queue_len"] != "1" ||
		e.Fields["holder_pid"] != strconv.Itoa(os.Getpid()) || e.Fields["holder_source"] != "acs-suite" || e.Fields["holder_cycle"] != "9" || e.Fields["held_ms"] == "" {
		t.Errorf("long-wait events = %+v, want one WARN with source, position, queue_len and the holder pid, source, cycle and held_ms", long)
	}
	if _, has := e.Fields["wait_ms"]; has {
		t.Error("the long-wait signal must not carry wait_ms: the host window sums wait_ms of the wait signal only")
	}
	if got := lockWaitEvents(center); len(got) != 1 || got[0].Fields["outcome"] != "acquired" {
		t.Errorf("wait events = %+v, want exactly one acquired outcome after the long wait", got)
	}
}

func TestObserverAcquire_TokensRideTheWaitAndHeldSignalsOnlyWhenAboveZero(t *testing.T) {
	steppingClock(t, 100*time.Millisecond)
	for _, tc := range []struct {
		name   string
		tokens int
		want   string
	}{{"a console k of 6", 6, "6"}, {"no tokens", 0, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			center := signalcenter.New()
			release, err := Observer{Signals: center, Source: "wave-suite", Tokens: tc.tokens}.Acquire(context.Background(), t.TempDir(), nil)
			if err != nil {
				t.Fatal(err)
			}
			release()
			for _, e := range append(lockWaitEvents(center), eventsOf(center, signalcenter.CodeHostVerifyLockHeld)...) {
				got, has := e.Fields["tokens"]
				if got != tc.want || has != (tc.want != "") {
					t.Errorf("%s fields = %v, want tokens %q present=%v", e.Code, e.Fields, tc.want, tc.want != "")
				}
			}
		})
	}
}

func TestObserverAcquire_TokensRideTheLongWaitSignal(t *testing.T) {
	fastPolls(t, 20*time.Millisecond)
	root := t.TempDir()
	hold, err := Observer{Source: "acs-suite"}.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	center := signalcenter.New()
	done := make(chan func(), 1)
	go func() {
		release, _ := Observer{Signals: center, Source: "wave-suite", Tokens: 6, LongWaitAfter: 50 * time.Millisecond}.Acquire(context.Background(), root, nil)
		done <- release
	}()
	waitFor(t, "the long-wait signal", func() bool { return len(eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)) == 1 })
	hold()
	(<-done)()

	if got := eventsOf(center, signalcenter.CodeHostVerifyLockLongWait)[0].Fields["tokens"]; got != "6" {
		t.Errorf("long-wait tokens = %q, want 6", got)
	}
}

func TestObserverAcquire_ANilCenterStillTakesTheLock(t *testing.T) {
	release, err := Observer{Source: "acs-suite"}.Acquire(context.Background(), t.TempDir(), nil)
	if err != nil {
		t.Fatalf("a nil center must not stop the lock: %v", err)
	}
	release()
}

func TestObserverWaitEvent_OnlyErrAbandonedIsAnAbandonAndAnyOtherErrorIsUnserialized(t *testing.T) {
	o := Observer{Source: "build-floor"}
	cases := []struct {
		err  error
		want string
	}{
		{nil, "acquired"},
		{fmt.Errorf("verifylock: %w: %w", ErrAbandoned, context.Canceled), "abandoned"},
		{context.Canceled, "unserialized"},
		{errors.New("verifylock: open failed"), "unserialized"},
	}
	for _, c := range cases {
		if got := o.waitEvent(time.Second, Standing{}, c.err).Fields["outcome"]; got != c.want {
			t.Errorf("err %v: outcome = %q, want %q", c.err, got, c.want)
		}
	}
}
