//go:build acs

package cycle2824

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/deliverable"
	"github.com/mickeyyaya/evolve-loop/go/internal/kerneltest"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasespec"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	decisionFile        = "debug-decision.json"
	decisionWithoutKeys = `{"rationale":"only a rationale"}`
	validDecision       = `{"action":"RESHIP","rerun_phase":"","fix_applied":"","root_cause":"push race","rationale":"a relaunch wins"}`
	legacyReasoning     = `{"action":"BLOCK","root_cause":"config","reasoning":"operator must fix"}`
	unregisteredPhase   = "ghost-phase"
)

func workspaceWith(t *testing.T, name, content string) string {
	t.Helper()
	ws := t.TempDir()
	if content == "" {
		return ws
	}
	if err := os.WriteFile(filepath.Join(ws, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func verifyDebugger(t *testing.T, decision string) deliverable.Result {
	t.Helper()
	res, err := deliverable.Verify("debugger", phasecontract.Roots{Workspace: workspaceWith(t, decisionFile, decision)})
	if err != nil {
		t.Fatalf("RED: the debugger gate cannot decide, it returns %v (fail-open path)", err)
	}
	return res
}

func violationCodes(res deliverable.Result) []string {
	codes := make([]string, 0, len(res.Violations))
	for _, v := range res.Violations {
		codes = append(codes, v.Code)
	}
	return codes
}

func hasViolation(res deliverable.Result, code, mentioning string) bool {
	for _, v := range res.Violations {
		if v.Code == code && strings.Contains(v.Message, mentioning) {
			return true
		}
	}
	return false
}

func observed(c *signalcenter.Center) *[]signalcenter.Event {
	got := &[]signalcenter.Event{}
	c.Subscribe(func(e signalcenter.Event) { *got = append(*got, e) })
	return got
}

func eventsForPhase(events []signalcenter.Event, phase string) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range events {
		if e.Phase == phase {
			out = append(out, e)
		}
	}
	return out
}

func TestC2824_001_DebuggerHasARegisteredJSONContract(t *testing.T) {
	c, ok := phasecontract.For("debugger")
	if !ok {
		t.Fatal("RED: phasecontract.For(debugger) has no contract — the gate fails open with GATE_CONTRACT_FAIL_OPEN")
	}
	if c.ArtifactName != decisionFile {
		t.Errorf("debugger contract artifact = %q, want %q (the file the debugger phase writes)", c.ArtifactName, decisionFile)
	}
	if c.Kind != phasecontract.KindJSON {
		t.Errorf("debugger contract kind = %d, want JSON (%d)", c.Kind, phasecontract.KindJSON)
	}
	if c.TopLevelJSONShape() != phasecontract.JSONShapeObject {
		t.Errorf("debugger contract shape = %s, want object", c.TopLevelJSONShape())
	}
}

func TestC2824_002_DebuggerDecisionMissingRequiredKeyFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, decisionWithoutKeys)
	if res.OK {
		t.Fatalf("a decision with no action must fail the debugger gate: %+v", res)
	}
	if !hasViolation(res, deliverable.CodeMissingKey, "action") {
		t.Errorf("want missing_key naming %q, got %v", "action", violationCodes(res))
	}
}

func TestC2824_003_DebuggerDecisionNotJSONFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, "RESHIP because the push raced\n")
	if res.OK {
		t.Fatalf("a prose decision must fail the debugger gate: %+v", res)
	}
	if !hasViolation(res, deliverable.CodeInvalidJSON, "") {
		t.Errorf("want invalid_json, got %v", violationCodes(res))
	}
}

func TestC2824_004_DebuggerMissingDecisionFileFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, "")
	if res.OK {
		t.Fatalf("an absent debug-decision.json must fail the debugger gate: %+v", res)
	}
	if !hasViolation(res, deliverable.CodeMissingArtifact, decisionFile) {
		t.Errorf("want missing_artifact naming %s, got %v", decisionFile, violationCodes(res))
	}
}

func TestC2824_005_ValidDebuggerDecisionsPassTheGate(t *testing.T) {
	for name, decision := range map[string]string{"current": validDecision, "legacy-reasoning-alias": legacyReasoning} {
		t.Run(name, func(t *testing.T) {
			res := verifyDebugger(t, decision)
			if !res.OK {
				t.Fatalf("a decision the debugger phase accepts must pass the gate: %+v", res.Violations)
			}
		})
	}
}

