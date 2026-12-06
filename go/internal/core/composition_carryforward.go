package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/sysexec"
)

const CodeComposedGateDeclined signalcenter.Code = "ORCHESTRATOR_COMPOSED_GATE_DECLINED"

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleOrchestrator, CodeComposedGateDeclined,
		"a composed-tree gate did not report pass at a MissingComposedGates site (RUNG 2 scopedMergeCarryForward or ADR-0105 B3 identityCarryForward). fields.tail_<gate> holds each failing gate tail, and fields.gate_class names env, real, timeout, or infra. The cycle falls back to full re-audit")
}

const signalFieldRunes = 512

type gateOutcomeSinkKey struct{}

func publishGateOutcomes(ctx context.Context, outcomes map[string]ciparity.GateOutcome) {
	if sink, ok := ctx.Value(gateOutcomeSinkKey{}).(*map[string]ciparity.GateOutcome); ok {
		*sink = outcomes
	}
}

const (
	composedSiteIdentity = "identity"
	composedSiteScoped   = "scoped"

	composedOutcomeGreen       = "green"
	composedOutcomeRed         = "red"
	composedOutcomeInfra       = "infra"
	composedOutcomeEnv         = "env"
	composedOutcomeMainRed     = "main_red"
	composedOutcomeFenceBroken = "fence_broken"

	gateClassReal = "real"
)

type composedVerifyKey struct{}

type composedVerifyRecord struct {
	site    string
	ms      int64
	outcome string
	carried bool
	gates   string
	causes  string
	attrMS  int64
	ready   bool
}

func (r *composedVerifyRecord) setDeclined(missing []string, outcomes map[string]ciparity.GateOutcome, outcome string, attrMS int64) {
	r.outcome = outcome
	r.gates = strings.Join(missing, ",")
	r.causes = composedGateCauses(missing, outcomes)
	r.attrMS = attrMS
}

func composedVerifyFrom(ctx context.Context) *composedVerifyRecord {
	rec, _ := ctx.Value(composedVerifyKey{}).(*composedVerifyRecord)
	return rec
}

func (o *Orchestrator) beginComposedVerify(ctx context.Context, site string, cycle int, runID, origin string) (context.Context, *composedVerifyRecord, func()) {
	rec := &composedVerifyRecord{site: site}
	return context.WithValue(ctx, composedVerifyKey{}, rec), rec, func() {
		if rec.ready {
			o.emitComposedVerify(cycle, runID, origin, *rec)
		}
	}
}

func (o *Orchestrator) emitComposedVerify(cycle int, runID, origin string, rec composedVerifyRecord) {
	o.signals.Emit(signalcenter.Event{
		Cycle:    cycle,
		RunID:    runID,
		Module:   signalcenter.ModuleHost,
		Origin:   origin,
		Kind:     signalcenter.KindLoopWarning,
		Severity: signalcenter.SeverityInfo,
		Code:     signalcenter.CodeHostComposedVerify,
		Reason:   "composed verify (" + rec.site + "): " + rec.outcome,
		Fields: map[string]string{
			"site":           rec.site,
			"ms":             strconv.FormatInt(rec.ms, 10),
			"outcome":        rec.outcome,
			"carried":        strconv.FormatBool(rec.carried),
			"gates":          rec.gates,
			"causes":         rec.causes,
			"attribution_ms": strconv.FormatInt(rec.attrMS, 10),
		},
	})
}

func (o *Orchestrator) runTimedGateSet(ctx context.Context, worktree string) (map[string]string, map[string]ciparity.GateOutcome, int64) {
	start := o.now()
	sink := new(map[string]ciparity.GateOutcome)
	statuses := o.compositionGateRunner(context.WithValue(ctx, gateOutcomeSinkKey{}, sink), worktree)
	return statuses, *sink, o.now().Sub(start).Milliseconds()
}

