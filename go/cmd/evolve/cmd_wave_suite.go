package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func runWaveSuite(env waveEnv, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("evolve wave suite", flag.ContinueOnError)
	fs.SetOutput(stderr)
	projectRoot := fs.String("project-root", "", "project root (default: $EVOLVE_PROJECT_ROOT or cwd)")
	if err := fs.Parse(args); err != nil {
		return waveUsageError(stderr, err)
	}
	if fs.NArg() > 0 {
		return waveUsageError(stderr, fmt.Errorf("wave suite takes no operand, got %q", fs.Args()))
	}
	plane, err := resolveWavePlane(env, *projectRoot, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%s%v\n", wavePrefix, err)
		return cliExitIO
	}
	tokens := env.tokens
	if tokens == nil {
		tokens = &consoleTokens{}
	}
	k := tokens.procs(plane.root, stderr)
	signals, closeSignals := newRoleSignalCenter("wave", plane.root, plane.evolveDir, stderr)
	defer closeSignals()
	live := waveLiveRuns(plane.evolveDir, env.now())
	if len(live) > 0 {
		holder, release, err := lanebudget.ClaimSuiteSlot(lanebudget.SuiteSlotPath(plane.evolveDir), os.Getpid())
		if err != nil {
			fmt.Fprintf(stderr, "%scannot take the console suite slot: %v\n", wavePrefix, err)
			return cliExitIO
		}
		if release == nil {
			fmt.Fprintf(stderr, "%srefused: at most 1 console full suite runs while a wave runs; pid %d holds the slot; wave run %s is live (owner pid %d)\n",
				wavePrefix, holder, live[0].Lease.RunID, live[0].Lease.OwnerPID)
			return cliExitRefused
		}
		defer release()
		unlock, lockErr := verifylock.Observer{Source: "wave-suite", Tokens: k, Caller: signalcenter.LockCallerConsole, Signals: signals}.Acquire(context.Background(), plane.root, stderr)
		if lockErr != nil {
			fmt.Fprintf(stderr, "%sthe host verification lock is unusable (%v); the suite runs without its place in the queue\n", wavePrefix, lockErr)
		} else {
			defer unlock()
		}
	}
	code, err := env.suiteRun(context.Background(), "go", filepath.Join(plane.root, "go"), lanebudget.ArgsFor(k, []string{"test", "-count=1", "./..."}), lanebudget.EnvFor(k, ipcenv.GoTestEnv()), nil, stdout, stderr)
	if err != nil {
		fmt.Fprintf(stderr, "%sthe full suite did not start: %v\n", wavePrefix, err)
		return cliExitIO
	}
	return code
}
