//go:build integration

package ciparity

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/coversplit"
	"github.com/mickeyyaya/evolve-loop/go/internal/fakeclitest"
)

const (
	shardFileName = ".test-shards"
	shardProbePkg = "gateprobe/internal/probe"
)

type streamEvent struct {
	Time    time.Time
	Action  string
	Package string
	Shard   string
	Test    string
}

type shardFixtureOptions struct {
	redFirstShard bool
	hangingRest   bool
	otherPackage  bool
}

func shardFixture(t *testing.T, opts shardFixtureOptions) (root, argLog string) {
	t.Helper()
	root = makeFixture(t)
	alpha := `if Alpha() != 1 { t.Fatal("wrong alpha") }`
	if opts.redFirstShard {
		alpha += `; t.Fatal("intentional first shard failure")`
	}
	zulu := `if Zulu() != 2 { t.Fatal("wrong zulu") }`
	if opts.hangingRest {
		zulu = `time.Sleep(45 * time.Second)`
	}
	writeMakeFixture(t, root, shardFileName, "./internal/probe a ^TestA\n")
	writeMakeFixture(t, root, "internal/probe/probe.go", "package probe\nfunc Alpha() int { return 1 }\nfunc Zulu() int { return 2 }\n")
	writeMakeFixture(t, root, "internal/probe/probe_test.go", "package probe\nimport (\n\t\"testing\"\n\t\"time\"\n)\nvar _ = time.Second\nfunc TestAlpha(t *testing.T) { "+alpha+" }\nfunc TestZulu(t *testing.T) { "+zulu+" }\n")
	if opts.otherPackage {
		writeMakeFixture(t, root, "internal/other/other.go", "package other\nfunc Value() int { return 3 }\n")
		writeMakeFixture(t, root, "internal/other/other_test.go", "package other\nimport \"testing\"\nfunc TestValue(t *testing.T) { if Value() != 3 { t.Fatal(\"wrong value\") } }\n")
	}
	argLog = filepath.Join(t.TempDir(), "go-test-args.txt")
	wrapper := "#!/bin/sh\nif [ \"$1\" = test ]; then echo \"$*\" >> '" + argLog + "'; fi\n" + makeGoBuildRedirect(t) + makeGoRunRedirect(t) + "exec go \"$@\"\n"
	fakeclitest.Install(t, filepath.Join(root, "probe-go"), wrapper)
	return root, argLog
}

func readStreamEvents(t *testing.T, path string) []streamEvent {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("read the stream: %v", err)
	}
	defer func() { _ = f.Close() }()
	var events []streamEvent
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 16*1024*1024)
	for sc.Scan() {
		var e streamEvent
		if len(sc.Bytes()) > 0 && sc.Bytes()[0] == '{' && json.Unmarshal(sc.Bytes(), &e) == nil {
			events = append(events, e)
		}
	}
	return events
}

