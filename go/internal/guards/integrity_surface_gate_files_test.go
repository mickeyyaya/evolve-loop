package guards

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

var protectedGateFiles = []struct {
	path  string
	class GuaranteeClass
}{
	{"go/internal/flagregistry/registry_table.go", AuditVerdictGuarantee},
	{"go/internal/flagregistry/registry_ceiling_test.go", AuditVerdictGuarantee},
	{"knowledge-base/research/flag-campaign-plan.json", AuditVerdictGuarantee},
	{".claude/settings.json", GuardGuarantee},
	{".evolve/policy.json", PolicyGuarantee},
	{"go/internal/core/workspace_guard.go", GuardGuarantee},
	{"go/internal/core/activating_fields_guard_test.go", GuardGuarantee},
	{"go/internal/core/orchestrator_guard_test.go", GuardGuarantee},
	{"go/internal/core/phase_advisor_guard_test.go", GuardGuarantee},
	{"go/internal/core/flow_span_guard_test.go", GuardGuarantee},
	{"go/internal/core/ledger_runid_writers_guard_test.go", GuardGuarantee},
	{"go/internal/phases/ship/binary_staging_guard.go", GuardGuarantee},
	{"go/internal/phases/ship/binary_staging_guard_test.go", GuardGuarantee},
	{"go/internal/phases/ship/committed_doc_guard.go", GuardGuarantee},
	{"go/internal/phases/ship/committed_doc_guard_test.go", GuardGuarantee},
	{"go/internal/phases/ship/foreign_predicate_guard.go", GuardGuarantee},
	{"go/internal/phases/ship/foreign_predicate_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/driver_tmux_submitverify_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/integration_wait_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/sandbox_fakes_guard_test.go", GuardGuarantee},
	{"go/internal/sysexec/command_guard_test.go", GuardGuarantee},
	{"go/internal/sysexec/llm_launch_guard_test.go", GuardGuarantee},
	{"go/internal/sysexec/llm_runner_guard_test.go", GuardGuarantee},
	{"go/internal/orchestrator/guard_test.go", GuardGuarantee},
	{"go/internal/promptboundary/guard_test.go", GuardGuarantee},
	{"go/test/structure/nopoll_guard_test.go", GuardGuarantee},
	{"go/internal/core/disposition_gate.go", GateGuarantee},
	{"go/internal/core/disposition_gate_test.go", GateGuarantee},
	{"go/internal/core/guard_denial.go", GuardGuarantee},
	{"go/internal/core/guard_denial_test.go", GuardGuarantee},
	{"go/internal/bridge/guard_refused_launch_test.go", GuardGuarantee},
	{"go/internal/llmroute/guard_refused_tiering_test.go", GuardGuarantee},
	{"go/internal/phases/runner/guard_denial_journey_test.go", GuardGuarantee},
	{"go/cmd/evolve/cmd_guard_signals.go", GuardGuarantee},
	{"go/internal/core/build_explanation_handoff.go", GateGuarantee},
	{"go/internal/core/build_floor_reviewer.go", GateGuarantee},
	{"go/internal/core/floor_lists_base.go", GateGuarantee},
	{"go/internal/core/floor_lists_base_test.go", GateGuarantee},
	{"go/internal/core/floor_lists_regression.go", GateGuarantee},
	{"go/internal/core/floor_lists_regression_test.go", GateGuarantee},
	{"go/internal/core/cover_changed_floor.go", GateGuarantee},
	{"go/internal/profiles/gate_inputs_realtree_test.go", GuardGuarantee},
	{"go/internal/profiles/gate_inputs_protected_realtree_test.go", GuardGuarantee},
	{"go/internal/core/ste_floor.go", GateGuarantee},
	{"go/internal/stelint/added.go", GateGuarantee},
	{"go/internal/core/build_explanation_floor_test.go", GateGuarantee},
	{"go/internal/core/reviewer.go", GateGuarantee},
	{"go/internal/core/tdd_predicate_floor.go", GateGuarantee},
	{"go/internal/testdup/testdup.go", GateGuarantee},
	{"go/internal/repocontract/testdup_gate_realtree_test.go", GateGuarantee},
	{"go/internal/core/orchestrator.go", AuditVerdictGuarantee},
	{"go/internal/core/cyclerun.go", AuditVerdictGuarantee},
	{"go/internal/core/cyclerun_dispatch.go", AuditVerdictGuarantee},
	{"go/internal/core/cyclerun_review.go", AuditVerdictGuarantee},
	{"go/internal/core/cyclerun_postreview.go", AuditVerdictGuarantee},
	{"go/internal/core/leak_recovery.go", GateGuarantee},
	{"go/internal/core/leak_ownership.go", GateGuarantee},
	{"go/internal/core/cyclerun_remediate.go", AuditVerdictGuarantee},
	{"go/internal/core/continuation_ancestor_predicates.go", AuditVerdictGuarantee},
	{"go/internal/core/evaluate_batch.go", AuditVerdictGuarantee},
	{"go/internal/core/failure_learning.go", AuditVerdictGuarantee},
	{"go/internal/core/errors.go", GateGuarantee},
	{"go/internal/core/failure_diag.go", GateGuarantee},
	{"go/cmd/evolve/cmd_cycle_config.go", GateGuarantee},
	{"go/internal/phases/audit/defect_ledger.go", AuditVerdictGuarantee},
	{"go/internal/phases/audit/ciparity.go", GateGuarantee},
	{"go/internal/subagent/run.go", LedgerGuarantee},
	{"go/internal/core/ship_recovery.go", GateGuarantee},
	{"go/internal/core/main_red_park.go", GateGuarantee},
	{"go/internal/integration/stopgate.go", GateGuarantee},
	{"go/internal/core/resume_execution.go", AuditVerdictGuarantee},
	{"go/internal/core/resume_bootstrap.go", AuditVerdictGuarantee},
	{"go/internal/core/ports.go", SandboxGuarantee},
	{"go/internal/core/bridge_completion.go", GateGuarantee},
	{"go/internal/phases/runner/runner.go", SandboxGuarantee},
	{"go/internal/phases/runner/dispatch.go", SandboxGuarantee},
	{"go/internal/phases/runner/verdict_engine.go", AuditVerdictGuarantee},
	{"go/cmd/evolve/dispatch_gate.go", DispatchCredentialGuarantee},
	{"go/cmd/evolve/dispatch_gate_test.go", DispatchCredentialGuarantee},
	{"go/cmd/evolve/agent_classes_doc_test.go", DispatchCredentialGuarantee},
	{"go/internal/agentclass/table.go", DispatchCredentialGuarantee},
	{"go/internal/looppreflight/checks.go", SandboxGuarantee},
	{"go/internal/looppreflight/drivers.go", SandboxGuarantee},
	{"go/internal/preflight/preflight.go", SandboxGuarantee},
	{"go/internal/phases/audit/audit.go", AuditVerdictGuarantee},
	{"go/internal/phases/audit/classification.go", AuditVerdictGuarantee},
	{"go/internal/phases/retro/retro.go", AuditVerdictGuarantee},
	{"go/internal/phases/ship/native.go", GateGuarantee},
	{"go/internal/phases/ship/ship.go", GateGuarantee},
	{"go/internal/phases/ship/gitops.go", GateGuarantee},
	{"go/internal/phases/ship/gitops_landing.go", GateGuarantee},
	{"go/internal/phases/ship/landing_intent.go", GateGuarantee},
	{"go/internal/phases/audit/explanation_review_gate.go", AuditVerdictGuarantee},
	{"go/internal/phases/audit/solution_gate.go", GateGuarantee},
	{"go/internal/core/solution_floor.go", GateGuarantee},
	{"go/internal/phases/retro/explanation_review_gate.go", AuditVerdictGuarantee},
	{"go/internal/phases/ship/native_explanation_gate.go", GateGuarantee},
	{"agents/evolve-builder.md", InstructionGuarantee},
	{"agents/evolve-builder-reference.md", InstructionGuarantee},
	{"agents/evolve-auditor.md", AuditVerdictGuarantee},
	{"agents/evolve-auditor-reference.md", AuditVerdictGuarantee},
	{"agents/evolve-retrospective.md", InstructionGuarantee},
	{"agents/evolve-memo.md", InstructionGuarantee},
	{"schemas/handoff/build-report.schema.json", InstructionGuarantee},
	{"schemas/handoff/audit-report.schema.json", AuditVerdictGuarantee},
	{"schemas/handoff/retrospective-report.schema.json", InstructionGuarantee},
	{".evolve/profiles/builder.json", SandboxGuarantee},
	{".evolve/profiles/auditor.json", SandboxGuarantee},
	{"go/internal/core/build_handoff_floor.go", GateGuarantee},
	{"go/internal/core/phase_bindings_selfcheck.go", GateGuarantee},
	{"go/internal/core/blocker_proof.go", GateGuarantee},
	{"go/internal/core/build_blocker_exit.go", GateGuarantee},
	{"go/internal/core/floor_blocker_notes.go", GateGuarantee},
	{"go/internal/addedtests/budget.go", GateGuarantee},
	{"go/internal/inboxrank/weightsort_ban_test.go", GuardGuarantee},
	{"agents/evolve-code-reviewer.md", AuditVerdictGuarantee},
	{".evolve/profiles/code-reviewer.json", SandboxGuarantee},
	{"go/internal/router/code_review_pin_test.go", GuardGuarantee},
	{"go/internal/guards/integrity_surface.go", ManifestGuarantee},
	{"go/internal/bridge/sandbox_paths.go", SandboxGuarantee},
	{"go/internal/bridge/sandbox_wrap.go", SandboxGuarantee},
	{"go/internal/bridge/sandbox_terminal.go", SandboxGuarantee},
	{"go/internal/bridge/read_isolation.go", SandboxGuarantee},
	{"go/internal/bridge/protected_write.go", SandboxGuarantee},
	{"go/internal/bridge/no_nested_agency.go", SandboxGuarantee},
	{"go/internal/bridge/dispatch_credential.go", DispatchCredentialGuarantee},
	{"go/internal/bridge/hermetic_env.go", SandboxGuarantee},
	{"go/internal/bridge/context_access.go", SandboxGuarantee},
	{"go/internal/bridge/launch.go", SandboxGuarantee},
	{"go/internal/bridge/launch_llm.go", SandboxGuarantee},
	{"go/internal/bridge/driver_tmux_boot.go", SandboxGuarantee},
	{"go/internal/policy/core.go", PolicyGuarantee},
	{"go/internal/policy/strict_keys.go", PolicyGuarantee},
	{"go/internal/core/statemachine.go", PhaseOrderGuarantee},
	{"go/internal/committedset/lanepin_guard_forms_test.go", GuardGuarantee},
	{"go/internal/committedset/lanepin_reader_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/dispatch_signal_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/realtmux_sender_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/resolve_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/selfmatch_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/selfmatch_guard_prefilter_test.go", GuardGuarantee},
	{"go/internal/bridge/tmux_own_server_guard_test.go", GuardGuarantee},
	{"go/internal/bridge/driver_claudep.go", SandboxGuarantee},
	{"go/internal/bridge/driver_claudetmux.go", SandboxGuarantee},
	{"go/internal/bridge/driver_codextmux.go", SandboxGuarantee},
	{"go/internal/bridge/driver_tmux_prepare.go", SandboxGuarantee},
	{"go/internal/bridge/manifest.go", SandboxGuarantee},
	{"go/internal/bridge/dispatch_reap.go", GuardGuarantee},
	{"go/internal/phaseobserver/phaseobserver.go", GuardGuarantee},
	{"go/internal/inboxbatch/consoleroute.go", GuardGuarantee},
	{"go/internal/inboxmover/inboxmover.go", GuardGuarantee},
	{"go/internal/inboxmover/lifecycle/lifecycle.go", GuardGuarantee},
	{"go/internal/inboxmover/lifecycle/claim.go", GuardGuarantee},
	{"go/internal/inboxmover/lifecycle/route.go", GuardGuarantee},
	{"go/internal/inboxmover/lifecycle/edit.go", GuardGuarantee},
	{"go/internal/phases/ship/held_proposal_gate.go", GateGuarantee},
	{"go/cmd/evolve/cmd_landing.go", GateGuarantee},
	{"go/internal/heldaudit/", GateGuarantee},
	{"go/cmd/evolve/held_audit_wiring.go", GateGuarantee},
	{"go/internal/phases/ship/held_audit_dispatch.go", GateGuarantee},
	{"go/internal/gatecontract/", GateGuarantee},
	{"go/internal/gateregistry/", GateGuarantee},
	{"go/internal/testdup/", GateGuarantee},
	{"go/internal/sizeratchet/", GateGuarantee},
	{"go/internal/rawgitratchet/", GateGuarantee},
	{"go/internal/testrefs/testrefs.go", GateGuarantee},
	{"go/internal/testrefs/testrefs_test.go", GateGuarantee},
	{"go/internal/docrefs/", GateGuarantee},
	{"go/internal/docmd/", GateGuarantee},
	{"go/internal/emptytests/", GateGuarantee},
	{"go/internal/baseattr/", GateGuarantee},
	{"go/internal/mainstop/", GateGuarantee},
	{"go/internal/core/base_red_floor.go", GateGuarantee},
	{"go/internal/core/repo_contract_floor.go", GateGuarantee},
	{"go/internal/repocontract/repocontract.go", GateGuarantee},
	{"go/internal/phases/ship/main_red_stop.go", GateGuarantee},
	{"go/internal/phases/ship/main_red_ci.go", GateGuarantee},
	{"go/internal/phases/ship/base_red.go", GateGuarantee},
	{"go/internal/phases/ship/repocontract.go", GateGuarantee},
	{"go/internal/policy/held_proposals.go", PolicyGuarantee},
	{"go/test/journeys/journeys.json", GateGuarantee},
	{"go/test/journeys/journeys_test.go", GateGuarantee},
	{"go/internal/journeys/assess.go", GateGuarantee},
	{"go/internal/phases/ship/fixjourney.go", GateGuarantee},
	{"go/internal/phases/ship/fixjourney_test.go", GateGuarantee},
	{"go/internal/bridge/driver_claudecloud_test.go", GuardGuarantee},
	{"go/cmd/evolve/cmd_cycle_resume_concurrent_test.go", GuardGuarantee},
	{"go/internal/orchestrator/family_holds_test.go", GuardGuarantee},
	{"go/internal/cli/agentcmd/agent_verdict_fence_test.go", GuardGuarantee},
}

