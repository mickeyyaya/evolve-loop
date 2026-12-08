//go:build acs

package cycle2706

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/cli/gccmd"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const (
	pidOrphanInClosedTree  = 910001
	pidOrphanInSubdir      = 910002
	pidOrphanInLiveTree    = 910003
	pidAttachedInClosed    = 910004
	pidOrphanInConsole     = 910005
	pidStaleDispatch       = 910011
	pidLiveDispatch        = 910012
	pidLogTail             = 910013
	pidOperatorShell       = 910014
	deadBridgeTag          = "01R/1835/build/p999n1"
	liveBridgeTag          = "01R/1836/build/p4242n1"
	liveBridgePid          = 4242
	closedCycle            = 901
	liveCycle              = 902
	ruleFinishedOrphan     = "process.finished_cycle_orphan"
	ruleStaleDispatch      = "process.stale-dispatch"
	ruleLogTail            = "process.log-tail"
	actionTerminate        = "terminate"
	processesCheckName     = "processes"
	tailTTL                = 24 * time.Hour
	fixtureAge             = 48 * time.Hour
	attachedParentPid      = 4242
	closedTreeLeaf         = "cycle-cd3ae73e-901"
	liveTreeLeaf           = "cycle-cd3ae73e-902"
	cwdListingRecordFormat = "p%d\nR%d\nfcwd\nn%s\n"
)

var (
	fixtureNow    = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	errSignalDown = errors.New("signal refused")
)

type tree struct {
	root, closed, live string
}

func newTree(t *testing.T) tree {
	t.Helper()
	root := t.TempDir()
	base := filepath.Join(root, ".evolve", "worktrees")
	tr := tree{root: root, closed: filepath.Join(base, closedTreeLeaf), live: filepath.Join(base, liveTreeLeaf)}
	for _, d := range []string{filepath.Join(tr.closed, "go"), tr.live, filepath.Join(root, "console")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(dossier.CyclesDir(root), 0o755); err != nil {
		t.Fatal(err)
	}
	dossierFile := filepath.Join(dossier.CyclesDir(root), fmt.Sprintf("cycle-%d.json", closedCycle))
	if err := os.WriteFile(dossierFile, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	state, err := json.Marshal(map[string]string{"active_worktree": tr.live})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".evolve", "cycle-state.json"), state, 0o644); err != nil {
		t.Fatal(err)
	}
	policy := fmt.Sprintf(`{"gc":{"temp_ttl_hours":%d}}`, int(tailTTL/time.Hour))
	if err := os.WriteFile(filepath.Join(root, ".evolve", "policy.json"), []byte(policy), 0o644); err != nil {
		t.Fatal(err)
	}
	return tr
}

func (tr tree) cwdListing() string {
	records := []struct {
		pid, ppid int
		cwd       string
	}{
		{pidOrphanInClosedTree, 1, tr.closed},
		{pidOrphanInSubdir, 1, filepath.Join(tr.closed, "go")},
		{pidOrphanInLiveTree, 1, tr.live},
		{pidAttachedInClosed, attachedParentPid, tr.closed},
		{pidOrphanInConsole, 1, filepath.Join(tr.root, "console")},
	}
	var b strings.Builder
	for _, r := range records {
		fmt.Fprintf(&b, cwdListingRecordFormat, r.pid, r.ppid, r.cwd)
	}
	return b.String()
}

func (tr tree) worktreeOptions(listing string) gc.WorktreeOptions {
	return gc.WorktreeOptions{
		ProjectRoot:  tr.root,
		EvolveDir:    filepath.Join(tr.root, ".evolve"),
		WorktreeBase: filepath.Dir(tr.closed),
		Exec:         lsofExec(listing),
		PidAlive:     func(int) bool { return false },
	}
}

