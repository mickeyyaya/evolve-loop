package gccmd

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/diskfloor"
	"github.com/mickeyyaya/evolve-loop/go/internal/gc"
	"github.com/mickeyyaya/evolve-loop/go/internal/looppreflight"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/runlease"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/swarm"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

func Run(args []string, _ io.Reader, stdout, stderr io.Writer, deps Deps) int {
	if len(args) > 0 && args[0] == "check" {
		return runGCCheck(args[1:], stdout, stderr, deps)
	}
	if len(args) > 0 && args[0] == "review" {
		return runGCReview(args[1:], stdout, stderr, deps)
	}
	fs := flag.NewFlagSet("evolve gc", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "preview only: list what WOULD be released (orphan tmux sessions and sockets, finished-cycle orphan processes, stale dispatch processes and orphan log tails, worktrees and branches, run dirs, logs of the log catalog, go build cache entries, empty claim dirs of stale cycles), mutating nothing")
	projectRoot := fs.String("project-root", "", "repository root `dir` the workspace (worktree/branch) sweep is aimed at; required: a non-dry run without it is refused, while --dry-run alone falls back to the current directory.\n\tNOTE the deliberate asymmetry: an explicit 'evolve gc' APPLIES the workspace sweep (an operator run is enforce),\n\twhile the in-loop hook's default mode stays 'shadow' (plan + publish only) — policy.json owns the loop's mode,\n\tthe operator owns their own invocation. Use --dry-run to preview.")
	only := fs.String("only", "", "run one `scope` and no other sweep. The scopes are cache and salvage. cache is the go build cache trim and the pipeline temp sweep. It touches no worktree, branch, session or process, so it is safe while lanes run. When gc.cache_trim_free_gb is set, it trims only while disk free is under that value. salvage re-packs each full-history refs.bundle of .evolve/operator-salvage against origin/main with the same heads, and removes a bundle that origin/main already holds. It spares a live or held cycle, keeps each bundle that does not verify, and writes one row per action to .evolve/archive/salvage-repack.jsonl. Run it with --dry-run first")
	asJSON := fs.Bool("json", false, "print the result as JSON: the scope and the report lines")
	leaseWait := fs.Duration("lease-wait", 0, "wait up to this long for the gc lease that another gc holds; 0 refuses at once (exit 3)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if _, known := gcScopes[*only]; *only != "" && !known {
		fmt.Fprintf(stderr, "evolve gc: unknown --only scope %q (valid: %s)\n", *only, gcScopeNames())
		return exitUsage
	}
	root, code, ok := resolveGCProjectRoot(*projectRoot, *dryRun, stderr, deps)
	if !ok {
		return code
	}
	plan := gcPlan{root: root, only: *only, dryRun: *dryRun, asJSON: *asJSON, liveRuns: liveRunDirs(root, stderr), deps: deps}
	if *dryRun {
		return plan.run(stdout, stderr)
	}
	release, rc := TakeLease(root, *leaseWait, stderr)
	if rc != exitOK {
		return rc
	}
	defer release()
	return plan.run(stdout, stderr)
}

func RunCacheScope(ctx context.Context, root string, cancellation Cancellation, stdout, stderr io.Writer, deps Deps) int {
	r := newGCRun(ctx, false, stdout, stderr, deps)
	r.cancellation = cancellation
	return r.cacheScope(root)
}

type Cancellation int

const (
	CancelIgnored Cancellation = iota
	CancelHonoured
)

