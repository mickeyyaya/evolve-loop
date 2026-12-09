package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

func TestCyclePark_ALaneWithNoLiveLeaseIsRefusedAndKeptWhole(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	if err := runlease.Release(lane.runDir); err != nil {
		t.Fatal(err)
	}

	rc, _, stderr := lane.parkWith(sender.deps())

	if rc != cliExitRefused || !strings.Contains(stderr, "no live lane") || !strings.Contains(stderr, "build") {
		t.Errorf("rc = %d stderr = %q, want %d naming the phase and the missing lane", rc, stderr, cliExitRefused)
	}
	if len(sender.sent()) != 0 || len(lane.claimedFiles(t)) != 1 {
		t.Errorf("signalled = %v claims = %v, want no signal and the claim kept", sender.sent(), lane.claimedFiles(t))
	}
}

func TestCyclePark_AStateWithNoPhaseIsNotALane(t *testing.T) {
	t.Parallel()
	for name, body := range map[string]string{"not json": "{broken", "empty phase": `{"phase":""}`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lane := seedParkLane(t, "build")
			sender := &parkSender{}
			writeE2File(t, lane.statePath, body)

			rc, _, stderr := lane.parkWith(sender.deps())

			if rc != cliExitInput || !strings.Contains(stderr, "no run state") || len(sender.sent()) != 0 {
				t.Errorf("rc = %d stderr = %q signalled = %v, want %d and no signal", rc, stderr, sender.sent(), cliExitInput)
			}
		})
	}
}

func TestCyclePark_AFailedSignalIsReportedAndLeavesNoParkRecordForALaneThatKeepsRunning(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{err: errors.New("no such process")}

	rc, stdout, stderr := lane.parkWith(sender.deps())

	if rc != cliExitFailed || stdout != "" || !strings.Contains(stderr, "was not signalled") || !strings.Contains(stderr, "no such process") {
		t.Errorf("rc = %d stdout = %q stderr = %q, want %d and a not-signalled message with the cause", rc, stdout, stderr, cliExitFailed)
	}
	if lane.hasParkRecord() {
		t.Error("park record kept after a failed signal: the lane was never told to stop, so a later real failure of it would be reported as deferred")
	}
}

func TestCyclePark_AFailedClaimReleaseLeavesNoParkRecordAndTheLeaseKept(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("a root user can write a directory with no mode bits")
	}
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	dir := filepath.Dir(inboxbatch.ProcessingCycleDir(filepath.Join(lane.evolveDir, "inbox"), parkCycle))
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	rc, _, _ := lane.parkWith(sender.deps())

	if rc != cliExitFailed {
		t.Errorf("rc = %d, want %d", rc, cliExitFailed)
	}
	if lane.hasParkRecord() {
		t.Error("park record left by a park whose claim release failed")
	}
	if _, live := runlease.LiveOwner(lane.runDir, time.Now()); !live {
		t.Error("the lease of a lane that was not parked was released")
	}
}

func TestCyclePark_EachKeepStepFailureStopsThePark(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		break_ func(t *testing.T, l parkLane)
		want   string
	}{
		{"the resume point cannot be saved", func(t *testing.T, l parkLane) {
			writeE2File(t, l.statePath, `{"phase":"build","checkpoint":"x"}`)
		}, "save the resume point"},
		{"the park record cannot be written", func(t *testing.T, l parkLane) {
			if err := os.MkdirAll(filepath.Join(l.runDir, cyclestate.ParkFileName, "held"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, "park record"},
		{"the inbox claims cannot be released", func(t *testing.T, l parkLane) {
			if os.Geteuid() == 0 {
				t.Skip("a root user can write a directory with no mode bits")
			}
			dir := filepath.Dir(inboxbatch.ProcessingCycleDir(filepath.Join(l.evolveDir, "inbox"), parkCycle))
			if err := os.Chmod(dir, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
		}, "release the inbox claims"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lane := seedParkLane(t, "build")
			sender := &parkSender{}
			c.break_(t, lane)

			rc, _, stderr := lane.parkWith(sender.deps())

			if rc != cliExitFailed || !strings.Contains(stderr, c.want) || !strings.Contains(stderr, strconv.Itoa(parkCycle)) {
				t.Errorf("rc = %d stderr = %q, want %d naming %q and cycle %d", rc, stderr, cliExitFailed, c.want, parkCycle)
			}
			if len(sender.sent()) != 0 {
				t.Errorf("a failed keep signalled pids %v, want none: the signal comes after every state change", sender.sent())
			}
		})
	}
}

func TestCycleParkDepsFor_SignalsTheLaneOwnerWithSIGTERM(t *testing.T) {
	t.Parallel()
	var gotPID int
	var gotSig syscall.Signal
	errSent := errors.New("sent")
	host := gccmd.ProcessHost{Signal: func(pid int, sig syscall.Signal) error {
		gotPID, gotSig = pid, sig
		return errSent
	}}

	deps := cycleParkDepsFor(host)

	if err := deps.Signal(4242); !errors.Is(err, errSent) {
		t.Errorf("Signal error = %v, want the host's error passed through", err)
	}
	if gotPID != 4242 || gotSig != syscall.SIGTERM {
		t.Errorf("host got pid %d signal %v, want 4242 SIGTERM", gotPID, gotSig)
	}
	if deps.Now == nil {
		t.Error("Now is nil, want a clock")
	}
}

func TestCyclePark_ReportsAMissingWorkingDirectory(t *testing.T) {
	t.Setenv("EVOLVE_PROJECT_ROOT", "")
	saved := processGetwd
	processGetwd = func() (string, error) { return "", errors.New("gone") }
	t.Cleanup(func() { processGetwd = saved })
	sender := &parkSender{}
	var out, errOut bytes.Buffer

	rc := runCycleParkWith([]string{"--cycle", "1", "--reason", "r"}, &out, &errOut, sender.deps())

	if rc != cliExitIO || !strings.Contains(errOut.String(), "cwd") || len(sender.sent()) != 0 {
		t.Errorf("no cwd = rc %d stderr %q signalled %v, want %d naming cwd and no signal", rc, errOut.String(), sender.sent(), cliExitIO)
	}
}

func TestKeepParkedWork_AnUnremovableLeaseStopsThePark(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	leasePath := runlease.PathIn(lane.runDir)
	if err := os.Remove(leasePath); err != nil {
		t.Fatal(err)
	}
	writeE2File(t, filepath.Join(leasePath, "held"), "x")
	rec := cyclestate.ParkRecord{Cycle: parkCycle, Phase: "build", Reason: "r", OwnerPID: os.Getpid()}
	var errOut bytes.Buffer

	rc := keepParkedWork(lane.root, lane.evolveDir, lane.runDir, lane.statePath, rec, time.Now(), &errOut)

	if rc != cliExitFailed || !strings.Contains(errOut.String(), "release") || !strings.Contains(errOut.String(), strconv.Itoa(parkCycle)) {
		t.Errorf("rc = %d stderr = %q, want %d naming the lease release and cycle %d", rc, errOut.String(), cliExitFailed, parkCycle)
	}
}

func TestUnparkAfterFailure_ReportsARecordThatCannotBeClearedAndStillFails(t *testing.T) {
	t.Parallel()
	runDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(runDir, cyclestate.ParkFileName, "held"), 0o755); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer

	rc := unparkAfterFailure(runDir, &stderr)

	if rc != cliExitFailed || !strings.Contains(stderr.String(), "clear park record") {
		t.Errorf("rc = %d stderr = %q, want %d naming the record that stayed", rc, stderr.String(), cliExitFailed)
	}
}