func (o *Orchestrator) declineComposedGates(ctx context.Context, projectRoot string, cycle int, cs CycleState, origin, label string, missing []string, outcomes map[string]ciparity.GateOutcome) (string, int64) {
	redClass := composedRedClass(missing, outcomes)
	var attrMS int64
	if redClass != composedOutcomeEnv {
		attrStart := o.now()
		parked := o.parkComposedRed(ctx, projectRoot, cs, missing, outcomes)
		attrMS = o.now().Sub(attrStart).Milliseconds()
		if parked {
			return composedOutcomeMainRed, attrMS
		}
	} else if sink := composedParkOf(ctx); sink != nil {
		sink.parked = true
		sink.env = true
		sink.gates = strings.Join(missing, ",")
	}
	gates := strings.Join(missing, ",")
	fields := map[string]string{"gates": gates, "gate_class": composedGateClass(missing, outcomes)}
	for _, gate := range missing {
		if tail := outcomes[gate].Tail; tail != "" {
			fields["tail_"+gate] = boundedTail(tail, signalcenter.MaxLineBytes/2/len(missing))
		}
		if logPath := outcomes[gate].LogPath; logPath != "" {
			fields["log_"+gate] = logPath
		}
	}
	if pkgs := redPackageList(outcomes); pkgs != "" {
		fields["red_package"] = pkgs
	}
	o.signals.Emit(signalcenter.Event{
		Cycle: cycle, RunID: cs.RunID, Module: signalcenter.ModuleOrchestrator,
		Origin: origin, Kind: signalcenter.KindGateRejected, Severity: signalcenter.SeverityWarn,
		Code: CodeComposedGateDeclined, Reason: "composed-tree gates not green (" + gates + ")", Fields: fields,
	})
	if redClass == composedOutcomeEnv {
		fmt.Fprintf(o.errOut(), "[orchestrator] cycle %d %s: composed-tree gates not green (%s), %s (env); parking lane without re-audit\n", cycle, label, gates, CodeComposedGateDeclined)
	} else {
		fmt.Fprintf(o.errOut(), "[orchestrator] cycle %d %s: composed-tree gates not green (%s), %s; falling back to full re-audit\n", cycle, label, gates, CodeComposedGateDeclined)
	}
	return redClass, attrMS
}

func composedRedClass(missing []string, outcomes map[string]ciparity.GateOutcome) string {
	sawEnv := false
	sawInfra := false
	for _, gate := range missing {
		o := outcomes[gate]
		switch o.Cause {
		case ciparity.CauseTimeout, ciparity.CauseCancelled, ciparity.CauseStart, ciparity.CauseEnv:
			sawInfra = true
		default:
			if ciparity.IsMissingGoToolchainTail(o.Tail) {
				sawEnv = true
			} else {
				return composedOutcomeRed
			}
		}
	}
	if sawEnv && !sawInfra {
		return composedOutcomeEnv
	}
	return composedOutcomeInfra
}

func composedGateClass(missing []string, outcomes map[string]ciparity.GateOutcome) string {
	switch composedRedClass(missing, outcomes) {
	case composedOutcomeEnv:
		return composedOutcomeEnv
	case composedOutcomeRed:
		return gateClassReal
	}
	fallback := composedOutcomeInfra
	for _, gate := range missing {
		switch cause := outcomes[gate].Cause; {
		case cause == ciparity.CauseTimeout:
			return ciparity.CauseTimeout
		case cause != "" && fallback == composedOutcomeInfra:
			fallback = cause
		}
	}
	return fallback
}

func retryGateSetOnEnv(run func() (map[string]string, map[string]ciparity.GateOutcome, int64, bool)) (map[string]string, map[string]ciparity.GateOutcome, int64, bool) {
	gates, outcomes, ms, ok := run()
	if !ok {
		return gates, outcomes, ms, false
	}
	missing := ciparity.MissingComposedGates(gates)
	if len(missing) > 0 && composedRedClass(missing, outcomes) == composedOutcomeEnv {
		gates2, outcomes2, ms2, ok2 := run()
		return gates2, outcomes2, ms + ms2, ok2
	}
	return gates, outcomes, ms, true
}