func (c Cancellation) parent(ctx context.Context) context.Context {
	if c == CancelHonoured {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

func (c Cancellation) stopped(ctx context.Context) bool {
	return c == CancelHonoured && ctx.Err() != nil
}

type gcPlan struct {
	root, only     string
	liveRuns       []string
	dryRun, asJSON bool
	deps           Deps
}

func (p gcPlan) sweeper(stdout, stderr io.Writer) gcRun {
	r := newGCRun(context.Background(), p.dryRun, stdout, stderr, p.deps)
	r.liveRuns = p.liveRuns
	return r
}

func (p gcPlan) run(stdout, stderr io.Writer) int {
	if !p.asJSON {
		return p.sweeper(stdout, stderr).sweep(p.root, p.only)
	}
	var report strings.Builder
	rc := p.sweeper(&report, stderr).sweep(p.root, p.only)
	result := Result{DryRun: p.dryRun, Scope: cmp.Or(p.only, "all"), LiveRuns: p.liveRuns, Report: strings.FieldsFunc(report.String(), func(r rune) bool { return r == '\n' })}
	return max(p.deps.printVerbJSON("gc", result, stdout, stderr), rc)
}

func TakeLease(root string, wait time.Duration, stderr io.Writer) (func(), int) {
	deadline, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	path := filepath.Join(paths.EvolveDirOf(root), LeaseFile)
	release, err := verifylock.AcquireAt(deadline, path, nil)
	if err != nil {
		fmt.Fprintf(stderr, "evolve gc: refused — another gc holds the gc lease (%s): %v\n", path, err)
		return nil, exitRefused
	}
	return release, exitOK
}

func liveRunDirs(root string, stderr io.Writer) []string {
	live := runlease.LiveRuns(filepath.Join(paths.EvolveDirOf(root), "runs"), time.Now())
	if len(live) == 0 {
		return nil
	}
	dirs := make([]string, 0, len(live))
	for _, r := range live {
		dirs = append(dirs, filepath.Base(r.Dir))
	}
	fmt.Fprintf(stderr, "evolve gc: %d run(s) hold a live lease (%s), so the sweeps that stop processes (sessions, sockets, cycle and dispatch processes) wait for a wave boundary\n", len(live), strings.Join(dirs, ", "))
	return dirs
}

type Result struct {
	DryRun   bool     `json:"dry_run"`
	Scope    string   `json:"scope"`
	LiveRuns []string `json:"live_runs,omitempty"`
	Report   []string `json:"report"`
}

const LeaseFile = "gc.lock"

func (r gcRun) sweep(root, only string) int {
	if scope, ok := gcScopes[only]; ok {
		return scope(r, root)
	}
	failed := false
	if len(r.liveRuns) == 0 {
		failed = r.step(gcRun.sessions)
		failed = r.step(gcRun.sockets) || failed
	}
	failed = r.project(root) != 0 || failed
	if failed {
		return 1
	}
	return 0
}

type Reapers struct {
	Sessions func(context.Context) swarm.OrphanReapReport
	Sockets  func(context.Context) swarm.OrphanSocketReport
}

var InjectedReapers *Reapers

func ActiveReapers() Reapers {
	if InjectedReapers != nil {
		return *InjectedReapers
	}
	return Reapers{Sessions: swarm.ExecReapOrphans, Sockets: swarm.ExecReapOrphanSockets}
}

type gcRun struct {
	ctx            context.Context
	dryRun         bool
	stdout, stderr io.Writer
	deps           Deps
	reapers        Reapers
	listSockets    swarm.SocketLister
	kill           func(pid int) error
	remove         func(string) error
	removeAll      func(string) error
	abs            func(string) (string, error)
	exec           sysexec.RunFunc
	projectRoot    string
	tempRoot       string
	liveRuns       []string
	cancellation   Cancellation
}

func newGCRun(ctx context.Context, dryRun bool, stdout, stderr io.Writer, deps Deps) gcRun {
	r := gcRun{ctx: ctx, dryRun: dryRun, stdout: stdout, stderr: stderr, deps: deps, tempRoot: deps.TempRoot,
		reapers: ActiveReapers(), listSockets: swarm.ExecListBridgeSockets,
		kill:   func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) },
		remove: os.Remove, removeAll: os.RemoveAll, abs: filepath.Abs, exec: deps.exec()}
	if dryRun {
		noop := func(string) error { return nil }
		r.kill, r.remove, r.removeAll = func(int) error { return nil }, noop, noop
	}
	return r
}

func (r gcRun) step(run func(gcRun) bool) bool {
	ctx, cancel := context.WithTimeout(r.cancellation.parent(r.ctx), orphanGCTimeout)
	defer cancel()
	r.ctx = ctx
	return run(r)
}

func (r gcRun) summary(preview, applied string, args ...any) {
	if r.dryRun {
		fmt.Fprintf(r.stdout, "evolve gc --dry-run: "+preview+"\n", args...)
		return
	}
	fmt.Fprintf(r.stdout, "evolve gc: "+applied+"\n", args...)
}