func (tr tree) dispatchTable() []proctree.Process {
	started := fixtureNow.Add(-fixtureAge)
	tagged := func(tag string) map[string]string {
		return map[string]string{ipcenv.DispatchIDKey: tag, gc.ProjectRootEnvKey: tr.root}
	}
	return []proctree.Process{
		{Pid: pidStaleDispatch, Ppid: 1, Pgid: pidStaleDispatch, Started: started, Comm: "node", Env: tagged(deadBridgeTag)},
		{Pid: pidLiveDispatch, Ppid: 1, Pgid: pidLiveDispatch, Started: started, Comm: "node", Env: tagged(liveBridgeTag)},
		{Pid: pidLogTail, Ppid: 1, Pgid: pidLogTail, Started: started, Comm: "tail",
			Args: []string{"tail", "-f", filepath.Join(tr.root, ".evolve", "runs", "x", "log.txt")}, Env: map[string]string{}},
		{Pid: pidOperatorShell, Ppid: 1, Pgid: pidOperatorShell, Started: started, Comm: "zsh", Env: map[string]string{gc.ProjectRootEnvKey: tr.root}},
	}
}

func (tr tree) dispatchOptions() gc.DispatchProcessOptions {
	return gc.DispatchProcessOptions{
		ProjectRoot:  tr.root,
		PidAlive:     func(pid int) bool { return pid == liveBridgePid },
		CycleClosed:  func(int) bool { return false },
		RecordedTree: func(string) []proctree.Identity { return nil },
		Killable:     proctree.ProgramIn(proctree.Launchers()),
		Now:          fixtureNow,
		TailTTL:      tailTTL,
	}
}

func lsofExec(listing string) sysexec.RunFunc {
	return func(_ context.Context, _, _ string, _, _ []string, _ io.Reader, stdout, _ io.Writer) (int, error) {
		_, err := io.WriteString(stdout, listing)
		return 0, err
	}
}

type sender struct {
	mu        sync.Mutex
	table     []proctree.Process
	refuse    map[int]error
	delivered map[int][]syscall.Signal
}

func newSender(table []proctree.Process) *sender {
	return &sender{table: table, refuse: map[int]error{}, delivered: map[int][]syscall.Signal{}}
}

func (s *sender) signal(pid int, sig syscall.Signal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.refuse[pid]; err != nil {
		return err
	}
	s.delivered[pid] = append(s.delivered[pid], sig)
	return nil
}

func (s *sender) list(context.Context) ([]proctree.Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var alive []proctree.Process
	for _, p := range s.table {
		if len(s.delivered[p.Pid]) == 0 {
			alive = append(alive, p)
		}
	}
	return alive, nil
}

func (s *sender) pids() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	pids := make([]int, 0, len(s.delivered))
	for pid := range s.delivered {
		pids = append(pids, pid)
	}
	slices.Sort(pids)
	return pids
}

func (tr tree) checkContext(s *sender, withOrphans, withDispatch bool) gc.CheckContext {
	listing := ""
	if withOrphans {
		listing = tr.cwdListing()
	}
	list := s.list
	if !withDispatch {
		list = func(context.Context) ([]proctree.Process, error) { return nil, nil }
	}
	return gc.CheckContext{
		ProjectRoot: tr.root,
		EvolveDir:   filepath.Join(tr.root, ".evolve"),
		Worktrees:   tr.worktreeOptions(listing),
		Processes: gc.ProcessSource{
			Reaper: proctree.Reaper{
				List:   list,
				Signal: s.signal,
				Sleep:  func(time.Duration) {},
			},
			Dispatch: tr.dispatchOptions(),
		},
	}
}

func processesCheck(t *testing.T) gc.Check {
	t.Helper()
	checks, err := gc.SelectChecks(processesCheckName)
	if err != nil || len(checks) != 1 || checks[0].Name() != processesCheckName {
		t.Fatalf("RED: the registry has no %q check: checks=%d err=%v", processesCheckName, len(checks), err)
	}
	return checks[0]
}

func itemsByPid(t *testing.T, items []gc.CheckItem) map[int]gc.CheckItem {
	t.Helper()
	byPid := map[int]gc.CheckItem{}
	for _, it := range items {
		var pid int
		if _, err := fmt.Sscanf(it.Subject, "pid %d", &pid); err != nil {
			t.Fatalf("item subject %q does not name a pid: %v", it.Subject, err)
		}
		byPid[pid] = it
	}
	return byPid
}

func TestC2706_001_ProcessesCheckIsInTheDefaultRegistryBesideTheOthers(t *testing.T) {
	processesCheck(t)
	var names []string
	for _, c := range gc.DefaultChecks() {
		names = append(names, c.Name())
	}
	for _, want := range []string{"worktrees", "temp", "branches", "rundirs", processesCheckName} {
		if !slices.Contains(names, want) {
			t.Errorf("DefaultChecks names = %v, missing %q", names, want)
		}
	}
	if len(names) != 5 {
		t.Errorf("DefaultChecks names = %v, want exactly 5 checks", names)
	}
}

