package phasewatchdog

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

const maxWaitsForOneStall = 8

var watchdogStart = time.Unix(1_800_000_000, 0).UTC()

type fakeClock struct{ now time.Time }

func (c *fakeClock) read() time.Time { return c.now }

type waitCall struct{ at, deadline time.Time }

type fakeWaiter struct {
	t      *testing.T
	clock  *fakeClock
	behave func(call int, deadline time.Time) (wake.Wake, bool)
	arms   []wake.Targets
	calls  []waitCall
}

func (w *fakeWaiter) Arm(targets wake.Targets) error {
	w.arms = append(w.arms, targets)
	return nil
}

func (w *fakeWaiter) Wait(_ context.Context, deadline time.Time) (wake.Wake, error) {
	w.calls = append(w.calls, waitCall{at: w.clock.now, deadline: deadline})
	if len(w.calls) > 50 {
		w.t.Fatalf("the watchdog waited %d times; a wake design waits once for each write and once for the deadline", len(w.calls))
	}
	if w.behave != nil {
		if got, handled := w.behave(len(w.calls), deadline); handled {
			return got, nil
		}
	}
	w.clock.now = deadline
	return wake.Wake{Deadline: true}, nil
}

type kill struct {
	sig syscall.Signal
	at  time.Time
}

type watchdogRig struct {
	t        *testing.T
	ws       string
	activity string
	clock    *fakeClock
	waiter   *fakeWaiter
	kills    []kill
	stderr   bytes.Buffer
}

func newWatchdogRig(t *testing.T) *watchdogRig {
	t.Helper()
	ws := tempWorkspace(t)
	rig := &watchdogRig{t: t, ws: ws, activity: filepath.Join(ws, "build.log"), clock: &fakeClock{now: watchdogStart}}
	if err := os.WriteFile(rig.activity, []byte("started"), 0o644); err != nil {
		t.Fatal(err)
	}
	rig.touch(watchdogStart)
	rig.waiter = &fakeWaiter{t: t, clock: rig.clock}
	return rig
}

func (r *watchdogRig) touch(at time.Time) {
	r.t.Helper()
	if err := os.Chtimes(r.activity, at, at); err != nil {
		r.t.Fatal(err)
	}
}

func (r *watchdogRig) writeAt(at time.Time) wake.Wake {
	r.clock.now = at
	r.touch(at)
	return wake.Wake{Changed: true}
}

func (r *watchdogRig) run() int {
	r.t.Helper()
	return Run(Config{
		Workspace:  r.ws,
		TargetPGID: 12345,
		Cycle:      1,
		ThresholdS: 600,
		GraceS:     10,
		Now:        r.clock.read,
		Waiter:     r.waiter,
		KillPgrp: func(_ int, sig syscall.Signal) error {
			r.kills = append(r.kills, kill{sig: sig, at: r.clock.now})
			return nil
		},
	}, &r.stderr)
}

func (r *watchdogRig) stallEvents() int {
	r.t.Helper()
	body, err := os.ReadFile(filepath.Join(r.ws, "abnormal-events.jsonl"))
	if err != nil {
		r.t.Fatalf("abnormal-events.jsonl missing: %v", err)
	}
	return strings.Count(string(body), "stall-detected")
}

func (r *watchdogRig) assertOneKillSequenceAt(fireAt time.Time) {
	r.t.Helper()
	if len(r.kills) != 2 || r.kills[0].sig != syscall.SIGTERM || r.kills[1].sig != syscall.SIGKILL {
		r.t.Fatalf("kills %v, want one SIGTERM then one SIGKILL", r.kills)
	}
	if !r.kills[0].at.Equal(fireAt) {
		r.t.Errorf("SIGTERM at %v, want %v, the last write plus the threshold", r.kills[0].at, fireAt)
	}
	if r.kills[1].at.Before(r.kills[0].at.Add(10 * time.Second)) {
		r.t.Errorf("SIGKILL at %v, want it no sooner than the 10 s grace after %v", r.kills[1].at, r.kills[0].at)
	}
	if n := r.stallEvents(); n != 1 {
		r.t.Errorf("%d stall events, want exactly one", n)
	}
	if n := strings.Count(r.stderr.String(), "FIRE:"); n != 1 {
		r.t.Errorf("%d FIRE lines, want exactly one: %s", n, r.stderr.String())
	}
}