func (r gcRun) sessions() bool {
	var rep swarm.OrphanReapReport
	if r.dryRun {
		noop := func(_ context.Context, _ string) error { return nil }
		rep = swarm.ReapOrphanSessions(r.ctx, swarm.ExecListBridgeSessions, swarm.ExecPidAlive, noop)
	} else {
		rep = r.reapers.Sessions(r.ctx)
	}
	r.summary("%d orphan session(s) would be reaped", "reaped %d orphan session(s)", len(rep.Killed))
	verb := "reaped"
	if r.dryRun {
		verb = "WOULD-REAP"
	}
	for _, s := range rep.Killed {
		fmt.Fprintf(r.stdout, "  %s %s\n", verb, s)
	}
	fmt.Fprintf(r.stdout, "skipped: live=%d foreign=%d no-pid=%d; errors=%d\n",
		rep.SkippedLive, rep.SkippedForeign, rep.SkippedUnparseable, len(rep.Errors))
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: error: %s\n", e)
	}
	return len(rep.Errors) > 0
}

func (r gcRun) sockets() bool {
	var srep swarm.OrphanSocketReport
	if r.dryRun {
		noopKill := func(_ context.Context, _ string) error { return nil }
		srep = swarm.ReapOrphanSockets(r.ctx, r.listSockets, swarm.ExecPidAlive, noopKill)
	} else {
		srep = r.reapers.Sockets(r.ctx)
	}
	r.summary("%d dead per-run socket(s) would be reaped", "reaped %d dead per-run socket(s)", len(srep.Killed))
	for _, s := range srep.Killed {
		fmt.Fprintf(r.stdout, "  socket %s\n", s)
	}
	for _, e := range srep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: socket error: %s\n", e)
	}
	return len(srep.Errors) > 0
}

func (r gcRun) project(projectRoot string) int {
	projectRoot, code, ok := resolveGCProjectRoot(projectRoot, r.dryRun, r.stderr, r.deps)
	if !ok {
		return code
	}
	projectRoot, pol, loaded, ok := r.loadFullPolicy(projectRoot)
	if !ok {
		return 1
	}
	r.projectRoot = projectRoot
	pol.PrintEventsDiagnostics(r.stderr)
	gcPol := Block(pol)
	evolveDir := filepath.Join(projectRoot, ".evolve")
	opts := r.deps.worktreeGCOptions(projectRoot, evolveDir, gcPol.Worktrees, r.stdout)
	r.diskSignals(projectRoot, pol)
	before, freeErr := looppreflight.DiskFreeBytes(projectRoot)
	ageOf := continuationAge{maxAge: pol.ContinuationConfig().MaxAgeCycles, loaded: loaded}
	steps := []func(gcRun) bool{
		func(s gcRun) bool { return s.agedContinuations(projectRoot, ageOf, opts.WorktreeBase) },
		func(s gcRun) bool { return s.worktrees(opts) },
		func(s gcRun) bool { return s.devWorktrees(projectRoot, evolveDir, gcPol) },
		func(s gcRun) bool { return s.runDirs(evolveDir, PlanInputsOf(pol)) },
		func(s gcRun) bool { return s.goCache(gcPol) },
		func(s gcRun) bool { return s.pipelineTemp(gcPol.PipelineTempHours()) },
		func(s gcRun) bool { return s.seatSessions(gcPol, opts.WorktreeBase) },
		func(s gcRun) bool { return s.seatDirectory(gcPol, opts.WorktreeBase) },
		func(s gcRun) bool { return s.testCache(evolveDir, gcPol) },
		func(s gcRun) bool { return s.claimDirs(projectRoot) },
	}
	if len(r.liveRuns) == 0 {
		steps = append([]func(gcRun) bool{
			func(s gcRun) bool { return s.cycleProcesses(opts) },
			func(s gcRun) bool { return s.dispatchProcesses(projectRoot, gcPol.TempTTLHours) },
			func(s gcRun) bool { return s.seatPipeReaders(projectRoot) },
		}, steps...)
	}
	failed := false
	for _, run := range steps {
		failed = r.step(run) || failed
	}
	failed = r.remoteSweep(projectRoot, evolveDir, gcPol) || failed
	if !r.dryRun && freeErr == nil {
		r.reportDiskFree(projectRoot, before)
	}
	if failed {
		return 1
	}
	return 0
}

func (r gcRun) loadPolicy(projectRoot string) (string, policy.Policy, bool) {
	projectRoot, pol, _, ok := r.loadFullPolicy(projectRoot)
	return projectRoot, pol, ok
}

func (r gcRun) loadFullPolicy(projectRoot string) (string, policy.Policy, bool, bool) {
	projectRoot, err := r.abs(projectRoot)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: resolve --project-root: %v\n", err)
		return "", policy.Policy{}, false, false
	}
	pol, err := policy.Load(filepath.Join(projectRoot, ".evolve", "policy.json"))
	if err != nil {
		if errors.Is(err, diskfloor.ErrConflict) {
			fmt.Fprintf(r.stderr, "evolve gc: %v\n", err)
			return "", policy.Policy{}, false, false
		}
		fmt.Fprintf(r.stderr, "evolve gc: WARN: policy load failed: %v; using zero-value gc policy\n", err)
	}
	return projectRoot, pol, err == nil, true
}

