package phasewatchdog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/events/wake"
)

type scriptedWaiter struct {
	armErr   error
	waitErr  error
	failFrom int
	onWait   func(call int)
	waits    int
}

func (s *scriptedWaiter) Arm(wake.Targets) error { return s.armErr }

func (s *scriptedWaiter) Wait(_ context.Context, _ time.Time) (wake.Wake, error) {
	s.waits++
	if s.onWait != nil {
		s.onWait(s.waits)
	}
	if s.waits >= s.failFrom {
		return wake.Wake{}, s.waitErr
	}
	return wake.Wake{}, nil
}

func (r *watchdogRig) runWith(mutate func(*Config)) int {
	r.t.Helper()
	cfg := Config{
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
	}
	mutate(&cfg)
	return Run(cfg, &r.stderr)
}

func TestPhaseWatchdog_FireWritesTheStallEvidence(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)

	rc := rig.run()

	body, err := os.ReadFile(filepath.Join(rig.ws, "stall-progress.json"))
	if rc != ExitOK || err != nil || !strings.Contains(string(body), `"idle_s":600`) {
		t.Errorf("rc %d err %v body %s, want stall-progress.json with the idle seconds", rc, err, body)
	}
	if rig.stallEvents() != 1 {
		t.Errorf("want one stall event")
	}
}

