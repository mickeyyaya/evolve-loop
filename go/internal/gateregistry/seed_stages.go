package gateregistry

import (
	"slices"
	"strings"

	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/hostsentinel"
	"github.com/mickeyyaya/evolve-loop/go/internal/itemgatereview"
	"github.com/mickeyyaya/evolve-loop/go/internal/orchestrator"
	"github.com/mickeyyaya/evolve-loop/go/internal/phases/ship"
	"github.com/mickeyyaya/evolve-loop/go/internal/selfheal"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

type stageSeed struct {
	key       string
	signal    signalcenter.Code
	site      gatecontract.EmitSite
	fields    []string
	closure   []string
	promotion gatecontract.Promotion
}

var stageSeeds = []stageSeed{
	{key: "inbox.curator.stage"},
	{key: "inbox.curator.trailer.stage"},
	{key: "gc.remote_sweep.stage"},
	{
		key:     "gc.sentinel.hold.stage",
		signal:  hostsentinel.CodeWouldHold,
		site:    gatecontract.EmitSite{Path: "internal/hostsentinel/signals.go", Func: "WouldHold", Ref: "CodeWouldHold"},
		fields:  []string{"would_hold", "free_bytes", "floor_bytes"},
		closure: []string{"internal/hostsentinel"},
	},
	{
		key:     "gc.sentinel.release.stage",
		signal:  hostsentinel.CodeWouldRelease,
		site:    gatecontract.EmitSite{Path: "internal/hostsentinel/signals.go", Func: "WouldRelease", Ref: "CodeWouldRelease"},
		fields:  []string{"scopes", "free_bytes", "cache_bytes"},
		closure: []string{"internal/hostsentinel"},
	},
	{key: "pr.merge_window.stage"},
	{key: "workflow.findings_repair.code-review.stage"},
	{key: "workflow.convergence.stage"},
	{
		key:     "workflow.convergence.audit_rereview.stage",
		signal:  core.CodeAuditRereviewShadow,
		site:    gatecontract.EmitSite{Path: "internal/core/audit_rereview.go", Func: "emitAuditRereviewShadow", Ref: "CodeAuditRereviewShadow"},
		fields:  []string{"stage", "round", "hunks", "late", "would_file", "would_block", "reworded", "filed", "verdict"},
		closure: []string{"internal/convergence"},
	},
	{
		key:     core.StageKeyRetryLadder,
		signal:  core.CodeLadderDecision,
		site:    gatecontract.EmitSite{Path: "internal/core/retry_ladder.go", Func: "emitLadderDecision", Ref: "CodeLadderDecision"},
		fields:  []string{"next", "action", "fingerprint", "tier"},
		closure: []string{"internal/retryladder"},
	},
	{key: "workflow.retry_ladder.audit_fix.stage"},
	{key: "workflow.repair.fixability.stage"},
	{key: "workflow.cycle_spend.stage", signal: "CYCLE_SPEND_SHADOW", closure: []string{"internal/cyclespend"}},
	{key: "workflow.builder_selfcheck.stage"},
	{key: "workflow.supersede.stage"},
	{
		key:     "workflow.item_gate.spec.stage",
		signal:  itemgatereview.CodeSpecGate,
		site:    gatecontract.EmitSite{Path: "internal/itemgatereview/signals.go", Func: "emitSpecDecision", Ref: "CodeSpecGate"},
		fields:  []string{"stage", "item", "would_send_back", "sent_back", "reasons", "item_found", "acceptance_lines", "interface_entries"},
		closure: []string{"internal/itemgate"},
	},
	{
		key:     "workflow.item_gate.size.stage",
		signal:  itemgatereview.CodeSizeGate,
		site:    gatecontract.EmitSite{Path: "internal/itemgatereview/signals.go", Func: "emitSizeDecision", Ref: "CodeSizeGate"},
		fields:  []string{"stage", "item", "would_send_back", "sent_back", "reasons", "declared_files", "size_source", "cap"},
		closure: []string{"internal/itemgate"},
	},
	{key: "swarm.stage"},
	{key: "failure_disposition.stage"},
	{key: "merge_gate.stage"},
	{key: "parallel_evaluate.stage", signal: "PARALLEL_EVALUATE_SHADOW"},
	{key: "catalog.refresh_stage"},
	{key: "docs_floor.stage"},
	{key: "docs_floor.ste_stage"},
	{key: "comment_floor.stage"},
	{
		key:     "comment_floor.history_stage",
		signal:  core.CodeCommentHistoryShadow,
		site:    gatecontract.EmitSite{Path: "internal/core/history_floor.go", Func: "emitHistoryShadow", Ref: "CodeCommentHistoryShadow"},
		fields:  []string{"cycle", "count", "entries"},
		closure: []string{"internal/commentaudit"},
	},
	{
		key:     ship.StageKeyHeldProposals,
		signal:  ship.CodeHoldShadow,
		site:    gatecontract.EmitSite{Path: "internal/phases/ship/held_proposal_gate.go", Func: "emitShadow", Ref: "CodeHoldShadow"},
		fields:  []string{"cycle", "tree", "reasons"},
		closure: []string{"internal/heldproposal"},
	},
	{key: "cover_changed.stage"},
	{key: "retrospectives.stage"},
	{key: "integrity.stage"},
	{key: "fleet.budget.stage"},
	{key: "fleet.orchestrator.stage"},
	{key: "fleet.integration.stage"},
	{
		key:     "fleet.orchestrator.window.adaptive.stage",
		signal:  orchestrator.CodeHostPressure,
		site:    gatecontract.EmitSite{Path: "internal/orchestrator/host_pressure.go", Func: "HostPressure", Ref: "CodeHostPressure"},
		fields:  []string{"old", "new", "sized", "cause", "stage", "applied", "cpus", "load1", "load_per_core", "mem_available_pct", "swap_used_mb", "score"},
		closure: []string{"internal/hostpressure"},
	},
	{
		key:     "fleet.orchestrator.continuous.stage",
		signal:  orchestrator.CodeRotation,
		site:    gatecontract.EmitSite{Path: "internal/orchestrator/rotation.go", Func: "recordRotation", Ref: "CodeRotation"},
		fields:  []string{"pool", "stage", "applied", "would_rotate", "would_free", "rule", "cause", "live_sum", "width", "integration", "first_enforce_pool", "deferred"},
		closure: []string{"internal/poolrotation"},
	},
	{key: "audit_cascade.stage", signal: "AUDIT_CASCADE_SHADOW", closure: []string{"internal/auditcascade"}},
	{key: "isolation.i2.stage"},
	{key: "isolation.i3.stage"},
	{key: "isolation.i5.stage"},
	{key: "isolation.i7.stage"},
	{key: "isolation.i8.stage"},
	{key: "isolation.i15.stage"},
	{key: "isolation.context.stage"},
	{key: "isolation.dispatch_requests.stage"},
	{key: "isolation.inbox_requests.stage"},
	{key: "healing.detector.stage"},
	{key: "healing.orchestrator.stage"},
	{key: "healing.validator.stage"},
	{key: "healing.live_reaction.stage"},
	{
		key:    "boundary.ratchet_merge.stage",
		signal: signalcenter.CodeCLIRatchetMergeDecision,
		site:   gatecontract.EmitSite{Path: "cmd/evolve/cmd_boundary_ratchet_record.go", Func: "emitRatchetRecordDecision", Ref: "CodeCLIRatchetMergeDecision"},
		fields: []string{"stage", "pr", "head", "decision", "reason", "head_gate", "content_gate", "scans", "skipped_push", "candidate"},
	},
	{
		key:     "resume.identity.stage",
		signal:  core.CodeResumeIdentityShadow,
		site:    gatecontract.EmitSite{Path: "internal/core/resume_identity.go", Func: "emitResumeIdentityShadow", Ref: "CodeResumeIdentityShadow"},
		fields:  []string{"stage", "parts", "recorded", "current"},
		closure: []string{"internal/cycleidentity"},
	},
	{
		key:    "healing.repair_cycle.stage",
		signal: selfheal.CodeRepairRouted,
		site:   gatecontract.EmitSite{Path: "internal/selfheal/repair_item.go", Func: "repairRouted", Ref: "CodeRepairRouted"},
		fields: []string{"stage", "tier", "would_route", "would_refuse_audit"},
	},
	{
		key:       treeidentity.StageKey,
		signal:    core.CodeIdenticalRebaseShadow,
		site:      gatecontract.EmitSite{Path: "internal/core/identity_carry_forward.go", Func: "emitIdenticalRebaseShadow", Ref: "CodeIdenticalRebaseShadow"},
		fields:    []string{"stage", "would_skip", "tree_proof", "scan_scope", "gap_path", "change_paths", "outcome", "resolution", "gates", "recheck_ms", "red_keys"},
		closure:   []string{"internal/treeidentity"},
		promotion: gatecontract.Promotion{MinDecisions: 70},
	},
	{
		key:    "gates.floor_guard_tier.stage",
		signal: core.CodeFloorGuardTierShadow,
		site:   gatecontract.EmitSite{Path: "internal/core/fast_guard_floor.go", Func: "emitFloorGuardShadow", Ref: "CodeFloorGuardTierShadow"},
		fields: []string{"stage", "would_refuse", "outcome", "cause", "caller", "elapsed_ms"},
	},
}

func StageEntries() []gatecontract.Entry {
	seeds := slices.Concat(stageSeeds, outsideSchemaStageSeeds)
	entries := make([]gatecontract.Entry, 0, len(seeds))
	for _, seed := range seeds {
		entries = append(entries, seed.entry())
	}
	return entries
}

func (s stageSeed) entry() gatecontract.Entry {
	shadow := &gatecontract.Shadow{
		PolicyKey:     s.key,
		Signal:        s.signal,
		Fields:        append([]string(nil), s.fields...),
		Closure:       append([]string(nil), s.closure...),
		PolicySubtree: subtreeOf(s.key),
		Promotion:     s.promotion,
	}
	if s.site != (gatecontract.EmitSite{}) {
		shadow.EmitSites = []gatecontract.EmitSite{s.site}
	}
	return gatecontract.Entry{Name: s.key, Kind: gatecontract.KindStageFeature, Shadow: shadow}
}

func subtreeOf(key string) string {
	cut := strings.LastIndex(key, ".")
	if cut < 0 {
		return key
	}
	return key[:cut]
}
