// Package main is the evolve command: the composition root and CLI of the loop.
// See docs/architecture/packages/cmd-evolve.md.
package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/adapters/ledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/auditledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/changedpkgs"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/lanebudget"
	"github.com/mickeyyaya/evolve-loop/go/internal/paths"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
	"github.com/mickeyyaya/evolve-loop/go/internal/verdictcache"
)

func compositionOptions() []core.Option {
	return []core.Option{
		core.WithCompositionVerdictWriter(writeCompositionVerdict),
		core.WithCompositionGateRunner(composedGatesTo(os.Stderr)),
		core.WithCompositionSnapshot(readCompositionSnapshot),
		core.WithPackSelectionDigest(packSelectionDigest),
	}
}

func writeCompositionVerdict(ledgerPath string, in core.CompositionVerdictInput) error {
	return ledger.WriteCompositionVerdict(ledgerPath, ledger.CompositionVerdictInput{
		Cycle:          in.Cycle,
		Method:         in.Method,
		LaneAuditRef:   in.LaneAuditRef,
		PatchID:        in.PatchID,
		AuditedBase:    in.AuditedBase,
		GitHead:        in.GitHead,
		TreeStateSHA:   in.TreeStateSHA,
		AuditedTreeSHA: in.AuditedTreeSHA,
		GateResults:    in.GateResults,
		AuditedDiff:    in.AuditedDiff,
		ComposedDiff:   in.ComposedDiff,
	})
}

var composedGateTargets = map[string]string{
	"compile":  "build",
	"test":     "test",
	"acs":      "test-acs-durable",
	"apicover": "apicover-enforce",
}

var composedGateFlags = map[string][]string{
	"test":     {"-race"},
	"apicover": {"-tags", "integration"},
}

type composedGateScope struct {
	variable string
	packages func(scope changedpkgs.Scope, worktree string) ([]string, bool)
}

var composedGateScopes = map[string]composedGateScope{
	"test":     {variable: "FAST_PKGS", packages: scopedTestPackages},
	"apicover": {variable: "APICOVER_PKGS", packages: scopedEnforcedPackages},
}

func scopedTestPackages(scope changedpkgs.Scope, _ string) ([]string, bool) {
	return scope.Packages, true
}

func scopedEnforcedPackages(scope changedpkgs.Scope, worktree string) ([]string, bool) {
	raw, err := os.ReadFile(filepath.Join(worktree, "go", ".apicover-enforce"))
	if err != nil {
		return nil, false
	}
	var entries []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			entries = append(entries, line)
		}
	}
	return scope.Enforced(entries), true
}

func gateOverride(gate string, scope changedpkgs.Scope, worktree string) (override string, skip bool) {
	spec, scoped := composedGateScopes[gate]
	if !scoped || scope.Full {
		return "", false
	}
	pkgs, ok := spec.packages(scope, worktree)
	if !ok {
		return "", false
	}
	if len(pkgs) == 0 {
		return "", true
	}
	return spec.variable + "=" + strings.Join(pkgs, " "), false
}

func composedGatesTo(log io.Writer) func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
	shadow := newSelectionShadow()
	return composedGatesPinned(log, shadow, shadow.record, &consoleTokens{}, waveToolchainPin(log))
}

func waveToolchainPin(log io.Writer) *core.ToolchainPin {
	pin, err := core.NewToolchainPin(context.Background(), core.GoVersionReader, "")
	if err != nil {
		fmt.Fprintf(log, "[orchestrator] the Go toolchain of the wave cannot be recorded, so the gates run unpinned: %v\n", err)
		return nil
	}
	return pin
}

func toolchainDir(worktree string) string {
	dir := filepath.Join(worktree, "go")
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return dir
	}
	return worktree
}

func refuseComposedGates(log io.Writer, err error) (map[string]ciparity.GateOutcome, bool) {
	outcome, refused := core.ToolchainRefusal(err)
	if !refused {
		return nil, false
	}
	fmt.Fprintf(log, "[orchestrator] composed-tree gates refused, class ENV: %v\n", err)
	results := make(map[string]ciparity.GateOutcome, len(ciparity.RequiredComposedGates))
	for _, gate := range ciparity.RequiredComposedGates {
		results[gate] = outcome
	}
	return results, true
}

func composedGatesShadowed(log io.Writer, shadow selectionShadow) func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
	return composedGatesWith(log, shadow, shadow.record)
}

func composedGatesWith(log io.Writer, shadow selectionShadow, record selectionRecorder) func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
	return composedGatesTokened(log, shadow, record, &consoleTokens{})
}

