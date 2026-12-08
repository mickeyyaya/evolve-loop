package core

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

type identicalTrees struct {
	base0, tree0, base1, tree1 string
}

type identicalRebaseCase struct {
	stage    config.Stage
	proof    treeidentity.Proof
	decision treeidentity.Decision
	trees    identicalTrees
}

func WithPackSelectionDigest(digest func(changed []string) string) Option {
	return func(o *Orchestrator) {
		o.packSelectionDigest = digest
	}
}

func (o *Orchestrator) PackSelectionWired() bool { return o.packSelectionDigest != nil }

func (o *Orchestrator) recheckAndDecide(ctx context.Context, cycle int, cs CycleState, projectRoot string, trees identicalTrees) (map[string]string, map[string]ciparity.GateOutcome, bool) {
	worktree := cs.ActiveWorktree
	kase, shadowed := o.identicalRebaseCase(ctx, cs.WorkspacePath, worktree, trees)
	site := WithRecheckSite(ctx, RecheckSite{ProjectRoot: projectRoot, Cycle: cycle, AuditedBase: trees.base0})
	gates, outcomes, ok := o.gatesOnIntactTree(site, worktree, trees.tree1)
	if ok && shadowed {
		green := ciparity.MissingComposedGates(gates) == nil
		o.emitIdenticalRebaseShadow(cycle, cs.RunID, kase.fields(outcomes, gates, green))
	}
	return gates, outcomes, ok
}

func (o *Orchestrator) identicalRebaseCase(ctx context.Context, workspace, worktree string, trees identicalTrees) (identicalRebaseCase, bool) {
	stage := o.cfg.IdenticalRebase
	if stage != config.StageShadow && stage != config.StageEnforce {
		return identicalRebaseCase{}, false
	}
	proof := treeidentity.Prove(ctx, treeidentity.Git(gitCapture), worktree, trees.base0, trees.tree0, trees.base1, trees.tree1)
	guards := o.guardsOn(workspace, trees.tree0, proof.ChangePaths)
	return identicalRebaseCase{stage: stage, proof: proof, decision: treeidentity.Decide(proof, true, guards), trees: trees}, true
}

func (o *Orchestrator) guardsOn(workspace, tree0 string, changed []string) treeidentity.GuardVerdict {
	key, _ := NewTreeKey(tree0)
	selection := ""
	if o.packSelectionDigest != nil {
		selection = o.packSelectionDigest(changed)
	}
	if GuardsGreenOn(workspace, key, selection) {
		return treeidentity.GuardGreen
	}
	return treeidentity.GuardUnjudged
}

func (c identicalRebaseCase) fields(outcomes map[string]ciparity.GateOutcome, statuses map[string]string, green bool) map[string]string {
	fields := map[string]string{
		"stage":         c.stage.String(),
		"would_skip":    strconv.FormatBool(c.decision.WouldSkip),
		"guards":        c.decision.Guards.String(),
		"tree_proof":    c.decision.TreeProof,
		"scan_scope":    c.decision.ScanScope,
		"gap_path":      c.decision.GapPath,
		"audited_base":  c.trees.base0,
		"audited_tree":  c.trees.tree0,
		"git_head":      c.trees.base1,
		"composed_tree": c.trees.tree1,
		"expected_tree": c.proof.Expected,
		"change_paths":  strconv.Itoa(len(c.proof.ChangePaths)),
		"main_paths":    strconv.Itoa(c.proof.MainPaths),
		"outcome":       treeidentity.OutcomeGreen,
		"resolution":    treeidentity.ResolutionNone,
		"gates":         gateStatusList(statuses),
		"red_keys":      redKeyList(outcomes),
		"red_package":   redPackageList(outcomes),
	}
	if !green {
		fields["outcome"] = treeidentity.OutcomeRed
		if c.decision.WouldSkip {
			fields["resolution"] = treeidentity.ResolutionUnresolved
		}
		if missing := ciparity.MissingComposedGates(statuses); len(missing) > 0 {
			fields["gate_class"] = composedGateClass(missing, outcomes)
		}
	}
	var total, cpuTotal int64
	for _, gate := range ciparity.RequiredComposedGates {
		ms, cpu := outcomes[gate].Elapsed.Milliseconds(), outcomes[gate].CPU.Milliseconds()
		fields["ms_"+gate] = strconv.FormatInt(ms, 10)
		fields["cpu_"+gate] = strconv.FormatInt(cpu, 10)
		total += ms
		cpuTotal += cpu
	}
	fields["recheck_ms"] = strconv.FormatInt(total, 10)
	fields["recheck_cpu_ms"] = strconv.FormatInt(cpuTotal, 10)
	return fields
}

func gateStatusList(statuses map[string]string) string {
	parts := make([]string, 0, len(ciparity.RequiredComposedGates))
	for _, gate := range ciparity.RequiredComposedGates {
		parts = append(parts, gate+"="+statuses[gate])
	}
	return strings.Join(parts, ",")
}

func redPackageList(outcomes map[string]ciparity.GateOutcome) string {
	var pkgs []string
	for _, gate := range ciparity.RequiredComposedGates {
		for _, p := range outcomes[gate].Reds.Packages {
			if !slices.Contains(pkgs, p) {
				pkgs = append(pkgs, p)
			}
		}
	}
	return boundedTail(strings.Join(pkgs, ","), signalcenter.MaxLineBytes/4)
}

func redKeyList(outcomes map[string]ciparity.GateOutcome) string {
	var keys []string
	for _, gate := range ciparity.RequiredComposedGates {
		for _, k := range outcomes[gate].Reds.Keys {
			keys = append(keys, k.Package+"."+k.Test)
		}
	}
	return boundedTail(strings.Join(keys, ","), signalcenter.MaxLineBytes/4)
}