func composedGateCauses(missing []string, outcomes map[string]ciparity.GateOutcome) string {
	parts := make([]string, len(missing))
	for i, gate := range missing {
		cause := outcomes[gate].Cause
		if cause == "" {
			cause = ciparity.CauseExit
		}
		parts[i] = gate + ":" + cause
	}
	return strings.Join(parts, ",")
}

func boundedTail(tail string, maxJSONBytes int) string {
	runes := []rune(strings.ToValidUTF8(tail, "\uFFFD"))
	const marker = "…"
	budget, keep := maxJSONBytes-len(marker), len(runes)
	for used := 0; keep > 0; keep-- {
		quoted, _ := json.Marshal(string(runes[keep-1]))
		if used+len(quoted)-2 > budget || len(runes)-keep+1 > signalFieldRunes-1 {
			break
		}
		used += len(quoted) - 2
	}
	if keep == 0 {
		return string(runes)
	}
	return marker + string(runes[keep:])
}

func (o *Orchestrator) runComposedGates(ctx context.Context, projectRoot string, cycle int, cs CycleState, worktree, origin, label string, rec *composedVerifyRecord) (map[string]string, bool) {
	gateResults, outcomes, gateMS, _ := retryGateSetOnEnv(func() (map[string]string, map[string]ciparity.GateOutcome, int64, bool) {
		g, out, ms := o.runTimedGateSet(ctx, worktree)
		return g, out, ms, true
	})
	rec.ms, rec.ready = gateMS, true
	missing := ciparity.MissingComposedGates(gateResults)
	if missing == nil {
		rec.outcome = composedOutcomeGreen
		return gateResults, true
	}
	outcome, attrMS := o.declineComposedGates(ctx, projectRoot, cycle, cs, origin, label, missing, outcomes)
	rec.setDeclined(missing, outcomes, outcome, attrMS)
	return nil, false
}

type CompositionAuditSnapshot struct {
	LaneAuditRef string
	AuditedBase  string
	Diff         []byte
	PatchID      string
}

type CompositionVerdictInput struct {
	Cycle          int
	Method         string
	LaneAuditRef   string
	PatchID        string
	AuditedBase    string
	GitHead        string
	TreeStateSHA   string
	AuditedTreeSHA string
	GateResults    map[string]string
	AuditedDiff    []byte
	ComposedDiff   []byte
}

func WithCompositionSnapshot(fn func(ctx context.Context, worktree, runID string) (CompositionAuditSnapshot, error)) Option {
	return func(o *Orchestrator) { o.compositionSnapshot = fn }
}

func WithCompositionGateRunner(fn func(ctx context.Context, worktree string) map[string]ciparity.GateOutcome) Option {
	return func(o *Orchestrator) {
		o.compositionGateRunner = func(ctx context.Context, worktree string) map[string]string {
			outcomes := fn(ctx, worktree)
			publishGateOutcomes(ctx, outcomes)
			return ciparity.GateStatuses(outcomes)
		}
	}
}

func WithCompositionVerdictWriter(fn func(ledgerPath string, in CompositionVerdictInput) error) Option {
	return func(o *Orchestrator) { o.compositionVerdictWriter = fn }
}

func (o *Orchestrator) CompositionFastPathWired() bool {
	return o.compositionSnapshot != nil &&
		o.compositionGateRunner != nil &&
		o.compositionVerdictWriter != nil
}

func WithScopedMergeReviewer(fn ScopedMergeReviewer) Option {
	return func(o *Orchestrator) { o.scopedMergeReviewer = fn }
}

func (o *Orchestrator) ScopedMergeReviewWired() bool {
	return o.scopedMergeReviewer != nil
}

