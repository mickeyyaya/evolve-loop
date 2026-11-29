package gccmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/bridge"
	"github.com/mickeyyaya/evolve-loop/go/internal/dossier"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
	"github.com/mickeyyaya/evolve-loop/go/internal/proctree"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
)

const gcDispatchGrace = 2 * time.Second

type ProcessHost struct {
	List   proctree.Lister
	Signal proctree.Signaler
	Sleep  func(time.Duration)
	Alive  func(int) bool
}

var InjectedProcessHost *ProcessHost

func Processes() ProcessHost {
	if InjectedProcessHost != nil {
		return *InjectedProcessHost
	}
	return ProcessHost{List: proctree.ExecLister(), Signal: syscall.Kill, Sleep: time.Sleep, Alive: swarm.ExecPidAlive}
}

func (r gcRun) dispatchOptions(host ProcessHost, projectRoot string, tailTTL time.Duration) gc.DispatchProcessOptions {
	return gc.DispatchProcessOptions{ProjectRoot: projectRoot, PidAlive: host.Alive, Now: time.Now(),
		CycleClosed:  func(n int) bool { return dossier.ClosedOut(projectRoot, n) },
		RecordedTree: r.recordedTree(proctree.TreeDir(projectRoot)),
		Killable:     bridge.TagKillable(),
		TailTTL:      tailTTL}
}

func (h ProcessHost) reaper() proctree.Reaper {
	return proctree.Reaper{List: h.List, Signal: h.Signal, Sleep: h.Sleep, Grace: gcDispatchGrace, Self: os.Getpid()}
}

func (r gcRun) processSource(projectRoot string, tempTTLHours int) gc.ProcessSource {
	host := Processes()
	return gc.ProcessSource{
		Reaper:   host.reaper(),
		Dispatch: r.dispatchOptions(host, projectRoot, time.Duration(tempTTLHours)*time.Hour),
	}
}

func ReapDispatches(ctx context.Context, projectRoot string, ids []string, stderr io.Writer) proctree.Report {
	return newGCRun(ctx, false, stderr, stderr, Deps{}).reapDispatches(projectRoot, ids)
}

func (r gcRun) reapDispatches(projectRoot string, ids []string) proctree.Report {
	host := Processes()
	stale := gc.StaleDispatch(r.dispatchOptions(host, projectRoot, 0))
	return host.reaper().Reap(r.ctx, func(p proctree.Process) bool {
		return slices.Contains(ids, p.Env[ipcenv.DispatchIDKey]) && stale(p)
	})
}

func (r gcRun) dispatchProcesses(projectRoot string, tempTTLHours int) bool {
	host := Processes()
	trees := loadDispatchTrees(proctree.TreeDir(projectRoot))
	o := r.dispatchOptions(host, projectRoot, time.Duration(tempTTLHours)*time.Hour)
	o.RecordedTree = trees.recordedTree(r.stderr)
	table, err := host.List(r.ctx)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: dispatch process sweep skipped: %v\n", err)
		return true
	}
	items := gc.PlanDispatchProcesses(table, o)
	r.summary("%d dispatch process(es) would be stopped", "stopping %d dispatch process(es)", len(items))
	verb := "STOP"
	if r.dryRun {
		verb = "WOULD-STOP"
	}
	for _, it := range items {
		fmt.Fprintf(r.stdout, "  %s pid=%d rule=%s comm=%q %s\n", verb, it.Process.Pid, it.Rule, it.Process.Comm, gcProcessDetail(it))
	}
	r.reportUnreaped(table, o)
	failed := false
	if !r.dryRun && len(items) > 0 {
		failed = r.reportDispatchReap(host.reaper().Reap(r.ctx, proctree.AnyOf(gc.StaleDispatch(o), gc.OrphanLogTail(o))))
	}
	return r.treeFiles(host, o, dispatchSnapshot{table: table, planned: plannedProcesses(items), trees: trees}) || failed
}

type dispatchSnapshot struct {
	table   []proctree.Process
	planned []proctree.Process
	trees   *dispatchTreeSnapshot
}

type dispatchTreeSnapshot struct {
	dir    string
	trees  []proctree.TreeRecord
	warns  []error
	err    error
	byID   map[string][]proctree.Identity
	warned map[string]bool
}

func loadDispatchTrees(dir string) *dispatchTreeSnapshot {
	trees, warns, err := proctree.ListTrees(dir)
	byID := make(map[string][]proctree.Identity, len(trees))
	for _, t := range trees {
		byID[t.Dispatch] = t.Members
	}
	return &dispatchTreeSnapshot{
		dir:    dir,
		trees:  trees,
		warns:  warns,
		err:    err,
		byID:   byID,
		warned: make(map[string]bool),
	}
}