func debuggerReview(t *testing.T, decision string) (core.ReviewResult, []signalcenter.Event) {
	t.Helper()
	center := signalcenter.New()
	got := observed(center)
	projectRoot := t.TempDir()
	if err := os.MkdirAll(filepath.Join(projectRoot, ".evolve"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := deliverable.NewReviewerStage(config.StageEnforce, config.StageOff, deliverable.WithSignals(center))
	res := r.Review(context.Background(), core.ReviewInput{
		Phase:       "debugger",
		Workspace:   workspaceWith(t, decisionFile, decision),
		ProjectRoot: projectRoot,
	})
	return res, *got
}

func TestC2824_006_ReviewerBlocksABadDebuggerDecisionInsteadOfFailingOpen(t *testing.T) {
	res, events := debuggerReview(t, decisionWithoutKeys)
	for _, e := range events {
		if e.Code == "GATE_CONTRACT_FAIL_OPEN" {
			t.Fatalf("RED: the debugger gate failed open: %s", e.Reason)
		}
	}
	if res.Approve {
		t.Errorf("enforce must block a debugger decision missing its action: %+v", res)
	}
	if len(events) != 1 || events[0].Code != "GATE_CONTRACT_REJECTED" {
		t.Errorf("want one GATE_CONTRACT_REJECTED, got %+v", events)
	}
}

func TestC2824_007_ReviewerVerifiesAGoodDebuggerDecision(t *testing.T) {
	res, events := debuggerReview(t, validDecision)
	if !res.Approve {
		t.Fatalf("a valid decision must be approved: %+v", res)
	}
	if len(events) != 1 || events[0].Code != "GATE_CONTRACT_VERIFIED" {
		t.Errorf("want one GATE_CONTRACT_VERIFIED (not a fail-open), got %+v", events)
	}
}

func catalogWith(t *testing.T, specs ...phasespec.PhaseSpec) phasespec.Catalog {
	t.Helper()
	cat, problems := phasespec.Catalog{}.Merge(specs)
	if len(problems) > 0 {
		t.Fatalf("catalog merge: %v", problems)
	}
	return cat
}

type catalogConstructor func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer

var catalogConstructors = map[string]catalogConstructor{
	"NewReviewerWithCatalogStage": func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer {
		return deliverable.NewReviewerWithCatalogStage(config.StageEnforce, cat, config.StageOff, deliverable.WithSignals(c))
	},
	"NewReviewerWithCatalogStageReportSize": func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer {
		return deliverable.NewReviewerWithCatalogStageReportSize(config.StageEnforce, cat, config.StageOff, config.StageOff, 0, deliverable.WithSignals(c))
	},
}

func TestC2824_008_UnregisteredPhaseIsReportedOnceAtRegistration(t *testing.T) {
	cat := catalogWith(t, phasespec.PhaseSpec{Name: unregisteredPhase, Kind: "command"})
	if _, ok := phasecontract.NewCatalogResolver(cat.Get).Resolve(unregisteredPhase); ok {
		t.Fatalf("precondition: %s must have no resolvable contract", unregisteredPhase)
	}
	for name, construct := range catalogConstructors {
		t.Run(name, func(t *testing.T) {
			center := signalcenter.New()
			got := observed(center)
			r := construct(cat, center)

			atRegistration := eventsForPhase(*got, unregisteredPhase)
			if len(atRegistration) != 1 {
				t.Fatalf("RED: want exactly one registration-time report for %s, got %d: %+v", unregisteredPhase, len(atRegistration), atRegistration)
			}
			e := atRegistration[0]
			if e.Kind == signalcenter.KindGatePassed {
				t.Errorf("an unregistered phase must not be reported as a pass: %+v", e)
			}
			if e.Module != signalcenter.ModuleGateContract {
				t.Errorf("module = %q, want %q", e.Module, signalcenter.ModuleGateContract)
			}

			projectRoot := t.TempDir()
			if err := os.MkdirAll(filepath.Join(projectRoot, ".evolve"), 0o755); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				r.Review(context.Background(), core.ReviewInput{
					Phase: unregisteredPhase, Workspace: t.TempDir(), ProjectRoot: projectRoot,
				})
			}
			for _, e := range eventsForPhase(*got, unregisteredPhase)[1:] {
				if e.Kind != signalcenter.KindGatePassed {
					t.Errorf("only the runtime fail-open pass may follow the one registration report: %+v", e)
				}
			}
		})
	}
}

func TestC2824_009_RegisteredPhasesProduceNoRegistrationReport(t *testing.T) {
	cat := catalogWith(t,
		phasespec.PhaseSpec{Name: "debugger"},
		phasespec.PhaseSpec{Name: "custom-llm-phase", Kind: "llm"},
	)
	for name, construct := range catalogConstructors {
		t.Run(name, func(t *testing.T) {
			center := signalcenter.New()
			got := observed(center)
			construct(cat, center)
			if len(*got) != 0 {
				t.Fatalf("phases that resolve a contract must not be reported at registration: %+v", *got)
			}
		})
	}
}

func TestC2824_010_ShippedRegistryKeepsTheDebuggerRecoveryMap(t *testing.T) {
	spec, ok := kerneltest.Load(t).Catalog.Get("debugger")
	if !ok {
		t.Skip("the registry carries no debugger entry: builtinControlSpec supplies the recovery map (pinned by 011)")
	}
	if spec.BranchingStrategy != phasespec.BranchingSignal {
		t.Errorf("RED: registry debugger branching = %q, want %q", spec.BranchingStrategy, phasespec.BranchingSignal)
	}
	if spec.Recovery == nil {
		t.Fatal("RED: the registry debugger entry shadows builtinControlSpec and drops its recovery map")
	}
	for action, target := range map[string]string{"RESHIP": "ship", "RERUN_PHASE": "audit", "BLOCK": "end"} {
		if got := spec.Recovery.Targets[action]; got != target {
			t.Errorf("RED: registry debugger recovery[%s] = %q, want %q", action, got, target)
		}
	}
}

func TestC2824_011_CoreRecoveryTargetStillResolvesTheDebuggerFromTheShippedCatalog(t *testing.T) {
	moduleDir := acsassert.GoModuleDir(t)
	out, errOut, code, err := acsassert.SubprocessOutputIn(moduleDir, "go", "test", "-count=1", "-run", "^TestRecoveryTarget_ConfigDriven$", "./internal/core")
	if err != nil || code != 0 {
		t.Errorf("RED: TestRecoveryTarget_ConfigDriven fails with the registry change (exit %d, %v):\n%s%s", code, err, out, errOut)
	}
}