func TestPhaseWatchdog_AFreshCycleStateOrLedgerIsTheNewestActivity(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"cycle-state.json", "ledger.jsonl"} {
		rig := newWatchdogRig(t)
		root := t.TempDir()
		path := filepath.Join(root, name)
		if name == "ledger.jsonl" {
			path = filepath.Join(root, ".evolve", name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		fresh := watchdogStart.Add(100 * time.Second)
		if err := os.WriteFile(path, []byte(`{"phase":"build"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, fresh, fresh); err != nil {
			t.Fatal(err)
		}

		rc := rig.runWith(func(c *Config) {
			c.ProjectRoot = root
			if name == "cycle-state.json" {
				c.CycleStatePath = path
			}
		})

		if rc != ExitOK || len(rig.kills) != 2 || !rig.kills[0].at.Equal(fresh.Add(600*time.Second)) || !strings.Contains(rig.stderr.String(), "last file: "+path) {
			t.Errorf("%s: rc %d kills %v log %s, want the fire 600 s after the fresh file", name, rc, rig.kills, rig.stderr.String())
		}
	}
}

func TestPhaseWatchdog_APhaseAdvanceMovesTheBaselineToTheAdvance(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	state := filepath.Join(rig.ws, "cycle-state.json")
	old := watchdogStart.Add(-1000 * time.Second)
	setPhase := func(phase string) {
		if err := os.WriteFile(state, []byte(`{"phase":"`+phase+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(state, old, old); err != nil {
			t.Fatal(err)
		}
	}
	setPhase("intent")
	advanceAt := watchdogStart.Add(200 * time.Second)
	rig.waiter.behave = func(call int, _ time.Time) (wake.Wake, bool) {
		if call != 1 {
			return wake.Wake{}, false
		}
		rig.clock.now = advanceAt
		setPhase("audit")
		return wake.Wake{Changed: true}, true
	}

	rc := rig.runWith(func(c *Config) { c.CycleStatePath = state })

	log := rig.stderr.String()
	if rc != ExitOK || !strings.Contains(log, "phase observed: 'intent'") || !strings.Contains(log, "phase advance: 'intent' → 'audit'") {
		t.Fatalf("rc %d log %s, want the phase observed and its advance", rc, log)
	}
	if len(rig.kills) != 2 || !rig.kills[0].at.Equal(advanceAt.Add(600*time.Second)) || !strings.Contains(log, "<phase-start anchor (phase=audit)>") {
		t.Errorf("kills %v log %s, want the fire 600 s after the advance", rig.kills, log)
	}
}

func TestPhaseWatchdog_WithNoActivityItWaitsWithNoDeadlineUntilAFileAppears(t *testing.T) {
	t.Parallel()
	ws := tempWorkspace(t)
	rig := &watchdogRig{t: t, ws: ws, activity: filepath.Join(ws, "late.log"), clock: &fakeClock{now: watchdogStart}}
	rig.waiter = &fakeWaiter{t: t, clock: rig.clock}
	var firstDeadline time.Time
	rig.waiter.behave = func(call int, deadline time.Time) (wake.Wake, bool) {
		if call != 1 {
			return wake.Wake{}, false
		}
		firstDeadline = deadline
		if err := os.WriteFile(rig.activity, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		rig.touch(watchdogStart)
		return wake.Wake{Changed: true}, true
	}

	rc := rig.run()

	if rc != ExitOK || !firstDeadline.IsZero() || len(rig.kills) != 2 {
		t.Errorf("rc %d first deadline %v kills %v, want no deadline before any activity and the fire after it", rc, firstDeadline, rig.kills)
	}
}

func TestPhaseWatchdog_AFailedArmOrWaitIsExitTwo(t *testing.T) {
	t.Parallel()
	cases := map[string]*scriptedWaiter{
		"arm":  {armErr: errors.New("no watch")},
		"wait": {waitErr: errors.New("kernel gone"), failFrom: 1},
	}
	for name, waiter := range cases {
		rig := newWatchdogRig(t)

		rc := rig.runWith(func(c *Config) { c.Waiter = waiter })

		if rc != ExitWaitFailed || len(rig.kills) != 0 {
			t.Errorf("%s: rc %d kills %v, want exit %d and no kill", name, rc, rig.kills, ExitWaitFailed)
		}
	}
}

func TestPhaseWatchdog_AFailedGraceWaitStillEndsWithSigkill(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	graceFails := &scriptedWaiter{waitErr: errors.New("kernel gone"), failFrom: 2}
	graceFails.onWait = func(call int) {
		if call == 1 {
			rig.clock.now = watchdogStart.Add(600 * time.Second)
		}
	}

	rc := rig.runWith(func(c *Config) { c.Waiter = graceFails })

	if rc != ExitOK || len(rig.kills) != 2 || !strings.Contains(rig.stderr.String(), "grace wait failed") {
		t.Errorf("rc %d kills %v log %s, want SIGTERM then SIGKILL despite the failed grace wait", rc, rig.kills, rig.stderr.String())
	}
}

func TestPhaseWatchdog_TheKernelWaiterOpensOrFailsWithExitTwo(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	rc := rig.runWith(func(c *Config) {
		c.Waiter = nil
		c.OpenWaiter = func() (Waiter, error) { return nil, errors.New("no kernel wake") }
	})
	if rc != ExitWaitFailed || !strings.Contains(rig.stderr.String(), "no kernel wake") {
		t.Errorf("rc %d log %s, want exit %d naming the cause", rc, rig.stderr.String(), ExitWaitFailed)
	}

	opened := newWatchdogRig(t)
	rc = opened.runWith(func(c *Config) {
		c.Waiter = nil
		c.OpenWaiter = func() (Waiter, error) { return opened.waiter, nil }
	})
	if rc != ExitOK || len(opened.kills) != 2 {
		t.Errorf("rc %d kills %v, want the opened waiter to drive the watch", rc, opened.kills)
	}

	real, err := kernelWaiter()
	if err != nil || real == nil {
		t.Fatalf("kernelWaiter = %v, %v", real, err)
	}
	if closer, ok := real.(interface{ Close() error }); !ok || closer.Close() != nil {
		t.Errorf("the kernel waiter has no clean Close")
	}
}

func TestPhaseWatchdog_ActivityGlobOfABadWorkspaceFindsNothing(t *testing.T) {
	t.Parallel()
	w := &watchdog{cfg: Config{Workspace: "[bad"}}

	if files := w.activityFiles(); len(files) != 0 {
		t.Errorf("files %v, want none for a workspace that is a bad glob pattern", files)
	}
}

func TestPhaseWatchdog_TargetsKeepOnlyWhatExists(t *testing.T) {
	t.Parallel()
	rig := newWatchdogRig(t)
	root := t.TempDir()
	state := filepath.Join(root, "gone", "cycle-state.json")

	rc := rig.runWith(func(c *Config) { c.CycleStatePath = state; c.ProjectRoot = root })

	if rc != ExitOK || len(rig.waiter.arms) == 0 {
		t.Fatalf("rc %d arms %v", rc, rig.waiter.arms)
	}
	for _, targets := range rig.waiter.arms {
		if len(targets.Dirs) != 1 || targets.Dirs[0] != rig.ws || len(targets.Files) != 1 || targets.Files[0] != rig.activity {
			t.Errorf("targets %+v, want only the workspace and its one activity file", targets)
		}
	}
}
