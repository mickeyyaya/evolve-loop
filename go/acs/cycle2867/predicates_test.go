//go:build acs

package cycle2867

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	parkedCycle = 41
	parkedItem  = "park-item"
	itemFile    = "2026-11-10T00-00-00Z-park-item.json"
	exitRefused = 3
	exitUsage   = 10
	exitInput   = 11
)

var (
	builtBinary string
	buildOnce   sync.Once
	buildErr    string
	binaryDir   string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if binaryDir != "" {
		os.RemoveAll(binaryDir)
	}
	os.Exit(code)
}

func evolveBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "cycle2867-evolve-")
		if err != nil {
			buildErr = err.Error()
			return
		}
		binaryDir = dir
		out := filepath.Join(dir, "evolve")
		moduleDir, err := acsassert.ModuleDir(".")
		if err != nil {
			buildErr = err.Error()
			return
		}
		stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", moduleDir, "build", "-o", out, "./cmd/evolve")
		if code != 0 || err != nil {
			buildErr = "go build ./cmd/evolve exited " + strconv.Itoa(code) + ": " + stdout + stderr
			return
		}
		builtBinary = out
	})
	if buildErr != "" {
		t.Fatalf("cannot build the evolve binary: %s", buildErr)
	}
	return builtBinary
}

func runEvolve(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	stdout, stderr, code, err := acsassert.SubprocessOutput(evolveBinary(t), args...)
	if code == -1 {
		t.Fatalf("evolve %s did not launch: %v", strings.Join(args, " "), err)
	}
	return stdout, stderr, code
}

type lane struct {
	root      string
	evolveDir string
	runDir    string
	statePath string
	wt        *gittest.Repo
	baseSHA   string
	headSHA   string
	ownerPID  int
	ownerDone chan struct{}
	ownerTerm string
}

func startOwner(t *testing.T) (pid int, done chan struct{}, termMarker string) {
	t.Helper()
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "pid")
	termMarker = filepath.Join(dir, "terminated")
	script := `sleep 40 >/dev/null 2>&1 & child=$!; trap 'echo term > "$2"; kill $child; exit 0' TERM; echo $$ > "$1"; wait $child`
	done = make(chan struct{})
	go func() {
		defer close(done)
		acsassert.SubprocessOutput("sh", "-c", script, "sh", pidFile, termMarker)
	}()
	for !acsassert.PathExists(pidFile) {
		select {
		case <-done:
			t.Fatal("the lane owner stand-in ended before it announced its pid")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err = strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("the lane owner stand-in wrote pid %q: %v", raw, err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		<-done
	})
	return pid, done, termMarker
}

