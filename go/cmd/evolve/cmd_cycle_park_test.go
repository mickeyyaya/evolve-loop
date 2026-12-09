package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/admission"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/fleet"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/inboxbatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindow"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	parkCycle = 41
	parkItem  = "park-item"
	parkFile  = "go/internal/x/x.go"
)

type parkLane struct {
	root      string
	evolveDir string
	runDir    string
	statePath string
	wt        *gittest.Repo
	baseSHA   string
	headSHA   string
}

type parkSender struct {
	mu       sync.Mutex
	pids     []int
	err      error
	onSignal func(pid int)
}

func (s *parkSender) send(pid int) error {
	s.mu.Lock()
	s.pids = append(s.pids, pid)
	s.mu.Unlock()
	if s.onSignal != nil {
		s.onSignal(pid)
	}
	return s.err
}

func (s *parkSender) sent() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.pids)
}

func (s *parkSender) deps() cycleParkDeps {
	return cycleParkDeps{Signal: s.send, Now: time.Now}
}

func seedParkLane(t *testing.T, phase string) parkLane {
	t.Helper()
	root := newLoopStatusRoot(t)
	evolveDir := filepath.Join(root, ".evolve")
	runDir := filepath.Join(evolveDir, "runs", "cycle-"+strconv.Itoa(parkCycle))
	wt := gittest.Fixture(t)
	wt.Write("base", "base")
	wt.Git("add", "base")
	wt.Git("commit", "-q", "-m", "base")
	baseSHA := wt.Git("rev-parse", "HEAD")
	wt.Write("lane", "lane work")
	wt.Git("add", "lane")
	wt.Git("commit", "-q", "-m", "lane work")
	wt.Write("draft.txt", "uncommitted lane work")
	lane := parkLane{root: root, evolveDir: evolveDir, runDir: runDir, statePath: filepath.Join(runDir, core.CycleStateFile),
		wt: wt, baseSHA: baseSHA, headSHA: wt.Git("rev-parse", "HEAD")}
	state := map[string]any{
		"cycle_id": parkCycle, "phase": phase, "active_agent": phase, "active_worktree": wt.Dir, "workspace_path": runDir,
		"worktree_base_sha": baseSHA,
		"checkpoint": map[string]any{
			"enabled": true, "reason": "phase-complete", "resumeFromPhase": "tdd", "worktreePath": wt.Dir, "workspacePath": runDir,
			"completedPhases": []string{"scout", "triage", "tdd"}, "gitHead": baseSHA, "savedAt": time.Now().UTC().Format(time.RFC3339),
			"autoResumeAttempts": 0, "autoResumeMaxAttempts": 3, "scope": []string{parkItem},
		},
	}
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := json.Marshal(core.LaneScope{TodoIDs: []string{parkItem}, GoalHash: "wave-goal"})
	if err != nil {
		t.Fatal(err)
	}
	writeE2File(t, lane.statePath, string(raw))
	writeE2File(t, filepath.Join(runDir, core.LaneScopeFile), string(pin))
	seedPoolInbox(t, evolveDir, nil)
	writeE2File(t, filepath.Join(evolveDir, "inbox", "2026-11-10T00-00-00Z-"+parkItem+".json"), `{"id":"`+parkItem+`","weight":0.1,"files":["`+parkFile+`"]}`)
	claimFor(t, evolveDir, parkCycle, parkItem)
	if err := runlease.Write(runDir, runlease.Lease{RunID: "01PARK", OwnerPID: os.Getpid()}, time.Now()); err != nil {
		t.Fatal(err)
	}
	return lane
}

func (l parkLane) parkWith(deps cycleParkDeps, extra ...string) (rc int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	args := append([]string{"--cycle", strconv.Itoa(parkCycle), "--reason", "operator rebalance", "--project-root", l.root}, extra...)
	rc = runCycleParkWith(args, &out, &errOut, deps)
	return rc, out.String(), errOut.String()
}