func readArgLog(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func labelEvents(events []streamEvent, pkg, shard string) []streamEvent {
	var out []streamEvent
	for _, e := range events {
		if e.Package == pkg && e.Shard == shard {
			out = append(out, e)
		}
	}
	return out
}

func labelResult(events []streamEvent, shard string) (streamEvent, bool) {
	for _, e := range labelEvents(events, shardProbePkg, shard) {
		if e.Test == "" && (e.Action == "pass" || e.Action == "fail") {
			return e, true
		}
	}
	return streamEvent{}, false
}

func waitForRunEvent(t *testing.T, root, test string, limit time.Duration) string {
	t.Helper()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(limit)
	for {
		outs, _ := filepath.Glob(filepath.Join(root, "coverage.run.*.out"))
		for _, out := range outs {
			for _, e := range readStreamEvents(t, out) {
				if e.Action == "run" && e.Test == test {
					return out
				}
			}
		}
		select {
		case <-deadline:
			return ""
		case <-ticker.C:
		}
	}
}

func TestMakeTestIntegration_AShardedPackageRunsAsAChainAndKeepsItsCoverage(t *testing.T) {
	t.Parallel()
	root, _ := shardFixture(t, shardFixtureOptions{})

	out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS="+shardFileName, "TEST_JSON=stream.json")

	if err != nil {
		t.Fatalf("test-integration: %v\n%s", err, out)
	}
	events := readStreamEvents(t, filepath.Join(root, "stream.json"))
	for shard, test := range map[string]string{"a": "TestAlpha", "rest": "TestZulu"} {
		var tests []string
		for _, e := range labelEvents(events, shardProbePkg, shard) {
			if e.Test != "" && e.Action == "pass" {
				tests = append(tests, e.Test)
			}
		}
		if len(tests) != 1 || tests[0] != test {
			t.Errorf("shard %s ran %v, want only %s", shard, tests, test)
		}
	}
	first, okFirst := labelResult(events, "a")
	rest := labelEvents(events, shardProbePkg, "rest")
	if !okFirst || len(rest) == 0 || rest[0].Time.Before(first.Time) {
		t.Errorf("the second shard must start after the first ends: first result %v (%v), second starts %v", first.Time, okFirst, rest)
	}
	requireMake(t, root, "cover-strict")
	profile, err := os.ReadFile(filepath.Join(root, "coverage.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"probe.go:2.", "probe.go:3."} {
		if !regexp.MustCompile(regexp.QuoteMeta(line) + `\S+ 1 [1-9]`).Match(profile) {
			t.Errorf("coverage.txt must cover %s from both shards:\n%s", line, profile)
		}
	}
	requireNoRunFiles(t, root)
}

func TestMakeTestIntegration_ARedShardFailsTheRunAfterEveryShardRan(t *testing.T) {
	t.Parallel()
	root, _ := shardFixture(t, shardFixtureOptions{redFirstShard: true})

	out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS="+shardFileName, "TEST_JSON=stream.json")

	if err == nil || !strings.Contains(out, "intentional first shard failure") {
		t.Fatalf("a red shard must fail the run and show its output: %v\n%s", err, out)
	}
	events := readStreamEvents(t, filepath.Join(root, "stream.json"))
	if result, ok := labelResult(events, "rest"); !ok || result.Action != "pass" {
		t.Errorf("the second shard must still run after a red first shard: %+v %v", result, ok)
	}
	if _, statErr := os.Stat(filepath.Join(root, "coverage.txt")); !os.IsNotExist(statErr) {
		t.Errorf("a red shard left coverage.txt (stat err %v)", statErr)
	}
	requireNoRunFiles(t, root)
}

func TestMakeTestIntegration_TheChainTakesOneLaneOfTestParallel(t *testing.T) {
	t.Parallel()
	root, argLog := shardFixture(t, shardFixtureOptions{otherPackage: true})

	if out, err := runMakeFixture(t, root, "test-integration", "-n", "TEST_SHARDS="+shardFileName, "TEST_PARALLEL=3"); err != nil || !strings.Contains(out, "-p 2 ") || strings.Contains(out, "-p 3") {
		t.Fatalf("make -n must print the literal -p 2 and no other: %v\n%s", err, out)
	}
	if out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS="+shardFileName, "TEST_PARALLEL=3"); err != nil {
		t.Fatalf("test-integration: %v\n%s", err, out)
	}
	runs := readArgLog(t, argLog)
	if len(runs) != 3 {
		t.Fatalf("go test runs = %q, want the main run and two shard runs", runs)
	}
	for _, run := range runs {
		if !strings.Contains(run, " -p 2 ") {
			t.Errorf("run %q must take -p 2: the chain holds one of the 3 lanes", run)
		}
	}
	if out, err := runMakeFixture(t, root, "test-integration", "TEST_PARALLEL=3"); err != nil {
		t.Fatalf("test-integration without shards: %v\n%s", err, out)
	} else if got := readArgLog(t, argLog); !strings.Contains(got[len(got)-1], " -p 3 ") {
		t.Errorf("without shards each run keeps -p 3: %q (%s)", got, out)
	}
}

func TestMakeTestIntegration_AStoppedChainLeavesTheRunEventOfTheHungTest(t *testing.T) {
	t.Parallel()
	root, _ := shardFixture(t, shardFixtureOptions{hangingRest: true})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := makeFixtureCommand(t, ctx, root, "test-integration", "TEST_SHARDS="+shardFileName, "TEST_JSON=stream.json")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}
	t.Cleanup(stop)

	hungOut := waitForRunEvent(t, root, "TestZulu", 2*time.Minute)
	stop()

	if hungOut == "" {
		t.Fatal("the run event of the hung test never reached a coverage.run.<n>.out file")
	}
	for _, e := range readStreamEvents(t, hungOut) {
		if e.Test == "TestZulu" && (e.Action == "pass" || e.Action == "fail" || e.Action == "skip") || e.Shard != "rest" {
			t.Errorf("event %+v: the stopped shard holds the run event of the hung test and no result, and each event names shard rest", e)
		}
	}
	n := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(hungOut), "coverage.run."), ".out")
	plan, err := os.ReadFile(filepath.Join(root, "coverage.run.plan"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(plan)), "\n")
	index := map[string]int{"1": 0, "2": 1, "3": 2}[n]
	if index >= len(lines) || !strings.HasPrefix(lines[index], "shard=rest ") {
		t.Errorf("line %s of the plan must start with shard=rest: %q", n, lines)
	}
}

