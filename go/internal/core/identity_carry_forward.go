package core

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/mickeyyaya/evolve-loop/go/internal/auditledger"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/treefence"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

var identityPatchID = compositionPatchID

const (
	identicalRebaseMethod = "identical-rebase"

	CodeIdenticalRebaseShadow signalcenter.Code = "ORCHESTRATOR_IDENTICAL_REBASE_SHADOW"
)

func init() {
	signalcenter.RegisterCode(signalcenter.ModuleOrchestrator, CodeIdenticalRebaseShadow, "the identity carry of a byte-identical rebase proved the composed tree by tree id (10x T2a) and decided whether a skip of the composed re-check would be safe. The composed re-check still ran. fields.stage is shadow or enforce; would_skip, tree_proof, scan_scope, gap_path, audited_base, audited_tree, git_head, composed_tree, expected_tree, change_paths, main_paths, outcome (green or red), gates, ms_compile, ms_test, ms_acs, ms_apicover, recheck_ms, cpu_compile, cpu_test, cpu_acs, cpu_apicover (the CPU milliseconds of each gate), recheck_cpu_ms, red_keys and resolution (none, or unresolved for a red until the resolver of slice 2)")
}

func (o *Orchestrator) emitIdenticalRebaseShadow(cycle int, runID string, fields map[string]string) {
	o.signals.Emit(signalcenter.Event{
		Cycle: cycle, RunID: runID, Module: signalcenter.ModuleOrchestrator,
		Origin: "Orchestrator.identityCarryForward", Kind: signalcenter.KindPhaseOutcome,
		Severity: signalcenter.SeverityInfo, Code: CodeIdenticalRebaseShadow,
		Reason: "identical rebase (" + fields["stage"] + "): would_skip=" + fields["would_skip"] + " tree_proof=" + fields["tree_proof"] + " scan_scope=" + fields["scan_scope"] + " outcome=" + fields["outcome"],
		Fields: map[string]string{
			"stage": fields["stage"], "would_skip": fields["would_skip"], "tree_proof": fields["tree_proof"], "scan_scope": fields["scan_scope"],
			"gap_path": fields["gap_path"], "change_paths": fields["change_paths"], "outcome": fields["outcome"], "resolution": fields["resolution"],
			"gates": fields["gates"], "recheck_ms": fields["recheck_ms"], "red_keys": fields["red_keys"], "recheck_cpu_ms": fields["recheck_cpu_ms"],
		},
	})
	o.recordStage(cycle, treeidentity.StageKey, fields)
}

func (o *Orchestrator) identityCarryForward(ctx context.Context, cycle int, cs CycleState, base0, projectRoot string) bool {
	if !o.CompositionFastPathWired() || cs.ActiveWorktree == "" {
		return false
	}
	decline := func(format string, args ...any) bool {
		fmt.Fprintf(o.errOut(), "[orchestrator] cycle %d identity carry declined: %s; re-auditing\n", cycle, fmt.Sprintf(format, args...))
		return false
	}
	worktree := cs.ActiveWorktree
	base0 = carriedFromBase(cs, base0)
	audit, err := o.carriedAudit(ctx, cs.RunID, base0)
	if err != nil {
		return decline("%v", err)
	}
	tree0 := audit.WorktreeTreeSHA
	base1, tree1, err := worktreeHeadAndTree(ctx, worktree)
	if err != nil {
		return decline("%v", err)
	}
	audited, composed, identical, err := identicalChange(ctx, gitCapture, worktree, base0, tree0, base1, tree1)
	if err != nil || !identical {
		return decline("the pended change is not byte for byte the audited one (err=%v)", err)
	}
	trees := identicalTrees{base0: base0, tree0: tree0, base1: base1, tree1: tree1}
	vctx, rec, finish := o.beginComposedVerify(ctx, composedSiteIdentity, cycle, cs.RunID, "Orchestrator.identityCarryForward")
	defer finish()
	gates, outcomes, ok := o.recheckAndDecide(vctx, cycle, cs, projectRoot, trees)
	if !ok {
		rec.outcome = composedOutcomeFenceBroken
		return decline("the composed-tree gates did not leave the tree as they found it")
	}
	if missing := ciparity.MissingComposedGates(gates); missing != nil {
		outcome, attrMS := o.declineComposedGates(ctx, projectRoot, cycle, cs, "Orchestrator.identityCarryForward", "identity carry", missing, outcomes)
		rec.setDeclined(missing, outcomes, outcome, attrMS)
		return false
	}
	rec.outcome = composedOutcomeGreen
	return o.commitIdentityCarry(cycle, &cs, projectRoot, audited, composed, audit, trees, gates, rec, decline)
}

