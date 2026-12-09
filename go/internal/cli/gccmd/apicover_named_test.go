package gccmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/hostsentinel"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

func TestApicover_NamesEveryExport(t *testing.T) {
	t.Run("Deps and Run", func(t *testing.T) {
		deps := testDeps()
		if deps.PrintVerbJSON == nil || deps.RootWarner == nil || deps.Getwd == nil || deps.PlanRunDirGC == nil ||
			deps.WorktreeGCOptions == nil || deps.DevWorktreeGCOptions == nil || deps.LastCycleNumber == nil ||
			deps.PlanStaleLanes == nil || deps.RemoveStaleLane == nil {
			t.Fatalf("a Deps field is nil: %+v", deps)
		}
		var out, errb bytes.Buffer
		if rc := Run([]string{"--only", "nonsense"}, strings.NewReader(""), &out, &errb, deps); rc != exitUsage || !strings.Contains(errb.String(), "unknown --only scope") {
			t.Fatalf("Run with an unknown scope: rc %d stderr %q", rc, errb.String())
		}
		if LeaseFile == "" {
			t.Fatal("LeaseFile is empty")
		}
		var res Result
		if res.Scope != "" || res.DryRun || len(res.LiveRuns) != 0 || len(res.Report) != 0 {
			t.Fatalf("unexpected non-zero Result: %+v", res)
		}
	})
	t.Run("PlanInputs, PlanInputsOf and Block", func(t *testing.T) {
		in := PlanInputsOf(policy.Policy{})
		var p PlanInputs = in
		if !reflect.DeepEqual(p.Policy, Block(policy.Policy{})) || len(p.Channels) == 0 {
			t.Fatalf("PlanInputsOf mismatch: %+v", p)
		}
	})
	t.Run("StaleLane", func(t *testing.T) {
		l := StaleLane{Leaf: "cycle-1", Path: "/w/cycle-1", Branch: "cycle-1", Cycle: 1, Keep: "dirty"}
		if l.Leaf != "cycle-1" || l.Cycle != 1 || l.Keep != "dirty" {
			t.Fatalf("StaleLane lost a field: %+v", l)
		}
	})
	t.Run("Reapers, InjectedReapers and ActiveReapers", func(t *testing.T) {
		prev := InjectedReapers
		t.Cleanup(func() { InjectedReapers = prev })
		InjectedReapers = nil
		if active := ActiveReapers(); active.Sessions == nil || active.Sockets == nil {
			t.Fatalf("the default reapers are unwired: %+v", active)
		}
		InjectedReapers = &Reapers{
			Sessions: func(context.Context) swarm.OrphanReapReport { return swarm.OrphanReapReport{SkippedLive: 7} },
			Sockets:  func(context.Context) swarm.OrphanSocketReport { return swarm.OrphanSocketReport{} },
		}
		if got := ActiveReapers().Sessions(context.Background()).SkippedLive; got != 7 {
			t.Fatalf("ActiveReapers ignored the injected reapers: SkippedLive = %d, want 7", got)
		}
	})
	t.Run("ProcessHost, InjectedProcessHost, Processes and ReapDispatches", func(t *testing.T) {
		prev := InjectedProcessHost
		t.Cleanup(func() { InjectedProcessHost = prev })
		InjectedProcessHost = nil
		if host := Processes(); host.List == nil || host.Signal == nil || host.Sleep == nil || host.Alive == nil {
			t.Fatalf("the default process host is unwired: %+v", host)
		}
		InjectedProcessHost = &ProcessHost{
			List:   func(context.Context) ([]proctree.Process, error) { return nil, nil },
			Signal: func(int, syscall.Signal) error { return errors.New("no process may be signalled") },
			Sleep:  func(time.Duration) {},
			Alive:  func(int) bool { return false },
		}
		rep := ReapDispatches(context.Background(), t.TempDir(), []string{"01R/1/build/p1n1"}, io.Discard)
		if len(rep.Killed) != 0 || len(rep.Terminated) != 0 || len(rep.Errors) != 1 || !strings.Contains(rep.Errors[0], "refuse to reap") {
			t.Fatalf("an empty process table must signal nothing and refuse to reap: %+v", rep)
		}
	})
	t.Run("MidWaveRun, MidWaveOutcome, RunCacheScope, TakeLease, GoCacheDir, Size and SetDiskFreeBytes", func(t *testing.T) {
		restore := SetDiskFreeBytes(func(string) (uint64, error) { return 42, nil })
		restore()
		if got := Size(1_000_000_000); got != "1.00 GB" {
			t.Fatalf("Size = %q", got)
		}
		root := t.TempDir()
		rel, rc := TakeLease(root, 0, io.Discard)
		if rc != exitOK {
			t.Fatalf("TakeLease rc=%d", rc)
		}
		rel()
		var out, errb bytes.Buffer
		_ = RunCacheScope(context.Background(), root, CancelHonoured, &out, &errb, testDeps())
		canceled, cancel := context.WithCancel(context.Background())
		cancel()
		var honoured, ignored Cancellation = CancelHonoured, CancelIgnored
		if ignored.stopped(canceled) || !honoured.stopped(canceled) {
			t.Fatal("CancelHonoured must stop on a canceled context and CancelIgnored must not")
		}
		_, _ = GoCacheDir(context.Background())
		mw := MidWaveRun{
			Root:     root,
			Budget:   time.Second,
			Lease:    TakeLease,
			RunCache: func(context.Context, io.Writer, io.Writer) int { return 0 },
			Free:     func() (uint64, string, error) { return 10, root, nil },
			CacheDir: func(context.Context) (string, error) { return root, nil },
			Measure:  func(context.Context, string) (int64, error) { return 5, nil },
		}
		got := mw.Run(context.Background())
		var check MidWaveOutcome = got
		if check.Err != "" || check.Skipped != "" || check.Freed != 0 || check.After != (hostsentinel.Sample{FreeBytes: 10, Path: root, CacheBytes: 5, CacheRead: true}) {
			t.Fatalf("MidWaveRun outcome = %+v", check)
		}
	})
	t.Run("TrimTestCache", func(t *testing.T) {
		rep := TrimTestCache(t.TempDir(), gc.Policy{}, os.Remove)
		if len(rep.Errors) != 0 {
			t.Fatalf("trimming an empty test cache failed: %v", rep.Errors)
		}
	})
	t.Run("SealLedger and LedgerSealMode", func(t *testing.T) {
		if got := LedgerSealMode("shadow", gc.Policy{}); got != "shadow" {
			t.Fatalf("LedgerSealMode(shadow) = %q, want shadow", got)
		}
		var stderr bytes.Buffer
		SealLedger(t.TempDir(), "enforce", 1, &stderr)
		if stderr.Len() != 0 {
			t.Fatalf("a missing ledger must stay silent, stderr %q", stderr.String())
		}
	})
	t.Run("DevCounts", func(t *testing.T) {
		m := gc.DevManifest{Items: []gc.DevItem{
			{Action: gc.DevActionKeep},
			{Action: gc.DevActionArchive},
			{Failed: true},
			{Skipped: true},
		}}
		if archive, kept, unjudged := DevCounts(m); archive != 1 || kept != 1 || unjudged != 1 {
			t.Fatalf("DevCounts = %d %d %d, want 1 1 1", archive, kept, unjudged)
		}
	})
}

