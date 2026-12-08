//go:build acs

package cycle2852

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/deliverable"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/phasespec"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/pkg/acsassert"
)

const (
	decisionFile          = "debug-decision.json"
	decisionWithoutAction = `{"rationale":"only a rationale"}`
	proseDecision         = "RESHIP because the push raced\n"
	validDecision         = `{"action":"RESHIP","rerun_phase":"","fix_applied":"","root_cause":"push race","rationale":"a relaunch wins"}`
	legacyReasoning       = `{"action":"BLOCK","root_cause":"config","reasoning":"operator must fix"}`
	phaseWithoutContract  = "ghost-phase"
	failOpenCode          = "GATE_CONTRACT_FAIL_OPEN"
	rejectedCode          = "GATE_CONTRACT_REJECTED"
	verifiedCode          = "GATE_CONTRACT_VERIFIED"
)

func workspaceWith(t *testing.T, content string) string {
	t.Helper()
	ws := t.TempDir()
	if content == "" {
		return ws
	}
	if err := os.WriteFile(filepath.Join(ws, decisionFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func verifyDebugger(t *testing.T, decision string) deliverable.Result {
	t.Helper()
	res, err := deliverable.Verify("debugger", phasecontract.Roots{Workspace: workspaceWith(t, decision)})
	if err != nil {
		t.Fatalf("RED: the debugger gate cannot decide, it returns %v (the fail-open path)", err)
	}
	return res
}

func hasViolation(res deliverable.Result, code, mentioning string) bool {
	for _, v := range res.Violations {
		if v.Code == code && strings.Contains(v.Message, mentioning) {
			return true
		}
	}
	return false
}

func recordSignals(c *signalcenter.Center) *[]signalcenter.Event {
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

func reviewDebugger(t *testing.T, decision string) (core.ReviewResult, []signalcenter.Event) {
	t.Helper()
	center := signalcenter.New()
	got := recordSignals(center)
	r := deliverable.NewReviewerStage(config.StageEnforce, config.StageOff, deliverable.WithSignals(center))
	res := r.Review(context.Background(), core.ReviewInput{
		Phase: "debugger", Workspace: workspaceWith(t, decision), ProjectRoot: acsassert.SetupTempProject(t),
	})
	return res, *got
}

func catalogWith(t *testing.T, specs ...phasespec.PhaseSpec) phasespec.Catalog {
	t.Helper()
	cat, problems := phasespec.Catalog{}.Merge(specs)
	if len(problems) > 0 {
		t.Fatalf("catalog merge: %v", problems)
	}
	return cat
}

var catalogConstructors = map[string]func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer{
	"NewReviewerWithCatalog": func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer {
		return deliverable.NewReviewerWithCatalog(config.StageEnforce, cat, deliverable.WithSignals(c))
	},
	"NewReviewerWithCatalogStage": func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer {
		return deliverable.NewReviewerWithCatalogStage(config.StageEnforce, cat, config.StageOff, deliverable.WithSignals(c))
	},
	"NewReviewerWithCatalogStageReportSize": func(cat phasespec.Catalog, c *signalcenter.Center) core.DeliverableReviewer {
		return deliverable.NewReviewerWithCatalogStageReportSize(config.StageEnforce, cat, config.StageOff, config.StageOff, 0, deliverable.WithSignals(c))
	},
}

func TestC2852_001_DebuggerHasARegisteredJSONContract(t *testing.T) {
	c, ok := phasecontract.For("debugger")
	if !ok {
		t.Fatal("RED: phasecontract.For(debugger) has no contract, so the gate fails open with " + failOpenCode)
	}
	if c.ArtifactName != decisionFile {
		t.Errorf("debugger contract artifact = %q, want %q", c.ArtifactName, decisionFile)
	}
	if c.Kind != phasecontract.KindJSON {
		t.Errorf("debugger contract kind = %d, want JSON (%d)", c.Kind, phasecontract.KindJSON)
	}
	if !hasKey(c.RequiredKeys, "action") {
		t.Errorf("debugger contract required keys = %v, want to include action", c.RequiredKeys)
	}
}

func hasKey(keys []string, want string) bool {
	for _, k := range keys {
		if k == want {
			return true
		}
	}
	return false
}

func TestC2852_002_DebuggerDecisionWithoutRequiredKeyFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, decisionWithoutAction)
	if res.OK {
		t.Fatalf("a decision with no action must fail the debugger gate: %+v", res)
	}
	if !hasViolation(res, deliverable.CodeMissingKey, "action") {
		t.Errorf("want a missing_key violation naming action, got %+v", res.Violations)
	}
}

func TestC2852_003_DebuggerDecisionThatIsNotJSONFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, proseDecision)
	if res.OK {
		t.Fatalf("a prose decision must fail the debugger gate: %+v", res)
	}
	if !hasViolation(res, deliverable.CodeInvalidJSON, "") {
		t.Errorf("want an invalid_json violation, got %+v", res.Violations)
	}
}