func (o *Orchestrator) commitIdentityCarry(cycle int, cs *CycleState, projectRoot string, audited, composed []byte, audit auditledger.Entry, trees identicalTrees, gates map[string]string, rec *composedVerifyRecord, decline func(string, ...any) bool) bool {
	patchID, err := identityPatchID(audited)
	if err != nil {
		return decline("patch-id: %v", err)
	}
	in := CompositionVerdictInput{
		Cycle: cycle, Method: identicalRebaseMethod, LaneAuditRef: audit.ArtifactSHA256, PatchID: patchID,
		AuditedBase: trees.base0, GitHead: trees.base1, TreeStateSHA: trees.tree1, AuditedTreeSHA: trees.tree0, GateResults: gates,
		AuditedDiff: audited, ComposedDiff: composed,
	}
	if err := o.compositionVerdictWriter(filepath.Join(projectRoot, ".evolve", "ledger.jsonl"), in); err != nil {
		return decline("carry record: %v", err)
	}
	rec.carried = true
	if cs.Carry != nil {
		cs.Carry.Tree = trees.tree1
	}
	fmt.Fprintf(o.errOut(), "[orchestrator] cycle %d rebase is byte-identical: the audited verdict carries, shipping without a second audit (ADR-0105 B3)\n", cycle)
	return true
}

func worktreeHeadAndTree(ctx context.Context, worktree string) (string, string, error) {
	head, err := gitStdout(ctx, gitCapture, worktree, "rev-parse", "HEAD")
	if err != nil {
		return "", "", fmt.Errorf("HEAD: %w", err)
	}
	tree, err := gitStdout(ctx, gitCapture, worktree, "write-tree")
	if err != nil {
		return "", "", fmt.Errorf("write-tree: %w", err)
	}
	return head, tree, nil
}

func (o *Orchestrator) carriedAudit(ctx context.Context, runID, base0 string) (auditledger.Entry, error) {
	audit, err := o.latestAuditEntry(ctx, runID)
	if err != nil || audit.WorktreeTreeSHA == "" || audit.ArtifactSHA256 == "" {
		return audit, fmt.Errorf("no auditor row names both the tree and the artifact (err=%v)", err)
	}
	switch bound := audit.AuditedBase(); bound {
	case "":
		return audit, errors.New("the audit row names no base")
	case base0:
		return audit, nil
	default:
		return audit, fmt.Errorf("the audited worktree stood on %s, not on the base %s the change was authored on", bound, base0)
	}
}

func (o *Orchestrator) gatesOnIntactTree(ctx context.Context, worktree, tree string) (map[string]string, map[string]ciparity.GateOutcome, bool) {
	gates, outcomes, gateMS, ok := retryGateSetOnEnv(func() (map[string]string, map[string]ciparity.GateOutcome, int64, bool) {
		return o.gatesOnceOnIntactTree(ctx, worktree, tree)
	})
	if rec := composedVerifyFrom(ctx); rec != nil {
		rec.ms, rec.ready = gateMS, true
	}
	if !ok {
		return nil, nil, false
	}
	return gates, outcomes, true
}

func (o *Orchestrator) gatesOnceOnIntactTree(ctx context.Context, worktree, tree string) (map[string]string, map[string]ciparity.GateOutcome, int64, bool) {
	fence := treefence.Begin(ctx, worktree, true)
	gates, outcomes, gateMS := o.runTimedGateSet(ctx, worktree)
	outcome := fence.End(ctx)
	if outcome.TakeErr != nil || outcome.RestoreErr != nil || len(outcome.Restored) > 0 {
		return nil, nil, gateMS, false
	}
	after, err := gitStdout(ctx, gitCapture, worktree, "write-tree")
	if err != nil || after != tree {
		return nil, nil, gateMS, false
	}
	return gates, outcomes, gateMS, true
}