func TestC2706_002_ScanNamesEachFinishedCycleOrphanWithPidCwdAndRule(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	items, err := processesCheck(t).Scan(context.Background(), tr.checkContext(s, true, false))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	byPid := itemsByPid(t, items)
	want := map[int]string{pidOrphanInClosedTree: tr.closed, pidOrphanInSubdir: filepath.Join(tr.closed, "go")}
	if len(byPid) != len(want) || len(items) != len(want) {
		t.Fatalf("items = %+v, want exactly the %d orphans of the finished cycle", items, len(want))
	}
	for pid, cwd := range want {
		it := byPid[pid]
		if it.Rule != ruleFinishedOrphan || it.Action != actionTerminate || !strings.Contains(it.Evidence, "cwd="+cwd) {
			t.Errorf("pid %d: item = %+v, want rule %q, action %q and evidence naming cwd=%s", pid, it, ruleFinishedOrphan, actionTerminate, cwd)
		}
	}
	for _, spared := range []int{pidOrphanInLiveTree, pidAttachedInClosed, pidOrphanInConsole} {
		if _, listed := byPid[spared]; listed {
			t.Errorf("pid %d is outside a finished cycle's tree or attached, but Scan lists it", spared)
		}
	}
	if sent := s.pids(); len(sent) != 0 {
		t.Errorf("Scan signalled pids %v, want none", sent)
	}
}

func TestC2706_003_ScanNamesEachDispatchProcessWithItsRule(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	items, err := processesCheck(t).Scan(context.Background(), tr.checkContext(s, false, true))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	byPid := itemsByPid(t, items)
	want := map[int]string{pidStaleDispatch: ruleStaleDispatch, pidLogTail: ruleLogTail}
	if len(byPid) != len(want) || len(items) != len(want) {
		t.Fatalf("items = %+v, want exactly the stale dispatch process and the orphan log tail", items)
	}
	for pid, rule := range want {
		if it := byPid[pid]; it.Rule != rule || it.Action != actionTerminate || it.Evidence == "" {
			t.Errorf("pid %d: item = %+v, want rule %q, action %q and non-empty evidence", pid, it, rule, actionTerminate)
		}
	}
	for _, spared := range []int{pidLiveDispatch, pidOperatorShell} {
		if _, listed := byPid[spared]; listed {
			t.Errorf("pid %d is a live dispatch or an operator shell, but Scan lists it", spared)
		}
	}
	if sent := s.pids(); len(sent) != 0 {
		t.Errorf("Scan signalled pids %v, want none", sent)
	}
}

func TestC2706_004_ApplySignalsOnlyTheScannedProcessesThroughTheInjectedSender(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	cc := tr.checkContext(s, true, true)
	chk := processesCheck(t)
	scanned, err := chk.Scan(context.Background(), cc)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if err := chk.Apply(context.Background(), cc); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	var wantPids []int
	for pid := range itemsByPid(t, scanned) {
		wantPids = append(wantPids, pid)
	}
	slices.Sort(wantPids)
	if got := s.pids(); !slices.Equal(got, wantPids) || len(wantPids) != 4 {
		t.Fatalf("signalled pids = %v, want the four scanned pids %v and no other", got, wantPids)
	}
	for pid, sigs := range s.delivered {
		if !slices.Equal(sigs, []syscall.Signal{syscall.SIGTERM}) {
			t.Errorf("pid %d got %v, want one SIGTERM", pid, sigs)
		}
	}
}

func TestC2706_005_ApplyReportsAFailedSignalAndStillSignalsTheRest(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	s.refuse[pidOrphanInClosedTree] = errSignalDown
	err := processesCheck(t).Apply(context.Background(), tr.checkContext(s, true, false))
	if !errors.Is(err, errSignalDown) {
		t.Fatalf("Apply error = %v, want one that wraps the sender failure", err)
	}
	if got := s.pids(); !slices.Equal(got, []int{pidOrphanInSubdir}) {
		t.Errorf("signalled pids = %v, want only %d: the refused orphan is reported and the next one is still signalled", got, pidOrphanInSubdir)
	}
}