func TestC2852_004_AbsentDebuggerDecisionFailsTheGate(t *testing.T) {
	res := verifyDebugger(t, "")
	if res.OK {
		t.Fatalf("an absent %s must fail the debugger gate: %+v", decisionFile, res)
	}
	if !hasViolation(res, deliverable.CodeMissingArtifact, decisionFile) {
		t.Errorf("want a missing_artifact violation naming %s, got %+v", decisionFile, res.Violations)
	}
}

func TestC2852_005_DecisionsTheDebuggerPhaseAcceptsPassTheGate(t *testing.T) {
	for name, decision := range map[string]string{"current": validDecision, "legacy-reasoning-alias": legacyReasoning} {
		t.Run(name, func(t *testing.T) {
			res := verifyDebugger(t, decision)
			if !res.OK {
				t.Fatalf("a decision the debugger phase accepts must pass the gate: %+v", res.Violations)
			}
		})
	}
}

func TestC2852_006_EnforceReviewerBlocksABadDebuggerDecisionInsteadOfFailingOpen(t *testing.T) {
	res, events := reviewDebugger(t, decisionWithoutAction)
	for _, e := range events {
		if e.Code == failOpenCode {
			t.Fatalf("RED: the debugger gate failed open: %s", e.Reason)
		}
	}
	if res.Approve {
		t.Errorf("enforce must block a debugger decision missing its action: %+v", res)
	}
	if len(events) != 1 || events[0].Code != rejectedCode {
		t.Errorf("want exactly one %s, got %+v", rejectedCode, events)
	}
}

func TestC2852_007_EnforceReviewerVerifiesAValidDebuggerDecision(t *testing.T) {
	res, events := reviewDebugger(t, validDecision)
	if !res.Approve {
		t.Fatalf("a valid decision must be approved: %+v", res)
	}
	if len(events) != 1 || events[0].Code != verifiedCode {
		t.Errorf("want exactly one %s, got %+v", verifiedCode, events)
	}
}

func TestC2852_008_PhaseWithoutAContractIsReportedOnceAtRegistrationNotAsAPass(t *testing.T) {
	cat := catalogWith(t, phasespec.PhaseSpec{Name: phaseWithoutContract, Kind: "command"})
	if _, ok := phasecontract.NewCatalogResolver(cat.Get).Resolve(phaseWithoutContract); ok {
		t.Fatalf("precondition: %s must have no resolvable contract", phaseWithoutContract)
	}
	for name, construct := range catalogConstructors {
		t.Run(name, func(t *testing.T) {
			center := signalcenter.New()
			got := recordSignals(center)
			r := construct(cat, center)

			atRegistration := eventsForPhase(*got, phaseWithoutContract)
			if len(atRegistration) != 1 {
				t.Fatalf("RED: want exactly one registration-time report for %s, got %d: %+v", phaseWithoutContract, len(atRegistration), atRegistration)
			}
			e := atRegistration[0]
			if e.Kind == signalcenter.KindGatePassed {
				t.Errorf("a phase without a contract must not be reported as a pass: %+v", e)
			}
			if e.Severity != signalcenter.SeverityWarn || e.Module != signalcenter.ModuleGateContract {
				t.Errorf("want a WARN from module %q, got %+v", signalcenter.ModuleGateContract, e)
			}

			projectRoot := acsassert.SetupTempProject(t)
			for i := 0; i < 2; i++ {
				r.Review(context.Background(), core.ReviewInput{Phase: phaseWithoutContract, Workspace: t.TempDir(), ProjectRoot: projectRoot})
			}
			for _, later := range eventsForPhase(*got, phaseWithoutContract)[1:] {
				if later.Code != failOpenCode {
					t.Errorf("only the runtime %s may follow the one registration report: %+v", failOpenCode, later)
				}
			}
		})
	}
}

func TestC2852_009_PhasesThatResolveAContractProduceNoRegistrationReport(t *testing.T) {
	cat := catalogWith(t, phasespec.PhaseSpec{Name: "debugger"}, phasespec.PhaseSpec{Name: "custom-llm-phase", Kind: "llm"})
	for name, construct := range catalogConstructors {
		t.Run(name, func(t *testing.T) {
			center := signalcenter.New()
			got := recordSignals(center)
			construct(cat, center)
			if len(*got) != 0 {
				t.Fatalf("phases that resolve a contract must not be reported at registration: %+v", *got)
			}
		})
	}
}