func composedGatesTokened(log io.Writer, shadow selectionShadow, record selectionRecorder, tokens *consoleTokens) func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
	return composedGatesPinned(log, shadow, record, tokens, nil)
}

func composedGatesPinned(log io.Writer, shadow selectionShadow, record selectionRecorder, tokens *consoleTokens, pin *core.ToolchainPin) func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
	return func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome {
		root := worktree
		if site, ok := core.RecheckSiteFrom(ctx); ok {
			root = site.ProjectRoot
		}
		run := composedGateRun{log: log, worktree: worktree, tailCuts: map[string]bool{}, openLog: openComposedGateLog, procs: tokens.procs(root, log)}
		if pin != nil {
			pinned := policy.LoadOrDefaults(filepath.Join(paths.EvolveDirOf(root), "policy.json"), io.Discard).GatesConfig().ToolchainPin
			admission, err := pin.Admit(ctx, toolchainDir(worktree), pinned)
			if refused, ok := refuseComposedGates(log, err); ok {
				return refused
			}
			run.toolchain, run.toolchainEnv = admission.Version, admission.Env
		}
		const base = "main"
		scope := changedpkgs.GateScope(worktree, base)
		results := make(map[string]ciparity.GateOutcome, len(ciparity.RequiredComposedGates))
		for _, gate := range ciparity.RequiredComposedGates {
			if target, ok := composedGateTargets[gate]; ok {
				results[gate] = run.scoped(ctx, gate, target, scope)
			}
		}
		recordScopedShadow(ctx, log, worktree, results, run.toolchain)
		shadow.guard(log, record, selectionRun{ctx: ctx, worktree: worktree, base: base, scope: scope, results: maps.Clone(results), tailCuts: maps.Clone(run.tailCuts)})
		return results
	}
}

type composedGateRun struct {
	log      io.Writer
	worktree string
	tailCuts map[string]bool
	openLog  func(context.Context, io.Writer, string) *composedGateLog
	procs    int

	toolchain    string
	toolchainEnv []string
}

type composedGateSpec struct {
	name     string
	target   string
	override string
}

func (r composedGateRun) scoped(ctx context.Context, gate, target string, scope changedpkgs.Scope) ciparity.GateOutcome {
	override, skip := gateOverride(gate, scope, r.worktree)
	if skip {
		fmt.Fprintf(r.log, "[orchestrator] composed-tree gate %s skipped: no package of the change needs it\n", gate)
		return ciparity.GateOutcome{Status: "pass"}
	}
	return r.gate(ctx, composedGateSpec{name: gate, target: target, override: override})
}

func (r composedGateRun) gate(ctx context.Context, spec composedGateSpec) ciparity.GateOutcome {
	tail := newTailWriter(64 * 1024)
	watcher := &timeoutPrefixWatcher{}
	args := []string{"-C", "go", spec.target}
	if spec.override != "" {
		args = append(args, spec.override)
	}
	cmd := sysexec.Command(ctx, "make", args...)
	cmd.Dir = r.worktree
	cmd.Env = append(lanebudget.EnvFor(r.procs, ciparity.CIEnv(os.Environ())), r.toolchainEnv...)
	sink := io.MultiWriter(tail, watcher)
	gateLog := r.openLog(ctx, r.log, spec.name)
	logPath := ""
	if gateLog != nil {
		logPath = gateLog.path
		sink = io.MultiWriter(tail, watcher, gateLog)
		gateLog.recordProcs(r.procs)
		gateLog.recordToolchain(r.toolchain)
	}
	cmd.Stdout, cmd.Stderr = sink, sink
	started := time.Now()
	err := cmd.Run()
	elapsed := time.Since(started)
	cpu := processCPU(cmd.ProcessState)
	if gateLog != nil {
		gateLog.recordCPU(cpu)
		gateLog.close()
	}
	r.tailCuts[spec.name] = tail.dropped > 0
	if err == nil {
		return ciparity.GateOutcome{Status: "pass", Elapsed: elapsed, CPU: cpu, LogPath: logPath}
	}
	fmt.Fprintf(r.log, "[orchestrator] composed-tree gate %s (make %s) failed in %s: %v; its output tail rides in the %s event\n", spec.name, spec.target, r.worktree, err, core.CodeComposedGateDeclined)
	reds := baseattr.ParseGoTest(gateLog.output(tail))
	reds.Flags = composedGateFlags[spec.name]
	return ciparity.GateOutcome{Status: "fail", Cause: ciparity.GateCause(ctx, err, watcher.seen()), Tail: tail.lastLines(20), Reds: reds, Elapsed: elapsed, CPU: cpu, LogPath: logPath}
}