func (r *watchdogRig) assertEveryWaitIsOneFutureDeadline() {
	r.t.Helper()
	if len(r.waiter.calls) > maxWaitsForOneStall {
		r.t.Errorf("%d waits, want at most %d: a wake waits for a write or the one deadline, never for a poll interval", len(r.waiter.calls), maxWaitsForOneStall)
	}
	for i, call := range r.waiter.calls {
		if call.deadline.IsZero() || !call.deadline.After(call.at) {
			r.t.Errorf("wait %d at %v has deadline %v, want one deadline in the future", i+1, call.at, call.deadline)
		}
	}
}

func TestPhaseWatchdog_WakesOnWritesAndKeepsOneDeadline(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	var edge time.Time
	rig.waiter.behave = func(call int, deadline time.Time) (wake.Wake, bool) {
		switch call {
		case 1:
			return rig.writeAt(watchdogStart.Add(100 * time.Second)), true
		case 2:
			edge = deadline
			return rig.writeAt(deadline), true
		}
		return wake.Wake{}, false
	}

	rc := rig.run()

	if rc != ExitOK {
		t.Fatalf("rc %d stderr %s", rc, rig.stderr.String())
	}
	rig.assertOneKillSequenceAt(edge.Add(600 * time.Second))
	rig.assertEveryWaitIsOneFutureDeadline()
	first, second := rig.waiter.calls[0], rig.waiter.calls[1]
	if !second.deadline.After(first.deadline) || second.deadline.After(watchdogStart.Add(100*time.Second).Add(600*time.Second)) {
		t.Errorf("deadlines %v then %v, want the write to move the deadline later and keep it within the threshold after the write", first.deadline, second.deadline)
	}
	if first.deadline.After(watchdogStart.Add(600 * time.Second)) {
		t.Errorf("first deadline %v is past the threshold after the start", first.deadline)
	}
	if len(rig.waiter.arms) == 0 || !slices.ContainsFunc(rig.waiter.arms, func(targets wake.Targets) bool { return slices.Contains(targets.Dirs, rig.ws) }) {
		t.Errorf("armed %v, want a watch of the workspace %s", rig.waiter.arms, rig.ws)
	}
}

func TestPhaseWatchdog_NoWriteBeforeTheDeadlineGivesTheStallVerdictOnce(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)

	rc := rig.run()

	if rc != ExitOK {
		t.Fatalf("rc %d stderr %s", rc, rig.stderr.String())
	}
	rig.assertOneKillSequenceAt(watchdogStart.Add(600 * time.Second))
	rig.assertEveryWaitIsOneFutureDeadline()
	if n := strings.Count(rig.stderr.String(), "WARN: idle for"); n != 1 {
		t.Errorf("%d WARN lines, want exactly one before the stall: %s", n, rig.stderr.String())
	}
}

func TestPhaseWatchdog_AWriteDuringTheGraceNeverShortensItOrFiresAgain(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	wroteInGrace := false
	rig.waiter.behave = func(_ int, _ time.Time) (wake.Wake, bool) {
		if len(rig.kills) == 1 && !wroteInGrace {
			wroteInGrace = true
			return rig.writeAt(rig.clock.now.Add(2 * time.Second)), true
		}
		return wake.Wake{}, false
	}

	rc := rig.run()

	if rc != ExitOK || !wroteInGrace {
		t.Fatalf("rc %d wroteInGrace %v stderr %s", rc, wroteInGrace, rig.stderr.String())
	}
	rig.assertOneKillSequenceAt(watchdogStart.Add(600 * time.Second))
}