func (l parkLane) readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s is not JSON: %v\n%s", path, err, raw)
	}
	return m
}

func (l parkLane) claimedFiles(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(inboxbatch.ProcessingCycleDir(filepath.Join(l.evolveDir, "inbox"), parkCycle))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func (l parkLane) pendingItem() string {
	return filepath.Join(l.evolveDir, "inbox", "2026-11-10T00-00-00Z-"+parkItem+".json")
}

func (l parkLane) hasParkRecord() bool {
	_, err := os.Stat(filepath.Join(l.runDir, "park.json"))
	return err == nil
}

func TestCyclePark_EndsALiveBuildLaneAsParkedAndKeepsWorktreeAndItem(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	var recordAtSignal, leaseLiveAtSignal bool
	sender.onSignal = func(int) {
		recordAtSignal = lane.hasParkRecord()
		_, leaseLiveAtSignal = runlease.LiveOwner(lane.runDir, time.Now())
	}

	rc, stdout, stderr := lane.parkWith(sender.deps(), "--json")

	if rc != cliExitOK {
		t.Fatalf("rc = %d stderr = %s, want 0", rc, stderr)
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("stdout is not one result: %v\n%s", err, stdout)
	}
	if result["cycle"] != float64(parkCycle) || result["phase"] != "build" || result["outcome"] != "PARKED" || result["reason"] != "operator rebalance" {
		t.Errorf("result = %v, want cycle %d parked at phase build with the reason of the operator", result, parkCycle)
	}
	record := lane.readJSON(t, filepath.Join(lane.runDir, "park.json"))
	if record["outcome"] != "PARKED" || record["phase"] != "build" || record["reason"] != "operator rebalance" || record["cycle"] != float64(parkCycle) {
		t.Errorf("park.json = %v, want the PARKED outcome of cycle %d at phase build", record, parkCycle)
	}
	if !slices.Equal(sender.sent(), []int{os.Getpid()}) {
		t.Errorf("signalled pids = %v, want exactly the owner of the run lease, %d", sender.sent(), os.Getpid())
	}
	if !recordAtSignal || leaseLiveAtSignal {
		t.Errorf("at the signal: park record present = %v, lease live = %v, want the record written and the lease released before the signal", recordAtSignal, leaseLiveAtSignal)
	}
	if head := lane.wt.Git("rev-parse", "HEAD"); head != lane.headSHA {
		t.Errorf("worktree head = %s, want %s: the park must keep every commit", head, lane.headSHA)
	}
	if _, err := os.Stat(filepath.Join(lane.wt.Dir, "draft.txt")); err != nil {
		t.Errorf("the uncommitted work of the lane is gone: %v", err)
	}
	if got := lane.claimedFiles(t); len(got) != 0 {
		t.Errorf("processing claims = %v, want the claim of the parked cycle released", got)
	}
	if _, err := os.Stat(lane.pendingItem()); err != nil {
		t.Errorf("the item is not pending in the inbox again: %v", err)
	}
	plan := poolPlanner{cfg: loopConfig{ProjectRoot: lane.root, EvolveDir: lane.evolveDir}, storage: &erroringReadStorage{}, stderr: &bytes.Buffer{}}.plan(2)
	todos, err := plan(context.Background(), 0)
	if err != nil || len(todos) == 0 || todos[0].ID != parkItem {
		t.Errorf("next wave = %+v, %v, want %s offered first", todos, err, parkItem)
	}
}

func TestCyclePark_PrintsOneLineThatNamesTheCyclePhaseAndReasonWithoutJSON(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}

	rc, stdout, stderr := lane.parkWith(sender.deps())

	if rc != cliExitOK {
		t.Fatalf("rc = %d stderr = %q, want 0", rc, stderr)
	}
	for _, want := range []string{"parked cycle 41", "build", "operator rebalance"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want it to name %q", stdout, want)
		}
	}
}