type timeoutPrefixWatcher struct {
	buf      []byte
	timedOut bool
}

func (w *timeoutPrefixWatcher) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		nl := bytes.IndexByte(w.buf, '\n')
		if nl < 0 {
			break
		}
		line := strings.TrimSuffix(string(w.buf[:nl]), "\r")
		if strings.HasPrefix(line, ciparity.TimeoutPanicPrefix) {
			w.timedOut = true
		}
		w.buf = w.buf[nl+1:]
	}
	return len(p), nil
}

func (w *timeoutPrefixWatcher) seen() bool {
	return w.timedOut || strings.HasPrefix(strings.TrimSuffix(string(w.buf), "\r"), ciparity.TimeoutPanicPrefix)
}

func processCPU(state *os.ProcessState) time.Duration {
	if state == nil {
		return 0
	}
	return state.UserTime() + state.SystemTime()
}

type tailWriter struct {
	buf     []byte
	max     int
	dropped int
}

func newTailWriter(max int) *tailWriter { return &tailWriter{max: max} }

func (t *tailWriter) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.dropped += len(t.buf) - t.max
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailWriter) String() string { return string(t.buf) }

func (t *tailWriter) lastLines(n int) string {
	all := strings.Split(strings.TrimRight(string(t.buf), "\n"), "\n")
	if len(all) > n {
		all = all[len(all)-n:]
	}
	return strings.Join(all, "\n")
}

func readCompositionSnapshot(ctx context.Context, worktree, runID string) (core.CompositionAuditSnapshot, error) {
	ledgerPath := filepath.Join(worktree, ".evolve", "ledger.jsonl")
	entry, err := latestAuditEntry(ledgerPath, runID)
	if err != nil {
		return core.CompositionAuditSnapshot{}, err
	}
	if err := requireReusableAudit(entry); err != nil {
		return core.CompositionAuditSnapshot{}, err
	}
	diff, err := gitDiffCapture(ctx, worktree, "main..."+entry.GitHEAD)
	if err != nil {
		return core.CompositionAuditSnapshot{}, err
	}
	patchID, err := ledger.PatchID(diff)
	if err != nil {
		return core.CompositionAuditSnapshot{}, err
	}
	return core.CompositionAuditSnapshot{
		LaneAuditRef: entry.ArtifactSHA256,
		AuditedBase:  entry.GitHEAD,
		Diff:         diff,
		PatchID:      patchID,
	}, nil
}

func latestAuditEntry(ledgerPath, runID string) (auditledger.Entry, error) {
	rows, err := auditledger.AuditorRows(ledgerPath)
	if err != nil {
		return auditledger.Entry{}, fmt.Errorf("composition snapshot: %w", err)
	}
	bound := make([]auditledger.Entry, 0, len(rows))
	for _, e := range rows {
		if e.GitHEAD != "" {
			bound = append(bound, e)
		}
	}
	entry, err := auditledger.BindRun(bound, runID)
	if err != nil {
		return auditledger.Entry{}, fmt.Errorf("composition snapshot: %w in %s (foreign-run entries refused)", err, ledgerPath)
	}
	return entry, nil
}

func requireReusableAudit(entry auditledger.Entry) error {
	if entry.ArtifactPath == "" {
		return fmt.Errorf("composition snapshot: bound auditor entry has no artifact_path — cannot confirm its verdict")
	}
	body, err := os.ReadFile(entry.ArtifactPath)
	if err != nil {
		return fmt.Errorf("composition snapshot: read audit artifact %s: %w", entry.ArtifactPath, err)
	}
	sentinel, ok := phasecontract.ParseVerdictSentinelFull(string(body))
	if !ok {
		return fmt.Errorf("composition snapshot: audit artifact %s declares no parseable verdict sentinel", entry.ArtifactPath)
	}
	if sentinel.Phase != string(core.PhaseAudit) {
		return fmt.Errorf("composition snapshot: audit artifact %s carries a %q-phase verdict sentinel, not audit",
			entry.ArtifactPath, sentinel.Phase)
	}
	if !verdictcache.Reusable(sentinel.Verdict) {
		return fmt.Errorf("composition snapshot: refusing to carry forward a %s audit (%s) — only PASS/WARN are reusable",
			sentinel.Verdict, entry.ArtifactPath)
	}
	return nil
}

func gitDiffCapture(ctx context.Context, worktree, spec string) ([]byte, error) {
	cmd := sysexec.Command(ctx, "git", "diff", spec)
	cmd.Dir = worktree
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("composition snapshot: git diff %s: %w", spec, err)
	}
	return out.Bytes(), nil
}
