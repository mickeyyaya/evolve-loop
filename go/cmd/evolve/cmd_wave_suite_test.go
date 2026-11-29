package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
)

type suiteCall struct {
	args []string
	dir  string
}

func suiteEnv(code int, runErr error, calls *[]suiteCall) waveEnv {
	env := defaultWaveEnv()
	env.suiteRun = func(_ context.Context, _, dir string, args, _ []string, _ io.Reader, _, _ io.Writer) (int, error) {
		*calls = append(*calls, suiteCall{args: args, dir: dir})
		return code, runErr
	}
	return env
}

func liveWaveRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	runDir := filepath.Join(root, ".evolve", "runs", "cycle-1")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runlease.Write(runDir, runlease.Lease{RunID: "01WAVE", OwnerPID: os.Getpid()}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestWaveSuite_NoLiveWaveRunsTheSuiteThroughTheLaneBudget(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(3, nil, &calls), []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 3 || len(calls) != 1 || calls[0].dir != filepath.Join(root, "go") {
		t.Fatalf("rc = %d, calls = %v; want 3 and one run in %s/go", rc, calls, root)
	}
	want := lanebudget.Args([]string{"test", "-count=1", "./..."})
	if len(calls[0].args) != len(want) {
		t.Errorf("argv = %v, want %v", calls[0].args, want)
	}
}

func TestWaveSuite_ALiveWaveWithAFreeSlotRunsAndReleasesTheSlot(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(0, nil, &calls), []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 0 || len(calls) != 1 {
		t.Fatalf("rc = %d, calls = %d, stderr %s", rc, len(calls), stderr.String())
	}
	if _, err := os.Stat(lanebudget.SuiteSlotPath(filepath.Join(root, ".evolve"))); !os.IsNotExist(err) {
		t.Errorf("slot after the suite: %v, want it released", err)
	}
}

func TestWaveSuite_ARunnerErrorIsAnIOFailure(t *testing.T) {
	t.Parallel()
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(0, errors.New("no go"), &calls), []string{"suite", "--project-root", t.TempDir()}, &stdout, &stderr)

	if rc != cliExitIO {
		t.Errorf("rc = %d, want %d", rc, cliExitIO)
	}
}

func TestWaveSuite_AnUnclaimableSlotIsAnIOFailure(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	slot := lanebudget.SuiteSlotPath(filepath.Join(root, ".evolve"))
	if err := os.MkdirAll(filepath.Join(slot, "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(0, nil, &calls), []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != cliExitIO || len(calls) != 0 {
		t.Errorf("rc = %d, calls = %d, want %d and no run", rc, len(calls), cliExitIO)
	}
}

func TestWaveSuite_BadInvocationsAreUsageOrIOErrors(t *testing.T) {
	t.Parallel()
	var calls []suiteCall
	env := suiteEnv(0, nil, &calls)
	failRoot := suiteEnv(0, nil, &calls)
	failRoot.resolveRoot = func(string, io.Writer) (string, error) { return "", errors.New("no root") }
	tests := []struct {
		name string
		env  waveEnv
		args []string
		want int
	}{
		{"unknown flag", env, []string{"suite", "--nope"}, cliExitUsage},
		{"operand", env, []string{"suite", "extra"}, cliExitUsage},
		{"unresolvable root", failRoot, []string{"suite"}, cliExitIO},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			if rc := runWaveWith(tc.env, tc.args, &stdout, &stderr); rc != tc.want {
				t.Errorf("rc = %d, want %d\n%s", rc, tc.want, stderr.String())
			}
		})
	}
	if len(calls) != 0 {
		t.Errorf("suite ran %d time(s) on a bad invocation", len(calls))
	}
}