func TestCyclePark_StampsTheRecordWithTheInjectedClock(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	fixed := time.Now().UTC().Truncate(time.Second)
	deps := sender.deps()
	deps.Now = func() time.Time { return fixed }

	if rc, _, stderr := lane.parkWith(deps); rc != cliExitOK {
		t.Fatalf("rc = %d stderr = %s", rc, stderr)
	}

	record := lane.readJSON(t, filepath.Join(lane.runDir, "park.json"))
	if record["parked_at"] != fixed.Format(time.RFC3339) {
		t.Errorf("parked_at = %v, want the injected time %s", record["parked_at"], fixed.Format(time.RFC3339))
	}
}

func TestCyclePark_TheDefaultSignalSenderAndClockAreWired(t *testing.T) {
	t.Parallel()
	deps := defaultCycleParkDeps()

	if deps.Signal == nil || deps.Now == nil {
		t.Fatalf("default deps = %+v, want a signal sender and a clock", deps)
	}
}

func TestCyclePark_RefusesAShipOrLandLaneAndNamesThePhase(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		phase     string
		landStamp bool
		holdsWin  bool
		want      []string
	}{
		{"a lane in the ship phase", "ship", false, false, []string{"ship"}},
		{"a lane in the land step", "ship", true, false, []string{"land", "ship"}},
		{"a lane that holds the ship window", "build", false, true, []string{"ship window", "build"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lane := seedParkLane(t, c.phase)
			sender := &parkSender{}
			if c.landStamp {
				line, err := json.Marshal(signalcenter.Event{Seq: 1, Cycle: parkCycle, Phase: "ship", Code: "SHIP_LAND_STARTED", Origin: "land", Kind: signalcenter.KindShipWarning, Severity: signalcenter.SeverityInfo})
				if err != nil {
					t.Fatal(err)
				}
				writeE2File(t, filepath.Join(lane.runDir, signalcenter.StreamFileName), string(line)+"\n")
			}
			if c.holdsWin {
				held, err := shipwindow.Acquire(context.Background(), lane.evolveDir, shipwindow.Options{OwnerPID: os.Getpid()})
				if err != nil {
					t.Fatalf("acquire the ship window: %v", err)
				}
				t.Cleanup(func() { _ = held.Release() })
			}

			rc, _, stderr := lane.parkWith(sender.deps())

			if rc != cliExitRefused {
				t.Fatalf("rc = %d stderr = %q, want %d", rc, stderr, cliExitRefused)
			}
			for _, want := range c.want {
				if !strings.Contains(stderr, want) {
					t.Errorf("stderr = %q, want it to name %q", stderr, want)
				}
			}
			if lane.hasParkRecord() {
				t.Error("a refused park left park.json")
			}
			if len(sender.sent()) != 0 {
				t.Errorf("a refused park signalled pids %v", sender.sent())
			}
			if got := lane.claimedFiles(t); len(got) != 1 {
				t.Errorf("processing claims = %v, want the claim kept by the refused park", got)
			}
			if _, ok := runlease.LiveOwner(lane.runDir, time.Now()); !ok {
				t.Error("a refused park released the run lease")
			}
		})
	}
}

func TestCyclePark_TheCycleVerbRoutesParkAndRefusesAShipLaneWithoutASignal(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "ship")
	var stdout, stderr bytes.Buffer

	rc := runCycle([]string{"park", "--cycle", strconv.Itoa(parkCycle), "--reason", "r", "--project-root", lane.root}, nil, &stdout, &stderr)

	if rc != cliExitRefused || !strings.Contains(stderr.String(), "ship") || strings.Contains(stderr.String(), "unknown subcommand") {
		t.Errorf("rc = %d stderr = %q, want %d from the routed park verb naming the ship phase", rc, stderr.String(), cliExitRefused)
	}
	if lane.hasParkRecord() {
		t.Error("a refused park left park.json")
	}
	if _, ok := runlease.LiveOwner(lane.runDir, time.Now()); !ok {
		t.Error("a refused park released the run lease")
	}
}