func (o *Orchestrator) scopedMergeCarryForward(ctx context.Context, cycle int, cs CycleState, projectRoot string) bool {
	if o.scopedMergeReviewer == nil || o.compositionSnapshot == nil ||
		o.compositionGateRunner == nil || o.compositionVerdictWriter == nil {
		return false
	}
	worktree := cs.ActiveWorktree
	if worktree == "" {
		return false
	}
	snap, err := o.compositionSnapshot(ctx, worktree, cs.RunID)
	if err != nil {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: snapshot unavailable: %v; falling back to full re-audit\n", err)
		return false
	}
	composedDiff, exit, err := gitCapture(ctx, worktree, "diff", "main...HEAD")
	if err != nil || exit != 0 {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: composed diff unavailable (exit=%d, err=%v); falling back to full re-audit\n", exit, err)
		return false
	}
	res, err := RunScopedMergeReview(ScopedMergeInput{
		AuditedDiff:     snap.Diff,
		ComposedDiff:    []byte(composedDiff),
		AuditedSummary:  "audited change (ref " + snap.LaneAuditRef + ")",
		ComposedSummary: "composed tree after fleet rebase",
	}, o.scopedMergeReviewer)
	if err != nil {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review failed closed: %v; falling back to full re-audit\n", err)
		return false
	}
	if res.Disposition != ScopedMergeCompatible {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: %s — escalating to full re-audit\n", res.Disposition)
		return false
	}
	resolution := res.ResolutionDiff
	if len(resolution) == 0 {
		resolution = []byte(composedDiff)
	}
	matches, err := ResolutionMatchesAudited(snap.PatchID, resolution)
	if err != nil {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: resolution rung-0 re-entry failed: %v; falling back to full re-audit\n", err)
		return false
	}
	if !matches {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: resolution patch-id does not match audited change (unverified); falling back to full re-audit\n")
		return false
	}
	vctx, rec, finish := o.beginComposedVerify(ctx, composedSiteScoped, cycle, cs.RunID, "Orchestrator.scopedMergeCarryForward")
	defer finish()
	gateResults, ok := o.runComposedGates(WithRecheckSite(vctx, RecheckSite{ProjectRoot: projectRoot, Cycle: cycle, AuditedBase: snap.AuditedBase}), projectRoot, cycle, cs, worktree, "Orchestrator.scopedMergeCarryForward", "scoped merge review", rec)
	if !ok {
		return false
	}
	return o.commitScopedCarry(ctx, cycle, cs, projectRoot, worktree, snap, resolution, gateResults, rec)
}

func (o *Orchestrator) commitScopedCarry(ctx context.Context, cycle int, cs CycleState, projectRoot, worktree string, snap CompositionAuditSnapshot, resolution []byte, gateResults map[string]string, rec *composedVerifyRecord) bool {
	gitHead, _, _ := gitCapture(ctx, worktree, "rev-parse", "HEAD")
	in := CompositionVerdictInput{
		Cycle:        cycle,
		Method:       scopedReviewMethod,
		LaneAuditRef: snap.LaneAuditRef,
		PatchID:      snap.PatchID,
		AuditedBase:  snap.AuditedBase,
		GitHead:      strings.TrimSpace(gitHead),
		TreeStateSHA: worktreeContentSHA(ctx, projectRoot, worktree, cs.WorkspacePath),
		GateResults:  gateResults,
		AuditedDiff:  snap.Diff,
		ComposedDiff: resolution,
	}
	ledgerPath := filepath.Join(projectRoot, ".evolve", "ledger.jsonl")
	if err := o.compositionVerdictWriter(ledgerPath, in); err != nil {
		fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: writer failed (fail-closed): %v; falling back to full re-audit\n", err)
		return false
	}
	rec.carried = true
	fmt.Fprintf(o.errOut(), "[orchestrator] scoped merge review: wrote scoped-review composition-verdict for cycle %d; skipping re-audit\n", cycle)
	return true
}

func compositionPatchID(diff []byte) (string, error) {
	cmd := sysexec.Command(context.Background(), "git", "patch-id", "--stable")
	cmd.Stdin = bytes.NewReader(diff)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git patch-id --stable: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", fmt.Errorf("git patch-id --stable: empty output (empty diff?)")
	}
	return fields[0], nil
}