func TestC2706_006_GcCheckCliListsTheProcessesAndSignalsNone(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	prior := gccmd.InjectedProcessHost
	gccmd.InjectedProcessHost = &gccmd.ProcessHost{
		List:   s.list,
		Signal: s.signal,
		Sleep:  func(time.Duration) {},
		Alive:  func(pid int) bool { return pid == liveBridgePid },
	}
	t.Cleanup(func() { gccmd.InjectedProcessHost = prior })
	deps := gccmd.Deps{
		TempRoot: t.TempDir(),
		WorktreeGCOptions: func(_, _ string, pol gc.WorktreesPolicy, log io.Writer) gc.WorktreeOptions {
			opts := tr.worktreeOptions(tr.cwdListing())
			opts.Policy, opts.Log = pol, log
			return opts
		},
	}
	var stdout, stderr strings.Builder
	rc := gccmd.Run([]string{"check", "--only", processesCheckName, "--project-root", tr.root}, nil, &stdout, &stderr, deps)
	if rc != 0 {
		t.Fatalf("evolve gc check --only processes rc=%d stderr=%s", rc, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{
		fmt.Sprintf("pid %d", pidOrphanInClosedTree), "cwd=" + tr.closed, "rule=" + ruleFinishedOrphan,
		fmt.Sprintf("pid %d", pidStaleDispatch), "rule=" + ruleStaleDispatch,
		fmt.Sprintf("pid %d", pidLogTail), "rule=" + ruleLogTail,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report lacks %q:\n%s", want, out)
		}
	}
	if sent := s.pids(); len(sent) != 0 {
		t.Errorf("a check report signalled pids %v, want none", sent)
	}
}

func TestC2706_007_CheckSelectsExactlyWhatTheExistingReapsSelect(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	cc := tr.checkContext(s, true, true)
	items, err := processesCheck(t).Scan(context.Background(), cc)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	byPid := itemsByPid(t, items)

	reaped := map[int]bool{}
	rep := gc.ReapFinishedCycleOrphans(context.Background(), tr.worktreeOptions(tr.cwdListing()), func(pid int) error {
		reaped[pid] = true
		return nil
	})
	if len(rep.Errors) != 0 || len(reaped) != 2 {
		t.Fatalf("legacy orphan reap: reaped=%v errors=%v, want the two orphans of the finished cycle", reaped, rep.Errors)
	}
	for pid := range reaped {
		if byPid[pid].Rule != ruleFinishedOrphan {
			t.Errorf("legacy reap takes pid %d, check lists %+v", pid, byPid[pid])
		}
	}
	planned := gc.PlanDispatchProcesses(s.table, cc.Processes.Dispatch)
	if len(planned) != 2 {
		t.Fatalf("legacy dispatch plan = %+v, want 2 items", planned)
	}
	for _, p := range planned {
		if got := byPid[p.Process.Pid].Rule; got != "process."+p.Rule {
			t.Errorf("pid %d: check rule %q, legacy plan rule %q", p.Process.Pid, got, p.Rule)
		}
	}
	if len(items) != len(reaped)+len(planned) {
		t.Errorf("check lists %d items, the legacy reaps select %d", len(items), len(reaped)+len(planned))
	}
	if gc.RuleStaleDispatch != "stale-dispatch" || gc.RuleLogTail != "log-tail" {
		t.Errorf("rule names changed: %q, %q", gc.RuleStaleDispatch, gc.RuleLogTail)
	}
}

func TestC2706_008_ApplyWithoutAnInjectedSenderRefusesInsteadOfSignalling(t *testing.T) {
	tr := newTree(t)
	s := newSender(tr.dispatchTable())
	cc := tr.checkContext(s, true, true)
	cc.Processes = gc.ProcessSource{Dispatch: tr.dispatchOptions()}
	err := processesCheck(t).Apply(context.Background(), cc)
	if !errors.Is(err, gc.ErrProcessSenderMissing) {
		t.Fatalf("Apply error = %v, want the missing-sender refusal", err)
	}
	if sent := s.pids(); len(sent) != 0 {
		t.Errorf("signalled pids %v with no sender injected", sent)
	}
}