func TestCyclePark_EachUsageErrorHasItsExitCode(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no cycle", []string{"--reason", "r"}, cliExitUsage},
		{"no reason", []string{"--cycle", "41"}, cliExitUsage},
		{"a blank reason", []string{"--cycle", "41", "--reason", "  "}, cliExitUsage},
		{"a negative cycle", []string{"--cycle", "-3", "--reason", "r"}, cliExitUsage},
		{"a stray word", []string{"--cycle", "41", "--reason", "r", "now"}, cliExitUsage},
		{"an unknown flag", []string{"--cycle", "41", "--reason", "r", "--bogus"}, cliExitUsage},
		{"a cycle with no run", []string{"--cycle", "99", "--reason", "r"}, cliExitInput},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			lane := seedParkLane(t, "build")
			var stdout, stderr bytes.Buffer

			rc := runCycle(append([]string{"park", "--project-root", lane.root}, c.args...), nil, &stdout, &stderr)

			if rc != c.want || stderr.Len() == 0 {
				t.Errorf("rc = %d stderr = %q, want %d and a message", rc, stderr.String(), c.want)
			}
			if lane.hasParkRecord() {
				t.Error("a rejected call left park.json")
			}
			if _, ok := runlease.LiveOwner(lane.runDir, time.Now()); !ok {
				t.Error("a rejected call released the run lease")
			}
		})
	}
}

func TestCyclePark_ReleasesTheLeaseAtOnceSoNoLiveRunRemains(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	runsDir := filepath.Join(lane.evolveDir, "runs")
	if live := runlease.LiveRuns(runsDir, time.Now()); len(live) != 1 {
		t.Fatalf("precondition: live runs = %d, want the one live lane", len(live))
	}

	if rc, _, stderr := lane.parkWith(sender.deps()); rc != cliExitOK {
		t.Fatalf("rc = %d stderr = %s", rc, stderr)
	}

	if live := waveLiveRuns(lane.evolveDir, time.Now()); len(live) != 0 {
		t.Errorf("live runs after the park = %+v, want none: the slot of the parked lane is free", live)
	}
}

func TestCyclePark_ThePoolCountsTheSlotFreeAndAdmitsTheWaitingTodoAtOnce(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	graph, err := admission.NewModuleGraph(admission.ModulePath+"/internal/x|\n", 120)
	if err != nil {
		t.Fatal(err)
	}
	phases := orchestrator.NewLanePhases()
	parked := make(chan struct{})
	started := make(chan struct{})
	var mu sync.Mutex
	var order []string
	var launchedBeforePark []string
	var exits []map[string]string
	launch := func(ctx context.Context, spec fleet.CycleSpec) (int, error) {
		todo := spec.Scope[0]
		mu.Lock()
		order = append(order, todo)
		mu.Unlock()
		if todo == parkItem {
			close(started)
			select {
			case <-parked:
				return fleet.ExitDeferred, nil
			case <-ctx.Done():
				return -1, ctx.Err()
			}
		}
		select {
		case <-parked:
		default:
			mu.Lock()
			launchedBeforePark = append(launchedBeforePark, todo)
			mu.Unlock()
		}
		return 0, nil
	}
	publish := func(e signalcenter.Event) {
		if e.Code == orchestrator.CodeLaneExited {
			mu.Lock()
			exits = append(exits, e.Fields)
			mu.Unlock()
		}
	}
	pool := orchestrator.Pool{
		Target: 2, Concurrency: 2, MaxLanes: 8, Stage: orchestrator.StageEnforce, Phases: phases, Launch: launch, Publish: publish,
		Admit: orchestrator.AdmitByCellPhased(admission.Admitter{Graph: graph, Text: func(string) string { return "" }}, phases),
	}
	sender := &parkSender{onSignal: func(int) { close(parked) }}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	results := make(chan []fleet.Result, 1)
	go func() {
		results <- pool.Run(ctx, []fleet.Todo{
			{ID: parkItem, Files: []string{parkFile}},
			{ID: "waiting", Files: []string{"go/internal/x/y.go"}},
		})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("the lane to park never started")
	}

	if rc, _, stderr := lane.parkWith(sender.deps()); rc != cliExitOK {
		cancel()
		t.Fatalf("rc = %d stderr = %s", rc, stderr)
	}

	got := <-results
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got[0].ExitCode != fleet.ExitDeferred || got[1].ExitCode != 0 {
		t.Errorf("results = %+v, want the parked lane deferred and the waiting todo run", got)
	}
	if len(launchedBeforePark) != 0 {
		t.Errorf("todos %v launched while the cell was still held", launchedBeforePark)
	}
	if !slices.Equal(order, []string{parkItem, "waiting"}) {
		t.Errorf("launch order = %v, want the waiting todo launched once the parked lane left its cell", order)
	}
	if len(exits) == 0 || exits[0]["todo"] != parkItem || exits[0]["live"] != "0" {
		t.Errorf("first lane exit = %v, want the parked lane out with the pool at 0 live lanes", exits)
	}
}