func (r gcRun) cycleProcesses(opts gc.WorktreeOptions) bool {
	rep := gc.ReapFinishedCycleOrphans(r.ctx, opts, r.kill)
	r.summary("%d finished-cycle orphan process(es) would be terminated", "terminated %d finished-cycle orphan process(es)", len(rep.Reaped))
	verb := "terminated"
	if r.dryRun {
		verb = "WOULD-TERMINATE"
	}
	for _, p := range rep.Reaped {
		fmt.Fprintf(r.stdout, "  %s pid=%d cwd=%s\n", verb, p.Pid, p.Cwd)
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: process error: %s\n", e)
	}
	return len(rep.Errors) > 0
}

func (r gcRun) worktrees(opts gc.WorktreeOptions) bool {
	manifest, err := gc.PlanWorktrees(opts)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: workspace sweep plan failed: %v\n", err)
		return true
	}
	planned, flagged := gcWorktreeCounts(manifest)
	r.summary("%d workspace item(s) would be reaped (%d flagged for manual review)", "applying workspace sweep — %d item(s) (%d flagged for manual review)", planned, flagged)
	counts, tallyFailed := r.flagCounts(opts, manifest)
	for _, it := range manifest.Items {
		switch it.Action {
		case gc.WorktreeActionFlagDirty, gc.WorktreeActionFlagUnmerged:
			fmt.Fprintf(r.stdout, "  %s %s (%s)%s\n", strings.ToUpper(string(it.Action)), gcWorktreeItemLabel(it), it.Reason, gcFlagCountSuffix(counts, it))
		default:
			fmt.Fprintf(r.stdout, "  WOULD-%s %s (%s)\n", strings.ToUpper(string(it.Action)), gcWorktreeItemLabel(it), it.Reason)
		}
	}
	if r.dryRun {
		return false
	}
	tallyFailed = r.fileRepeatedFlags(opts, manifest, counts) || tallyFailed
	if err := gc.ApplyWorktrees(opts, manifest); err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: workspace sweep partial: %v\n", err)
	}
	fmt.Fprintf(r.stdout, "evolve gc: workspace sweep applied\n")
	return tallyFailed
}

func (r gcRun) flagCounts(opts gc.WorktreeOptions, manifest gc.WorktreeManifest) (map[string]int, bool) {
	if r.dryRun {
		return nil, false
	}
	counts, err := gc.CountFlags(opts.EvolveDir, manifest.Items)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: flag tally failed: %v\n", err)
		return nil, true
	}
	return counts, false
}

func (r gcRun) fileRepeatedFlags(opts gc.WorktreeOptions, manifest gc.WorktreeManifest, counts map[string]int) bool {
	filed, err := gc.FileRepeatedFlags(filepath.Join(opts.EvolveDir, "inbox"), manifest.Items, counts, time.Now)
	for _, path := range filed {
		fmt.Fprintf(r.stdout, "  filed inbox item %s\n", path)
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: flag filing failed: %v\n", err)
	}
	return err != nil
}

func gcFlagCountSuffix(counts map[string]int, it gc.WorktreeItem) string {
	if n, ok := counts[gc.FlagKey(it)]; ok {
		return fmt.Sprintf(" count=%d", n)
	}
	return ""
}

func (r gcRun) runDirs(evolveDir string, in PlanInputs) bool {
	discoverFailed := false
	m, err := r.deps.planRunDirGC(evolveDir, in, func(err error) {
		discoverFailed = true
		fmt.Fprintf(r.stderr, "evolve gc: run-dir discovery failed: %v; planning only the TTL rules\n", err)
	})
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: run-dir retention plan failed: %v\n", err)
		return true
	}
	r.summary("run-dir retention — %d item(s)", "applying run-dir retention — %d item(s)", len(m.Items))
	for _, w := range m.Warnings {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: %s\n", w)
	}
	verb := ""
	if r.dryRun {
		verb = "WOULD-"
	}
	for _, it := range m.Items {
		fmt.Fprintf(r.stdout, "  %s%s %s (%s)\n", verb, strings.ToUpper(string(it.Action)), it.Path, it.Rule)
	}
	if r.dryRun {
		return discoverFailed
	}
	if err := gc.Apply(evolveDir, m); err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: run-dir retention partial: %v\n", err)
		return true
	}
	return discoverFailed
}