func seedLane(t *testing.T, phase string) lane {
	t.Helper()
	evolveBinary(t)
	root := t.TempDir()
	evolveDir := filepath.Join(root, ".evolve")
	runDir := filepath.Join(evolveDir, "runs", "cycle-"+strconv.Itoa(parkedCycle))
	wt := gittest.Fixture(t)
	wt.Write("base", "base")
	wt.Git("add", "base")
	wt.Git("commit", "-q", "-m", "base")
	baseSHA := wt.Git("rev-parse", "HEAD")
	wt.Write("lane", "lane work")
	wt.Git("add", "lane")
	wt.Git("commit", "-q", "-m", "lane work")
	wt.Write("draft.txt", "uncommitted lane work")
	pid, done, term := startOwner(t)
	l := lane{root: root, evolveDir: evolveDir, runDir: runDir, statePath: filepath.Join(runDir, "cycle-state.json"),
		wt: wt, baseSHA: baseSHA, headSHA: wt.Git("rev-parse", "HEAD"), ownerPID: pid, ownerDone: done, ownerTerm: term}
	state, err := json.Marshal(map[string]any{
		"cycle_id": parkedCycle, "phase": phase, "active_agent": phase, "active_worktree": wt.Dir, "workspace_path": runDir,
		"worktree_base_sha": baseSHA,
		"checkpoint": map[string]any{
			"enabled": true, "reason": "phase-complete", "resumeFromPhase": "tdd", "worktreePath": wt.Dir, "workspacePath": runDir,
			"completedPhases": []string{"scout", "triage", "tdd"}, "gitHead": baseSHA, "savedAt": time.Now().UTC().Format(time.RFC3339),
			"autoResumeAttempts": 0, "autoResumeMaxAttempts": 3, "scope": []string{parkedItem},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pin, err := json.Marshal(map[string]any{"todo_ids": []string{parkedItem}, "goal_hash": "wave-goal"})
	if err != nil {
		t.Fatal(err)
	}
	seeds := []struct{ path, body string }{
		{l.statePath, string(state)},
		{filepath.Join(runDir, "lane-scope.json"), string(pin)},
		{filepath.Join(inboxbatch.ProcessingCycleDir(filepath.Join(evolveDir, "inbox"), parkedCycle), itemFile),
			`{"id":"` + parkedItem + `","weight":0.1,"files":["go/internal/x/x.go"]}`},
	}
	for _, seed := range seeds {
		if err := os.MkdirAll(filepath.Dir(seed.path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(seed.path, []byte(seed.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := runlease.Write(runDir, runlease.Lease{RunID: "01ACS", OwnerPID: pid}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return l
}

func (l lane) park(t *testing.T, extra ...string) (stdout, stderr string, code int) {
	t.Helper()
	args := append([]string{"cycle", "park", "--cycle", strconv.Itoa(parkedCycle), "--reason", "operator rebalance", "--project-root", l.root}, extra...)
	return runEvolve(t, args...)
}

func (l lane) pendingItem() string {
	return filepath.Join(l.evolveDir, "inbox", itemFile)
}

func (l lane) claimed(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(inboxbatch.ProcessingCycleDir(filepath.Join(l.evolveDir, "inbox"), parkedCycle))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (l lane) ownerSignalled() bool {
	return acsassert.PathExists(l.ownerTerm)
}

func TestC2867_001_ParkEndsALiveBuildLaneAsParkedAndKeepsWorktreeAndItem(t *testing.T) {
	l := seedLane(t, "build")

	stdout, stderr, code := l.park(t, "--json")

	if code != 0 || strings.Contains(stderr, "unknown subcommand") {
		t.Fatalf("evolve cycle park exited %d with %q, want 0 from a routed verb", code, stderr)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not one JSON result: %v\n%s", err, stdout)
	}
	if result["outcome"] != "PARKED" || result["phase"] != "build" || result["cycle"] != float64(parkedCycle) || result["reason"] != "operator rebalance" {
		t.Errorf("result = %v, want cycle %d PARKED at build with the operator reason", result, parkedCycle)
	}
	rawRecord, err := os.ReadFile(filepath.Join(l.runDir, "park.json"))
	if err != nil {
		t.Fatalf("read park.json: %v", err)
	}
	var record map[string]any
	if err := json.Unmarshal(rawRecord, &record); err != nil {
		t.Fatalf("park.json is not JSON: %v\n%s", err, rawRecord)
	}
	if record["outcome"] != "PARKED" || record["phase"] != "build" {
		t.Errorf("park.json = %v, want the PARKED outcome at build", record)
	}
	<-l.ownerDone
	if !acsassert.PathExists(l.ownerTerm) {
		t.Error("the lane owner never received SIGTERM from the verb")
	}
	if head := l.wt.Git("rev-parse", "HEAD"); head != l.headSHA {
		t.Errorf("worktree head = %s, want %s: the park keeps every commit", head, l.headSHA)
	}
	if !acsassert.PathExists(filepath.Join(l.wt.Dir, "draft.txt")) {
		t.Error("the uncommitted work of the lane is gone")
	}
	if got := l.claimed(t); len(got) != 0 {
		t.Errorf("processing claims = %v, want the claim released", got)
	}
	if !acsassert.PathExists(l.pendingItem()) {
		t.Error("the item is not pending in the inbox for the next wave")
	}
}

func TestC2867_002_ParkRefusesAShipLaneAndALandStepAndNamesThePhase(t *testing.T) {
	cases := []struct {
		name      string
		landStamp bool
		want      []string
	}{
		{"a lane in the ship phase", false, []string{"ship"}},
		{"a lane in the land step", true, []string{"land", "ship"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := seedLane(t, "ship")
			if c.landStamp {
				line, err := json.Marshal(signalcenter.Event{Seq: 1, Cycle: parkedCycle, Phase: "ship", Code: "SHIP_LAND_STARTED", Origin: "land", Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(l.runDir, signalcenter.StreamFileName), append(line, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			leaseBefore, err := os.ReadFile(runlease.PathIn(l.runDir))
			if err != nil {
				t.Fatal(err)
			}

			_, stderr, code := l.park(t)

			if code != exitRefused || strings.Contains(stderr, "unknown subcommand") {
				t.Fatalf("evolve cycle park exited %d with %q, want %d", code, stderr, exitRefused)
			}
			for _, want := range c.want {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want it to name %q", stderr, want)
				}
			}
			if acsassert.PathExists(filepath.Join(l.runDir, "park.json")) {
				t.Error("a refused park left park.json")
			}
			if l.ownerSignalled() {
				t.Error("a refused park signalled the lane owner")
			}
			if leaseAfter, err := os.ReadFile(runlease.PathIn(l.runDir)); err != nil || string(leaseAfter) != string(leaseBefore) {
				t.Errorf("the run lease changed after a refused park: %v", err)
			}
			if got := l.claimed(t); len(got) != 1 {
				t.Errorf("processing claims = %v, want the claim kept by the refused park", got)
			}
		})
	}
}

func TestC2867_003_ParkReleasesTheLeaseAtOnceSoThePoolSlotIsFree(t *testing.T) {
	l := seedLane(t, "build")
	runsDir := filepath.Join(l.evolveDir, "runs")
	if live := runlease.LiveRuns(runsDir, time.Now()); len(live) != 1 {
		t.Fatalf("precondition: live runs = %d, want the one live lane", len(live))
	}

	_, stderr, code := l.park(t)

	if code != 0 {
		t.Fatalf("evolve cycle park exited %d with %q, want 0", code, stderr)
	}
	if live := runlease.LiveRuns(runsDir, time.Now()); len(live) != 0 {
		t.Errorf("live runs after the park = %+v, want none: the slot of the parked lane is free", live)
	}
	if acsassert.PathExists(runlease.PathIn(l.runDir)) {
		t.Error("the run lease file is still there after the park")
	}
	_, stderr, code = l.park(t)
	if code != exitRefused || !strings.Contains(stderr, "no live lane") {
		t.Errorf("a second park exited %d with %q, want %d naming that no live lane remains", code, stderr, exitRefused)
	}
}

func TestC2867_004_ResumeOfAParkedCycleContinuesFromItsSavedPhaseWithNoLostCommits(t *testing.T) {
	l := seedLane(t, "build")
	if _, stderr, code := l.park(t); code != 0 {
		t.Fatalf("evolve cycle park exited %d with %q, want 0", code, stderr)
	}

	rawState, err := os.ReadFile(l.statePath)
	if err != nil {
		t.Fatalf("read cycle-state.json: %v", err)
	}
	var state map[string]any
	if err := json.Unmarshal(rawState, &state); err != nil {
		t.Fatalf("cycle-state.json is not JSON: %v\n%s", err, rawState)
	}
	checkpoint, _ := state["checkpoint"].(map[string]any)
	if checkpoint["enabled"] != true || checkpoint["resumeFromPhase"] != "build" || checkpoint["gitHead"] != l.baseSHA {
		t.Errorf("checkpoint = %v, want it enabled to resume at build with the base %s", checkpoint, l.baseSHA)
	}
	if head := l.wt.Git("rev-parse", "HEAD"); head != l.headSHA {
		t.Errorf("worktree head = %s, want %s: no commit lost between the park and the resume", head, l.headSHA)
	}
	if log := l.wt.Git("log", "--format=%s", l.baseSHA+"..HEAD"); strings.TrimSpace(log) != "lane work" {
		t.Errorf("lane commits after the base = %q, want the one lane commit", log)
	}
	if status := l.wt.Git("status", "--porcelain"); !strings.Contains(status, "draft.txt") {
		t.Errorf("worktree status = %q, want the uncommitted draft kept", status)
	}
	stdout, stderr, code := runEvolve(t, "cycle", "resume", "--dry-run", "--json", "--cycle", strconv.Itoa(parkedCycle), "--project-root", l.root)
	var envelope struct {
		Data struct {
			Cycle int    `json:"cycle"`
			Phase string `json:"phase"`
		} `json:"data"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &envelope) != nil || envelope.Data.Cycle != parkedCycle || envelope.Data.Phase != "build" {
		t.Errorf("evolve cycle resume --dry-run exited %d with stdout %q stderr %q, want cycle %d at phase build", code, stdout, stderr, parkedCycle)
	}
}

func TestC2867_007_AParkThatFailsAfterTheRecordLeavesNoRecordAndNeverSignalsTheOwner(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a root user can write a directory with no mode bits")
	}
	l := seedLane(t, "build")
	processingDir := filepath.Dir(inboxbatch.ProcessingCycleDir(filepath.Join(l.evolveDir, "inbox"), parkedCycle))
	if err := os.Chmod(processingDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(processingDir, 0o755) })

	_, stderr, code := l.park(t)

	if code == 0 || strings.Contains(stderr, "unknown subcommand") {
		t.Fatalf("evolve cycle park exited %d with %q, want a non-zero exit from a routed verb that could not release the claim", code, stderr)
	}
	if acsassert.PathExists(filepath.Join(l.runDir, "park.json")) {
		t.Error("a failed park left park.json: a later failing exit of the still-live lane would be reported as deferred")
	}
	if l.ownerSignalled() {
		t.Error("a failed park signalled the lane owner")
	}
	if _, ok := runlease.LiveOwner(l.runDir, time.Now()); !ok {
		t.Error("a failed park released the run lease of a lane that was never told to stop")
	}
}

func TestC2867_005_ParkRejectsMissingAndMalformedArguments(t *testing.T) {
	l := seedLane(t, "build")
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"--reason", "r"}, exitUsage},
		{[]string{"--cycle", strconv.Itoa(parkedCycle)}, exitUsage},
		{[]string{"--cycle", "-2", "--reason", "r"}, exitUsage},
		{[]string{"--cycle", strconv.Itoa(parkedCycle), "--reason", "r", "now"}, exitUsage},
		{[]string{"--cycle", "99", "--reason", "r"}, exitInput},
	}
	for _, c := range cases {
		_, stderr, code := runEvolve(t, append([]string{"cycle", "park", "--project-root", l.root}, c.args...)...)
		if code != c.want || strings.Contains(stderr, "unknown subcommand") {
			t.Errorf("evolve cycle park %v exited %d with %q, want %d from a routed verb", c.args, code, stderr, c.want)
		}
	}
	if acsassert.PathExists(filepath.Join(l.runDir, "park.json")) {
		t.Error("a rejected call left park.json")
	}
	if l.ownerSignalled() {
		t.Error("a rejected call signalled the lane owner")
	}
	if _, ok := runlease.LiveOwner(l.runDir, time.Now()); !ok {
		t.Error("a rejected call released the run lease")
	}
}

func TestC2867_006_TheParkTestsRunInParallelBecauseTheSignalSenderIsInjected(t *testing.T) {
	moduleDir, err := acsassert.ModuleDir(".")
	if err != nil {
		t.Fatal(err)
	}
	stdout, stderr, code, err := acsassert.SubprocessOutput("go", "-C", moduleDir, "test", "-count=1", "-v",
		"-run", "^TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial$", "./cmd/evolve")
	if code != 0 || err != nil || !strings.Contains(stdout, "--- PASS: TestParallelDefault_EveryTopLevelTestIsParallelOrListedSerial ") {
		t.Errorf("the parallel-default gate exited %d (err=%v)\n%s", code, err, acsassert.OutputTail(stdout+stderr, 40))
	}
}
