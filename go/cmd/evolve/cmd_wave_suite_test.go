package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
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

func TestWaveSuite_NoLiveWaveRunsTheSuiteAtTheConsoleK(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	var calls []suiteCall
	var stdout, stderr bytes.Buffer
	env := suiteEnv(3, nil, &calls)
	env.tokens = &consoleTokens{cpus: func() int { return 14 }}

	rc := runWaveWith(env, []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 3 || len(calls) != 1 || calls[0].dir != filepath.Join(root, "go") {
		t.Fatalf("rc = %d, calls = %v; want 3 and one run in %s/go", rc, calls, root)
	}
	want := lanebudget.ArgsFor(6, []string{"test", "-count=1", "./..."})
	if strings.Join(calls[0].args, " ") != strings.Join(want, " ") {
		t.Errorf("argv = %v, want %v", calls[0].args, want)
	}
}

func TestWaveSuite_RunsAtTheConsoleKAndTheHeldEventReachesTheWaveCenterWithTokens(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(`{"gates":{"cpu_token_pool":8}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotArgs, gotEnv []string
	env := defaultWaveEnv()
	env.tokens = &consoleTokens{cpus: func() int { return 14 }}
	env.suiteRun = func(_ context.Context, _, _ string, args, runEnv []string, _ io.Reader, _, _ io.Writer) (int, error) {
		gotArgs, gotEnv = args, runEnv
		return 0, nil
	}
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(env, []string{"suite", "--project-root", root}, &stdout, &stderr)

	if want := lanebudget.ArgsFor(4, []string{"test", "-count=1", "./..."}); rc != 0 || strings.Join(gotArgs, " ") != strings.Join(want, " ") || !strings.Contains(strings.Join(gotArgs, " "), "-p 4 -parallel 4") {
		t.Errorf("rc = %d, argv = %v, want %v", rc, gotArgs, want)
	}
	if !slices.Contains(gotEnv, "GOMAXPROCS=4") {
		t.Errorf("the suite env has no GOMAXPROCS=4 (variable names checked only)")
	}
	data, err := os.ReadFile(filepath.Join(root, ".evolve", "signals.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	held := ""
	for _, line := range strings.Split(string(data), "\n") {
		if strings.Contains(line, `"code":"HOST_VERIFY_LOCK_HELD"`) {
			held = line
		}
	}
	for _, want := range []string{`"source":"wave-suite"`, `"tokens":"4"`, `"caller":"console"`, `"cpu_ms"`, `"held_ms"`} {
		if !strings.Contains(held, want) {
			t.Errorf("held event %q lacks %s", held, want)
		}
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

func TestWaveSuite_ALiveWaveQueuesBehindALaneThatHoldsTheHostLockAndStartsNoGoTestUntilItReleases(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	env := defaultWaveEnv()
	env.suiteRun = func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
		close(started)
		return 0, nil
	}
	finished := make(chan int, 1)
	go func() {
		var stdout, stderr bytes.Buffer
		finished <- runWaveWith(env, []string{"suite", "--project-root", root}, &stdout, &stderr)
	}()

	select {
	case <-started:
		t.Fatal("the suite started its go test while a lane held the host verification lock")
	case <-time.After(700 * time.Millisecond):
	}
	hold()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("the suite never started after the lane released the lock")
	}
	if rc := <-finished; rc != 0 {
		t.Errorf("rc = %d, want 0", rc)
	}
	lock, _ := verifylock.LockPath(root)
	if left, _ := os.ReadDir(verifylock.QueueDir(lock)); len(left) != 0 {
		t.Errorf("tickets left after the suite: %d", len(left))
	}
}

func TestWaveSuite_TheSuiteHoldsTheHostLockWhileItsGoTestRunsAndReleasesItAfter(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	var recordDuring string
	env := defaultWaveEnv()
	env.suiteRun = func(context.Context, string, string, []string, []string, io.Reader, io.Writer, io.Writer) (int, error) {
		lock, _ := verifylock.LockPath(root)
		raw, _ := os.ReadFile(lock)
		recordDuring = string(raw)
		return 0, nil
	}
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(env, []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 0 || !strings.Contains(recordDuring, `"source":"wave-suite"`) {
		t.Errorf("rc = %d, holder record during the run = %q, want source wave-suite", rc, recordDuring)
	}
	after, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatalf("the lock must be free after the suite: %v", err)
	}
	after()
}

func TestWaveSuite_AnUnusableHostLockWarnsAndStillRunsTheSuite(t *testing.T) {
	t.Parallel()
	root := liveWaveRoot(t)
	lock, _ := verifylock.LockPath(root)
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(0, nil, &calls), []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 0 || len(calls) != 1 || !strings.Contains(stderr.String(), "host verification lock is unusable") {
		t.Errorf("rc = %d, calls = %d, stderr = %q, want a warning and one suite run", rc, len(calls), stderr.String())
	}
}

func TestWaveSuite_NoLiveWaveTakesNoHostLock(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	hold, err := verifylock.Acquire(context.Background(), root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer hold()
	var calls []suiteCall
	var stdout, stderr bytes.Buffer

	rc := runWaveWith(suiteEnv(0, nil, &calls), []string{"suite", "--project-root", root}, &stdout, &stderr)

	if rc != 0 || len(calls) != 1 {
		t.Errorf("rc = %d, calls = %d, want the suite to run at once when no wave runs", rc, len(calls))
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