func TestMakeTestIntegration_ABadShardFileStopsTheRunBeforeAnyTest(t *testing.T) {
	t.Parallel()
	root, argLog := shardFixture(t, shardFixtureOptions{})
	writeMakeFixture(t, root, shardFileName, "./internal/probe a ^Test*\n")

	out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS="+shardFileName)

	if err == nil || !strings.Contains(out, shardFileName) || len(readArgLog(t, argLog)) != 0 {
		t.Fatalf("a bad shard file must stop the run before any go test and name the file: err %v, runs %q\n%s", err, readArgLog(t, argLog), out)
	}
	requireNoRunFiles(t, root)
}

func TestMakeTestIntegration_AShardFileThatDoesNotExistStopsTheRun(t *testing.T) {
	t.Parallel()
	root, argLog := shardFixture(t, shardFixtureOptions{})

	out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS=absent-shards")

	if err == nil || !strings.Contains(out, "absent-shards") || len(readArgLog(t, argLog)) != 0 {
		t.Fatalf("a missing shard file must stop the run before any go test and name the file: err %v, runs %q\n%s", err, readArgLog(t, argLog), out)
	}
	requireNoRunFiles(t, root)
}

func TestMakeTestIntegration_OnlyTheShardedPackageSelectedRunsTheChainAlone(t *testing.T) {
	t.Parallel()
	root, argLog := shardFixture(t, shardFixtureOptions{otherPackage: true})
	writeMakeFixture(t, root, "set", "./internal/probe\n")

	out, err := runMakeFixture(t, root, "test-integration", "TEST_SHARDS="+shardFileName, "INTEGRATION_SET=set", "TEST_JSON=stream.json")

	if err != nil {
		t.Fatalf("test-integration: %v\n%s", err, out)
	}
	runs := readArgLog(t, argLog)
	if len(runs) != 2 {
		t.Fatalf("go test runs = %q, want exactly the two shard runs", runs)
	}
	for _, run := range runs {
		if !strings.Contains(run, "-run=") && !strings.Contains(run, "-skip=") {
			t.Errorf("run %q is not a shard run: no main run starts", run)
		}
	}
	for _, e := range readStreamEvents(t, filepath.Join(root, "stream.json")) {
		if e.Package != "" && e.Shard == "" {
			t.Errorf("event %+v has no Shard: every event of the stream belongs to a shard", e)
		}
	}
	requireNoRunFiles(t, root)
}

func TestMakeTestIntegration_NoShardFileRunsThePackageOnce(t *testing.T) {
	t.Parallel()
	root, argLog := shardFixture(t, shardFixtureOptions{})

	if out, err := runMakeFixture(t, root, "test-integration", "TEST_JSON=stream.json"); err != nil {
		t.Fatalf("test-integration: %v\n%s", err, out)
	}

	if runs := readArgLog(t, argLog); len(runs) != 1 || strings.Contains(runs[0], "-run=") || strings.Contains(runs[0], "-skip=") {
		t.Fatalf("go test runs = %q, want one run with no selector", runs)
	}
	for _, e := range readStreamEvents(t, filepath.Join(root, "stream.json")) {
		if e.Shard != "" {
			t.Errorf("event %+v: a package that no shard file lists keeps no Shard field", e)
		}
	}
}

func TestMakeTestIntegration_TheEnvironmentCannotSetTheShardFile(t *testing.T) {
	t.Setenv("TEST_SHARDS", shardFileName)
	root, argLog := shardFixture(t, shardFixtureOptions{})

	if out, err := runMakeFixture(t, root, "test-integration"); err != nil {
		t.Fatalf("test-integration: %v\n%s", err, out)
	}

	if runs := readArgLog(t, argLog); len(runs) != 1 || strings.Contains(runs[0], "-run=") || strings.Contains(runs[0], "-skip=") {
		t.Fatalf("go test runs = %q, want one run: the environment starts no shard run", runs)
	}
}

func TestMakeTestIntegration_TheLaneCountMatchesThePackagesOfTheRealShardFile(t *testing.T) {
	t.Parallel()
	module := filepath.Join(workflowRepoRoot(t), "go")
	shards, err := coversplit.LoadShards(filepath.Join(module, shardFileName))
	if err != nil {
		t.Fatalf("LoadShards: %v", err)
	}
	packages := map[string]bool{}
	for _, s := range shards {
		packages[s.Package] = true
	}
	const parallel = 9
	cmd := exec.Command("make", "--no-print-directory", "-n", "-f", "Makefile", "TEST_SHARDS="+shardFileName, "TEST_PARALLEL=9", "MAKEFLAGS=", "test-integration")
	cmd.Dir = module
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("make -n test-integration: %v\n%s", err, out)
	}

	want := fmt.Sprintf(" -p %d ", parallel-len(packages))
	if !strings.Contains(string(out), want) {
		t.Fatalf("the Makefile lane count must equal the %d packages that coversplit reads from %s: want %q in\n%s", len(packages), shardFileName, want, out)
	}
}