func (r gcRun) goCache(pol gc.Policy) bool {
	dir, err := gcGoCacheDir(r.ctx)
	if errors.Is(err, exec.ErrNotFound) {
		fmt.Fprintf(r.stdout, "evolve gc: go build cache trim skipped: no go toolchain on PATH\n")
		return false
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: go build cache trim skipped: %v\n", err)
		return true
	}
	capBytes := pol.GoCacheMaxBytes()
	remove := func(p string) error {
		if info, err := os.Lstat(p); err == nil && info.IsDir() {
			return r.removeAll(p)
		}
		return r.remove(p)
	}
	rep := gc.TrimGoCache(dir, gc.PolicyGoCacheBounds(pol, time.Now()), remove)
	r.emitGoCacheTrims(rep)
	if pol.GoCacheTTLHours > 0 {
		r.summary("%d go build cache file(s) would be trimmed (%s unused > %dh in %s)", "trimmed %d go build cache file(s) (%s unused > %dh in %s)", rep.Files, gcSize(rep.Bytes), pol.GoCacheTTLHours, dir)
	} else {
		fmt.Fprintf(r.stdout, "evolve gc: go build cache age trim off (gc.go_cache_ttl_hours unset)\n")
	}
	r.summary("%d go build cache file(s) would be trimmed to fit the %s cap (%s, least recently used first); %s would remain", "trimmed %d go build cache file(s) to fit the %s cap (%s, least recently used first); %s remains", rep.CapFiles, gcSize(capBytes), gcSize(rep.CapBytes), gcSize(rep.RemainingBytes))
	if rep.RemainingBytes > capBytes {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: go build cache still holds %s, over its %s cap: the cap never trims an entry whose mtime is younger than %s (the keep window of gc.go_cache_keep_minutes; the go command refreshes an entry's mtime only once it is an hour old)\n", gcSize(rep.RemainingBytes), gcSize(capBytes), pol.GoCacheKeep())
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: go build cache error: %s\n", e)
	}
	return len(rep.Errors) > 0
}

func (r gcRun) emitGoCacheTrims(rep gc.CacheTrimReport) {
	if r.dryRun || r.projectRoot == "" {
		return
	}
	stream := filepath.Join(paths.EvolveDirOf(r.projectRoot), signalcenter.StreamFileName)
	for _, pass := range []struct {
		reason string
		files  int
		bytes  int64
	}{
		{"ttl", rep.Files, rep.Bytes},
		{"cap", rep.CapFiles, rep.CapBytes},
	} {
		if pass.files <= 0 {
			continue
		}
		ev := signalcenter.Event{
			Module:   signalcenter.ModuleHost,
			Origin:   "gcRun.goCache",
			Kind:     signalcenter.KindHostSentinel,
			Severity: signalcenter.SeverityInfo,
			Code:     signalcenter.CodeHostGoCacheTrimmed,
			Reason:   fmt.Sprintf("trimmed %d go build cache entry(s) by %s (%d bytes)", pass.files, pass.reason, pass.bytes),
			Fields:   map[string]string{"reason": pass.reason, "bytes_removed": strconv.FormatInt(pass.bytes, 10)},
		}
		if err := signalcenter.AppendEvent(stream, ev); err != nil {
			fmt.Fprintf(r.stderr, "evolve gc: WARN: emit go cache trim signal: %v\n", err)
		}
	}
}

func (r gcRun) pipelineTemp(ttlHours int) bool {
	dir := r.tempRoot
	rep := gc.ReapPipelineTemp(dir, time.Now().Add(-time.Duration(ttlHours)*time.Hour), r.removeAll, gc.SparingHeld(gc.LiveHolderProbe(r.ctx, r.exec)))
	r.summary("%d stale pipeline temp artifact(s) would be removed (%s unused > %dh in %s)", "removed %d stale pipeline temp artifact(s) (%s unused > %dh in %s)", rep.Entries, gcSize(rep.Bytes), ttlHours, dir)
	if rep.Held > 0 {
		fmt.Fprintf(r.stdout, "evolve gc: %d stale pipeline temp artifact(s) spared: a live process holds them\n", rep.Held)
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: WARN: temp sweep: %s\n", e)
	}
	return false
}

func (r gcRun) seatSessions(pol gc.Policy, worktreeBase string) bool {
	if pol.TempTTLHours <= 0 {
		fmt.Fprintf(r.stdout, "evolve gc: seat session sweep off (gc.temp_ttl_hours unset)\n")
		return false
	}
	root := pol.SeatSessionRoot
	if root == "" {
		root = gc.DefaultSeatSessionRoot()
	}
	if resolved, err := filepath.EvalSymlinks(worktreeBase); err == nil {
		worktreeBase = resolved
	}
	rep := gc.ReapSeatSessions(root, worktreeBase, time.Now().Add(-time.Duration(pol.TempTTLHours)*time.Hour), r.removeAll)
	r.summary("%d stale seat session folder(s) would be removed (%s unused > %dh in %s)", "removed %d stale seat session folder(s) (%s unused > %dh in %s)", rep.Entries, gcSize(rep.Bytes), pol.TempTTLHours, root)
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: seat session error: %s\n", e)
	}
	return len(rep.Errors) > 0
}

