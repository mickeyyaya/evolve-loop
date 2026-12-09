package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/checkpoint"
	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxmover"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
)

const (
	cycleParkReleaseReason = "cycle-parked"
	cycleParkShipPhase     = "ship"
)

type cycleParkDeps struct {
	Signal func(pid int) error
	Now    func() time.Time
}

func defaultCycleParkDeps() cycleParkDeps {
	return cycleParkDepsFor(gccmd.Processes())
}

func cycleParkDepsFor(host gccmd.ProcessHost) cycleParkDeps {
	return cycleParkDeps{
		Signal: func(pid int) error { return host.Signal(pid, syscall.SIGTERM) },
		Now:    time.Now,
	}
}

func runCyclePark(args []string, stdout, stderr io.Writer) int {
	return runCycleParkWith(args, stdout, stderr, defaultCycleParkDeps())
}

func runCycleParkWith(args []string, stdout, stderr io.Writer, deps cycleParkDeps) int {
	fs := flag.NewFlagSet("evolve cycle park", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", "", "project root (default: $EVOLVE_PROJECT_ROOT or cwd)")
	cycle := fs.Int("cycle", 0, "the live lane cycle to park")
	reason := fs.String("reason", "", "why the lane is parked (required)")
	asJSON := fs.Bool("json", false, "print the result as JSON")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || *cycle <= 0 || strings.TrimSpace(*reason) == "" {
		fmt.Fprintln(stderr, "usage: evolve cycle park --cycle N --reason R [--json] [--project-root P]")
		return cliExitUsage
	}
	root, err := loopStopRoot(*projectRoot, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "cycle park: cwd: %v\n", err)
		return cliExitIO
	}
	evolveDir := paths.EvolveDirOf(root)
	runDir := filepath.Join(evolveDir, "runs", "cycle-"+strconv.Itoa(*cycle))
	statePath := filepath.Join(runDir, core.CycleStateFile)
	phase, ok := parkLanePhase(statePath)
	if !ok {
		fmt.Fprintf(stderr, "cycle park: cycle %d has no run state at %s; nothing parked\n", *cycle, statePath)
		return cliExitInput
	}
	lease, live := runlease.LiveOwner(runDir, deps.Now())
	if !live {
		fmt.Fprintf(stderr, "cycle park: refused: cycle %d (phase %s) has no live lane to park\n", *cycle, phase)
		return cliExitRefused
	}
	if why := parkBoundary(evolveDir, phase, lease.OwnerPID); why != "" {
		fmt.Fprintf(stderr, "cycle park: refused: cycle %d %s; park at the next planned boundary\n", *cycle, why)
		return cliExitRefused
	}
	result := cyclestate.ParkRecord{Cycle: *cycle, Phase: phase, Reason: *reason, OwnerPID: lease.OwnerPID, ParkedAt: deps.Now().UTC().Format(time.RFC3339)}
	if rc := keepParkedWork(root, evolveDir, runDir, statePath, result, deps.Now(), stderr); rc != cliExitOK {
		return rc
	}
	if err := deps.Signal(lease.OwnerPID); err != nil {
		fmt.Fprintf(stderr, "cycle park: cycle %d parked and released, but pid %d was not signalled: %v\n", *cycle, lease.OwnerPID, err)
		return unparkAfterFailure(runDir, stderr)
	}
	result.Outcome = cyclestate.OutcomeParked
	if *asJSON {
		return printVerbJSON("cycle park", result, stdout, stderr)
	}
	fmt.Fprintf(stdout, "parked cycle %d at phase %s: worktree and item kept, lease and admission cell released; reason: %s\n", result.Cycle, result.Phase, result.Reason)
	return cliExitOK
}

func parkLanePhase(statePath string) (string, bool) {
	raw, err := os.ReadFile(statePath)
	if err != nil {
		return "", false
	}
	var state struct {
		Phase string `json:"phase"`
	}
	if json.Unmarshal(raw, &state) != nil || state.Phase == "" {
		return "", false
	}
	return state.Phase, true
}

func parkBoundary(evolveDir, phase string, ownerPID int) string {
	switch {
	case phase == cycleParkShipPhase:
		return fmt.Sprintf("is in the %s phase, whose land step cannot be interrupted", phase)
	case shipwindow.HeldBy(evolveDir, ownerPID):
		return fmt.Sprintf("holds the ship window at phase %s", phase)
	}
	return ""
}

func keepParkedWork(root, evolveDir, runDir, statePath string, rec cyclestate.ParkRecord, now time.Time, stderr io.Writer) int {
	if _, err := checkpoint.ParkCheckpoint(statePath, rec.Phase, now); err != nil {
		fmt.Fprintf(stderr, "cycle park: cycle %d: save the resume point: %v\n", rec.Cycle, err)
		return cliExitFailed
	}
	if err := cyclestate.WriteParkRecord(runDir, rec); err != nil {
		fmt.Fprintf(stderr, "cycle park: cycle %d: %v\n", rec.Cycle, err)
		return cliExitFailed
	}
	signals, closeSignals := newRoleSignalCenter("checkpoint", root, evolveDir, stderr)
	defer closeSignals()
	opts := inboxmover.Options{ProjectRoot: root, Ledger: ledger.New(evolveDir, ledger.WithSignals(signals)), Stderr: stderr, Signals: signals}
	if _, err := inboxmover.ReleaseCycleProcessingWithReason(opts, rec.Cycle, cycleParkReleaseReason); err != nil {
		fmt.Fprintf(stderr, "cycle park: cycle %d: release the inbox claims: %v\n", rec.Cycle, err)
		return unparkAfterFailure(runDir, stderr)
	}
	if err := runlease.Release(runDir); err != nil {
		fmt.Fprintf(stderr, "cycle park: cycle %d: %v\n", rec.Cycle, err)
		return unparkAfterFailure(runDir, stderr)
	}
	return cliExitOK
}

func unparkAfterFailure(runDir string, stderr io.Writer) int {
	if err := cyclestate.ClearParkRecord(runDir); err != nil {
		fmt.Fprintf(stderr, "cycle park: %v\n", err)
	}
	return cliExitFailed
}