func TestApicoverNamed_PullRequestLookups(t *testing.T) {
	run, _ := ghRunner(ghLookupRows, "", 0, nil)
	opts := BindPullRequestLookups(gc.DevOptions{}, run)
	if opts.OpenPRs == nil || opts.PRHeads == nil || opts.MergedPRs == nil || opts.ClosedPRs == nil {
		t.Fatal("BindPullRequestLookups left a lookup unset")
	}
	if _, err := GhOpenPRUpdates(context.Background(), run, t.TempDir()); err != nil {
		t.Errorf("GhOpenPRUpdates: %v", err)
	}
	if _, err := GhPullRequestHeads(context.Background(), run, t.TempDir()); err != nil {
		t.Errorf("GhPullRequestHeads: %v", err)
	}
	if _, err := GhClosedPullRequestTips(context.Background(), run, t.TempDir()); err != nil {
		t.Errorf("GhClosedPullRequestTips: %v", err)
	}
	if _, err := GhMergedPullRequestTips(context.Background(), run, t.TempDir()); err != nil {
		t.Errorf("GhMergedPullRequestTips: %v", err)
	}
}

func TestDeps_FallbacksWhenNil(t *testing.T) {
	var d Deps
	if cwd, err := d.getwd(); err != nil || cwd == "" {
		t.Fatalf("getwd() = %q, %v", cwd, err)
	}
	var out, errb bytes.Buffer
	if rc := d.printVerbJSON("gc", map[string]any{"ok": true}, &out, &errb); rc != exitOK {
		t.Fatalf("printVerbJSON ok rc = %d, stderr=%q", rc, errb.String())
	}
	errb.Reset()
	if rc := d.printVerbJSON("gc", func() {}, &out, &errb); rc != exitFailed || !strings.Contains(errb.String(), "encode the JSON result") {
		t.Fatalf("printVerbJSON err rc=%d stderr=%q", rc, errb.String())
	}
	errb.Reset()
	d.rootWarner("gc", &errb)("notice")
	if !strings.Contains(errb.String(), "gc: WARN: notice") {
		t.Fatalf("rootWarner stderr = %q", errb.String())
	}
	if _, err := d.planRunDirGC(t.TempDir(), PlanInputs{}, nil); err == nil {
		t.Fatal("planRunDirGC nil dep returned nil")
	}
	if opts := d.worktreeGCOptions("/r", "/e", gc.WorktreesPolicy{}, &errb); opts.ProjectRoot != "/r" || opts.EvolveDir != "/e" {
		t.Fatalf("worktreeGCOptions = %+v", opts)
	}
	if _, err := d.devWorktreeGCOptions("/r", "/e", gc.Policy{}); err == nil {
		t.Fatal("devWorktreeGCOptions nil dep returned nil")
	}
	if _, err := d.lastCycleNumber(context.Background(), nil); err == nil {
		t.Fatal("lastCycleNumber nil dep returned nil")
	}
	if _, err := d.planStaleLanes(context.Background(), "/r", "main", time.Now()); err == nil {
		t.Fatal("planStaleLanes nil dep returned nil")
	}
	if !d.removeStaleLane(context.Background(), "/r", StaleLane{}, &out, &errb) {
		t.Fatal("removeStaleLane nil dep returned false")
	}
	if got := d.absoluteRoot("/r", &errb); got != "/r" {
		t.Fatalf("absoluteRoot = %q, want /r", got)
	}
}