func (r gcRun) seatDirectory(pol gc.Policy, worktreeBase string) bool {
	if pol.TempTTLHours <= 0 {
		fmt.Fprintf(r.stdout, "evolve gc: seat directory sweep off (gc.temp_ttl_hours unset)\n")
		return false
	}
	root := paths.SeatRoot(os.Getenv("HOME"))
	if resolved, err := filepath.EvalSymlinks(worktreeBase); err == nil {
		worktreeBase = resolved
	}
	rep := gc.ReapSeatDirectory(root, worktreeBase, time.Now().Add(-time.Duration(pol.TempTTLHours)*time.Hour), r.removeAll)
	r.summary("%d stale seat directory folder(s) would be removed (%s unused > %dh in %s)", "removed %d stale seat directory folder(s) (%s unused > %dh in %s)", rep.Entries, gcSize(rep.Bytes), pol.TempTTLHours, root)
	for _, e := range rep.Errors {
		fmt.Fprintf(r.stderr, "evolve gc: seat directory error: %s\n", e)
	}
	return len(rep.Errors) > 0
}

func (r gcRun) reportDiskFree(path string, before uint64) {
	after, err := looppreflight.DiskFreeBytes(path)
	if err != nil {
		fmt.Fprintf(r.stderr, "evolve gc: disk free after the run unreadable: %v\n", err)
		return
	}
	fmt.Fprintf(r.stdout, "evolve gc: disk free %s → %s (net released %s)\n", gcSize(int64(before)), gcSize(int64(after)), gcSize(int64(after)-int64(before)))
}

func GoCacheDir(ctx context.Context) (string, error) {
	var out strings.Builder
	code, err := sysexec.DefaultRunner(ctx, "go", "", []string{"env", "GOCACHE"}, nil, nil, &out, nil)
	if err != nil {
		return "", fmt.Errorf("go env GOCACHE: %w", err)
	}
	if code != 0 {
		return "", fmt.Errorf("go env GOCACHE: exit %d", code)
	}
	dir := strings.TrimSpace(out.String())
	if dir == "" || dir == "off" {
		return "", fmt.Errorf("GOCACHE is %q", dir)
	}
	return dir, nil
}

func Size(b int64) string { return fmt.Sprintf("%.2f GB", float64(b)/1e9) }

func gcSize(b int64) string { return Size(b) }

func resolveGCProjectRoot(projectRoot string, dryRun bool, stderr io.Writer, deps Deps) (string, int, bool) {
	if projectRoot != "" {
		return deps.absoluteRoot(projectRoot, stderr), 0, true
	}
	if !dryRun {
		fmt.Fprintf(stderr, "evolve gc: mutating run refused: --project-root must be explicitly set\n")
		return "", 1, false
	}
	cwd, err := deps.getwd()
	if err != nil {
		fmt.Fprintf(stderr, "evolve gc: workspace sweep skipped: no --project-root and cwd is unreadable: %v\n", err)
		return "", 1, false
	}
	return cwd, 0, true
}

func gcWorktreeItemLabel(it gc.WorktreeItem) string {
	if it.Path == "" {
		return "branch=" + it.Branch
	}
	if it.Branch == "" {
		return "path=" + it.Path
	}
	return "branch=" + it.Branch + " path=" + it.Path
}

func gcWorktreeCounts(m gc.WorktreeManifest) (planned, flagged int) {
	for _, it := range m.Items {
		switch it.Action {
		case gc.WorktreeActionFlagDirty, gc.WorktreeActionFlagUnmerged:
			flagged++
		default:
			planned++
		}
	}
	return planned, flagged
}