func TestCyclePark_ResumeContinuesFromTheSavedPhaseWithNoLostCommits(t *testing.T) {
	t.Parallel()
	lane := seedParkLane(t, "build")
	sender := &parkSender{}
	if rc, _, stderr := lane.parkWith(sender.deps()); rc != cliExitOK {
		t.Fatalf("rc = %d stderr = %s", rc, stderr)
	}

	paused, err := core.PausedLaneScopes(lane.root, lane.evolveDir, core.ResumeOptions{})
	if err != nil || len(paused) != 1 {
		t.Fatalf("paused lanes = %+v, %v, want the parked cycle listed", paused, err)
	}
	if p := paused[0]; p.Cycle != parkCycle || p.Phase != "build" || !slices.Equal(p.Scope, []string{parkItem}) {
		t.Errorf("paused lane = %+v, want cycle %d at phase build with scope [%s]", p, parkCycle, parkItem)
	}
	rp, ok := core.FindLaneResume(lane.root, lane.evolveDir, []string{parkItem}, core.ResumeOptions{})
	if !ok || rp.CycleID != parkCycle || rp.Phase != "build" || rp.WorktreePath != lane.wt.Dir {
		t.Fatalf("lane resume = %+v, %v, want cycle %d at phase build in worktree %s", rp, ok, parkCycle, lane.wt.Dir)
	}
	if rp.GitHead != lane.baseSHA {
		t.Errorf("checkpoint base = %q, want the worktree base %s kept", rp.GitHead, lane.baseSHA)
	}
	if head := lane.wt.Git("rev-parse", "HEAD"); head != lane.headSHA {
		t.Errorf("worktree head = %s, want %s: no commit lost between the park and the resume", head, lane.headSHA)
	}
	if log := lane.wt.Git("log", "--format=%s", lane.baseSHA+"..HEAD"); strings.TrimSpace(log) != "lane work" {
		t.Errorf("lane commits after the base = %q, want the one lane commit", log)
	}
	if status := lane.wt.Git("status", "--porcelain"); !strings.Contains(status, "draft.txt") {
		t.Errorf("worktree status = %q, want the uncommitted draft kept", status)
	}
	var stdout, stderr bytes.Buffer
	rc := runCycle([]string{"resume", "--dry-run", "--json", "--cycle", strconv.Itoa(parkCycle), "--project-root", lane.root}, nil, &stdout, &stderr)
	var resume cycleResumeResult
	if rc != cliExitOK || json.Unmarshal(stdout.Bytes(), &resume) != nil || resume.Cycle != parkCycle || resume.Phase != "build" {
		t.Errorf("cycle resume --dry-run rc = %d stdout = %q stderr = %q, want cycle %d at phase build", rc, stdout.String(), stderr.String(), parkCycle)
	}
}
