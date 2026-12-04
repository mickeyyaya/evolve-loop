package orchestrator

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const composedGateStall = 30 * time.Minute

func appendGateLog(t *testing.T, dir, name string, at time.Time, lines ...string) {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func finishedPackage(i int) string {
	return "ok  \tgithub.com/mickeyyaya/evolve-loop/go/internal/pkg" + string(rune('a'+i%26)) + "\t4.2s\tcoverage: 97.0% of statements"
}

func holderLane() Lane {
	return Lane{Key: "A", Scope: []string{"A"}, Started: epoch.Add(-time.Hour)}
}

func TestRunsHeartbeat_ComposedGateFinishingAPackageEveryFewMinutesIsNeverStalled(t *testing.T) {
	clock, events, g := newFakeClock(), &eventLog{}, newGatedLaunch()
	runs := t.TempDir()
	dir := writeCycle(t, runs, 50, []string{"A"}, epoch)
	leases := NewLeases(LeaseConfig{Stage: StageEnforce, Deadline: 5 * time.Hour, Stall: composedGateStall}, clock, RunsHeartbeat(runs), events.publish)
	done := runLane(leases.Watch(g.launch, nil), "A")
	waitStart(t, g)

	for minute := 1; minute <= 40; minute++ {
		clock.Advance(time.Minute)
		if minute%4 == 0 {
			appendGateLog(t, dir, "composed-gate-test.log", clock.Now(), finishedPackage(minute))
		}
		if got := events.withCode(CodeLaneStalled); len(got) != 0 {
			t.Fatalf("stall events = %+v at minute %d with a package finished every 4 minutes, want none", got, minute)
		}
	}

	clock.Advance(31 * time.Minute)
	if got := events.withCode(CodeLaneStalled); len(got) != 1 {
		t.Errorf("stall events = %+v 31 minutes after the last finished package, want one", got)
	}
	g.finish("A", 0)
	<-done
}

func TestRunsHeartbeat_ComposedGateLogWritesWithoutAFinishedPackageStall(t *testing.T) {
	clock, events, g := newFakeClock(), &eventLog{}, newGatedLaunch()
	runs := t.TempDir()
	dir := writeCycle(t, runs, 51, []string{"A"}, epoch)
	leases := NewLeases(LeaseConfig{Stage: StageEnforce, Deadline: 5 * time.Hour, Stall: composedGateStall}, clock, RunsHeartbeat(runs), events.publish)
	done := runLane(leases.Watch(g.launch, nil), "A")
	waitStart(t, g)

	noise := []string{"=== RUN   TestSlowSuite", "waiting for the build cache lock", "--- FAIL: TestFlaky (0.01s)", "FAIL", "treewalk: 12450 paths under ."}
	for minute := 1; minute <= 29; minute++ {
		clock.Advance(time.Minute)
		if minute%2 == 0 {
			appendGateLog(t, dir, "composed-gate-test.log", clock.Now(), noise[minute%len(noise)])
		}
	}
	if got := events.withCode(CodeLaneStalled); len(got) != 0 {
		t.Fatalf("stall events = %+v at 29 minutes, want none before the stall window", got)
	}

	clock.Advance(2 * time.Minute)
	got := events.withCode(CodeLaneStalled)
	if len(got) != 1 {
		t.Fatalf("stall events = %+v at 31 minutes of log writes and no finished package, want one", got)
	}
	if want := epoch.UTC().Format(time.RFC3339); got[0].Fields["last_heartbeat"] != want {
		t.Errorf("last_heartbeat = %q, want %q (log writes are not progress)", got[0].Fields["last_heartbeat"], want)
	}
	g.finish("A", 0)
	<-done
}

func TestRunsHeartbeat_ComposedGateCountsOnlyTheLineOfAFinishedPackage(t *testing.T) {
	finishedAt := epoch.Add(12 * time.Minute)
	cases := []struct {
		name    string
		line    string
		counted bool
	}{
		{"a passed package", "ok  \tgithub.com/x/y\t0.5s", true},
		{"a cached passed package", "ok  \tgithub.com/x/y\t(cached)", true},
		{"a failed package", "FAIL\tgithub.com/x/y\t1.2s", true},
		{"a package without test files", "?   \tgithub.com/x/y\t[no test files]", true},
		{"the bare FAIL line", "FAIL", false},
		{"a failed test", "--- FAIL: TestX (0.01s)", false},
		{"a running test", "=== RUN   TestX", false},
		{"the command echo", "go test -count=1 -tags acs ./acs/regression/...", false},
		{"a tree walk note", "treewalk: 12450 paths under .", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs := t.TempDir()
			dir := writeCycle(t, runs, 60, []string{"A"}, epoch)
			appendGateLog(t, dir, "composed-gate-test.log", finishedAt, tc.line)

			got, ok := RunsHeartbeat(runs)(holderLane())
			want := epoch
			if tc.counted {
				want = finishedAt
			}
			if !ok || !got.Equal(want) {
				t.Errorf("heartbeat = %v, %v, want %v", got, ok, want)
			}
		})
	}
}

func TestRunsHeartbeat_ComposedGateWritesAfterTheLastFinishedPackageAreNotProgress(t *testing.T) {
	runs := t.TempDir()
	dir := writeCycle(t, runs, 61, []string{"A"}, epoch)
	appendGateLog(t, dir, "composed-gate-test.log", epoch.Add(10*time.Minute), finishedPackage(1))
	appendGateLog(t, dir, "composed-gate-test.log", epoch.Add(25*time.Minute), "=== RUN   TestStuck", "still waiting")

	got, ok := RunsHeartbeat(runs)(holderLane())
	if !ok || got.After(epoch.Add(10*time.Minute)) {
		t.Errorf("heartbeat = %v, %v, want no later than the last finished package at %v", got, ok, epoch.Add(10*time.Minute))
	}
}

func TestRunsHeartbeat_ComposedGateTakesTheNewestFinishedPackageOfAnyGateLog(t *testing.T) {
	runs := t.TempDir()
	dir := writeCycle(t, runs, 62, []string{"A"}, epoch)
	appendGateLog(t, dir, "composed-gate-test.log", epoch.Add(5*time.Minute), finishedPackage(2))
	appendGateLog(t, dir, "composed-gate-acs.log", epoch.Add(9*time.Minute), "ok  \tgithub.com/x/acs/cycle1\t0.3s")
	appendGateLog(t, dir, "composed-gate-apicover.log", epoch.Add(7*time.Minute), finishedPackage(3))

	got, ok := RunsHeartbeat(runs)(holderLane())
	if want := epoch.Add(9 * time.Minute); !ok || !got.Equal(want) {
		t.Errorf("heartbeat = %v, %v, want %v", got, ok, want)
	}
}

func TestRunsHeartbeat_ComposedGateNeverMovesTheHeartbeatBackwards(t *testing.T) {
	runs := t.TempDir()
	dir := writeCycle(t, runs, 63, []string{"A"}, epoch, epoch.Add(20*time.Minute))
	appendGateLog(t, dir, "composed-gate-test.log", epoch.Add(5*time.Minute), finishedPackage(4))

	got, ok := RunsHeartbeat(runs)(holderLane())
	if want := epoch.Add(20 * time.Minute); !ok || !got.Equal(want) {
		t.Errorf("heartbeat = %v, %v, want the newer signal at %v", got, ok, want)
	}
}