var freedByTheNarrowFence = []string{
	"go/internal/bridge/engine.go",
	"go/internal/bridge/driver_codex.go",
	"go/internal/bridge/autorespond.go",
	"go/internal/bridge/channel/supervisor.go",
	"go/internal/bridge/launchoutcome/classify.go",
	"go/internal/core/advisor/advisor.go",
	"go/internal/core/phase_advisor.go",
	"go/internal/core/carryover/carryover.go",
	"go/internal/core/continuation_stamp.go",
	"go/internal/core/resume.go",
	"go/internal/core/phase.go",
	"go/internal/inboxmover/lifecycle/absorb.go",
	"go/internal/inboxmover/lifecycle/file.go",
	"go/internal/loopwave/admission.go",
	"go/internal/loopchain/loopchain.go",
	"go/internal/config/config.go",
	"go/internal/observerengine/observerengine.go",
	"go/internal/textcap/textcap.go",
}

func TestProtectedGateFiles_EachKeepsItsEntryAndItsClass(t *testing.T) {
	for _, f := range protectedGateFiles {
		if !IsProtectedSurface(f.path) {
			t.Errorf("gate file %s lost its protected-surface entry; it enforces a %s guarantee (ADR-0157)", f.path, f.class)
		}
		if got := ClassOf(f.path); got != f.class {
			t.Errorf("gate file %s has class %q, want %q", f.path, got, f.class)
		}
	}
}