func (s *dispatchTreeSnapshot) recordedTree(stderr io.Writer) func(string) []proctree.Identity {
	return func(id string) []proctree.Identity {
		if members, ok := s.byID[id]; ok {
			return members
		}
		if s.err != nil {
			s.warnOnce(stderr, id, s.err)
			return nil
		}
		if w := s.warningFor(id); w != nil {
			s.warnOnce(stderr, id, w)
		}
		return nil
	}
}

func (s *dispatchTreeSnapshot) warnOnce(stderr io.Writer, id string, err error) {
	if s.warned[id] {
		return
	}
	s.warned[id] = true
	fmt.Fprintf(stderr, "evolve gc: WARN: dispatch %q: %v; only the tag proof applies\n", id, err)
}

func (s *dispatchTreeSnapshot) warningFor(id string) error {
	file := proctree.TreeFile(s.dir, id)
	for _, w := range s.warns {
		msg := w.Error()
		if strings.HasPrefix(msg, "read dispatch tree "+file+": ") ||
			strings.HasPrefix(msg, "decode dispatch tree "+file+": ") ||
			strings.HasPrefix(msg, "dispatch tree "+file+" names dispatch ") {
			return w
		}
	}
	return nil
}

func plannedProcesses(items []gc.DispatchProcessItem) []proctree.Process {
	var planned []proctree.Process
	for _, it := range items {
		planned = append(planned, it.Process)
	}
	return planned
}

func (r gcRun) reportUnreaped(table []proctree.Process, o gc.DispatchProcessOptions) {
	for _, it := range gc.UnreapedTagged(table, o) {
		fmt.Fprintf(r.stdout, "  REPORT-ONLY pid=%d rule=%s comm=%q dispatch=%q\n", it.Process.Pid, it.Rule, it.Process.Comm, it.Process.Env[ipcenv.DispatchIDKey])
	}
}

func (r gcRun) treeFiles(host ProcessHost, o gc.DispatchProcessOptions, snap dispatchSnapshot) bool {
	if snap.trees.err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: dispatch tree sweep skipped: %v\n", snap.trees.err)
		return true
	}
	for _, w := range snap.trees.warns {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: %v; the file stays\n", w)
	}
	table, planned := snap.table, snap.planned
	if !r.dryRun {
		var err error
		if table, err = host.List(r.ctx); err != nil {
			fmt.Fprintf(r.stderr, "evolve gc: dispatch tree sweep skipped: %v\n", err)
			return true
		}
		planned = nil
	}
	stale := gc.StaleTreeFiles(snap.trees.trees, table, o, planned)
	if len(stale) == 0 {
		return false
	}
	r.summary("%d stale dispatch tree file(s) would be removed", "removing %d stale dispatch tree file(s)", len(stale))
	return r.removeTrees(stale)
}

func (r gcRun) removeTrees(stale []proctree.TreeRecord) bool {
	verb := "REMOVE-TREE"
	if r.dryRun {
		verb = "WOULD-REMOVE-TREE"
	}
	failed := false
	for _, t := range stale {
		fmt.Fprintf(r.stdout, "  %s %s dispatch=%q rule=%s\n", verb, t.File, t.Dispatch, gc.RuleStaleTree)
		if r.dryRun {
			continue
		}
		if err := r.remove(t.File); err != nil && !errors.Is(err, os.ErrNotExist) {
			fmt.Fprintf(r.stderr, "evolve gc: dispatch tree %s: %v\n", t.File, err)
			failed = true
		}
	}
	return failed
}

func gcProcessDetail(it gc.DispatchProcessItem) string {
	if it.Rule == gc.RuleStaleDispatch {
		return fmt.Sprintf("dispatch=%q", it.Process.Env[ipcenv.DispatchIDKey])
	}
	return fmt.Sprintf("args=%q", it.Process.Args)
}

func (r gcRun) recordedTree(dir string) func(string) []proctree.Identity {
	cache := make(map[string][]proctree.Identity)
	seen := make(map[string]bool)
	return func(id string) []proctree.Identity {
		if seen[id] {
			return cache[id]
		}
		seen[id] = true
		tree, err := proctree.LoadTree(dir, id)
		if err != nil {
			fmt.Fprintf(r.stderr, "evolve gc: WARN: dispatch %q: %v; only the tag proof applies\n", id, err)
		}
		cache[id] = tree
		return tree
	}
}

func (r gcRun) reportDispatchReap(rep proctree.Report) bool {
	fmt.Fprintf(r.stdout, "evolve gc: stopped %d dispatch process(es) (SIGKILL: %d)\n", len(rep.Terminated), len(rep.Killed))
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: dispatch process error: %s\n", e)
	}
	for _, p := range rep.Survivors {
		fmt.Fprintf(r.stderr, "evolve gc: ERROR: pid %d (%s) is alive after SIGKILL\n", p.Pid, p.Comm)
	}
	return len(rep.Errors) > 0 || len(rep.Survivors) > 0
}