var absentGateFileOnPurpose = map[string]string{
	"knowledge-base/research/flag-campaign-plan.json": "the pre-refactor fragment list keeps this entry, and the file is outside the tree",
}

func TestProtectedGateFiles_EachExistsInTheTree(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for _, f := range protectedGateFiles {
		if absentGateFileOnPurpose[f.path] != "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f.path))); err != nil {
			t.Errorf("protected gate file %s is absent (%v); a stale entry protects nothing, so remove it or fix the path", f.path, err)
		}
	}
}

func TestGuaranteeClasses_EveryManifestEntryNamesOneOfTheTenClasses(t *testing.T) {
	classes := GuaranteeClasses()
	if len(classes) != 10 {
		t.Fatalf("GuaranteeClasses() has %d classes, want the 10 classes of ADR-0157", len(classes))
	}
	for _, e := range ProtectedSurfaceManifest {
		if !slices.Contains(classes, e.Class) {
			t.Errorf("entry %s has class %q, which is not a guarantee class of ADR-0157", e.Fragment, e.Class)
		}
	}
}

func TestNarrowFence_FreedFilesAreLaneWork(t *testing.T) {
	for _, p := range freedByTheNarrowFence {
		if IsProtectedScope(p) {
			t.Errorf("%s is protected again; ADR-0157 frees it because it holds no gate, so a new fence needs a new decision", p)
		}
	}
}

func TestClassOf_TheLongestFragmentNamesTheClassAndAnUnlistedPathHasNone(t *testing.T) {
	if got := ClassOf("go/internal/guards/integrity_surface.go"); got != ManifestGuarantee {
		t.Errorf("ClassOf(the manifest file) = %q, want %q from its own row and not from a shorter row", got, ManifestGuarantee)
	}
	if got := ClassOf("GO/internal/gateclass/"); got != GateGuarantee {
		t.Errorf("ClassOf(a directory in another case) = %q, want %q", got, GateGuarantee)
	}
	if got := ClassOf("docs/readme.md"); got != "" {
		t.Errorf("ClassOf(an unlisted path) = %q, want no class", got)
	}
}
