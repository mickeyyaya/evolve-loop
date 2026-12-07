package core

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	escalatedSubject = "task-past-three-blocks"
	otherSubject     = "task-with-no-record"
)

func isEscalationCode(c signalcenter.Code) bool {
	return c == CodeConvergenceRedesign || c == CodeConvergenceToOperator
}

type blockedSubjectRun struct {
	convergenceRun
	workspace string
}

func (r blockedSubjectRun) escalations() []signalcenter.Event {
	var got []signalcenter.Event
	for _, e := range r.signals {
		if isEscalationCode(e.Code) {
			got = append(got, e)
		}
	}
	return got
}

func (r blockedSubjectRun) flowCodes() []signalcenter.Code {
	var got []signalcenter.Code
	for _, e := range r.signals {
		if e.Code != CodeConvergenceRung && !isEscalationCode(e.Code) {
			got = append(got, e.Code)
		}
	}
	return got
}

func runAuditRepairAt(t *testing.T, stage string, laneSubject string, counts map[string]cyclestate.BlockCount) blockedSubjectRun {
	t.Helper()
	ws := twoRoundFixture(t)
	if laneSubject != "" {
		materializeLaneScope(ws, laneSubject, "goal")
	}
	wf := convergenceWorkflow(stage, 3)
	center, events := captureSignals()
	store := &fakeStorage{state: State{BlockCounts: counts}}
	o := NewOrchestrator(store, &fakeLedger{}, buildRunners(nil), WithWorkflowConfig(wf), WithSignalCenter(center), WithStderr(&bytes.Buffer{}))
	next, reason, _ := o.decideAfterAuditFail(CycleState{CycleID: 2142, WorkspacePath: ws, AuditDispatches: 2, AuditRepairAttempts: 1})
	return blockedSubjectRun{convergenceRun: convergenceRun{next: next, reason: reason, signals: *events}, workspace: ws}
}

func recordFor(subject string, blocks, redesigns int) map[string]cyclestate.BlockCount {
	return map[string]cyclestate.BlockCount{subject: {Blocks: blocks, Redesigns: redesigns}}
}

func wantAuditRepairParts(workspace, impact, cause, nextStep string) signalcenter.SixParts {
	return signalcenter.SixParts{
		Operation: "audit-repair: convergence decision",
		Item:      "subject " + escalatedSubject + ", 4 blocks",
		Cause:     cause,
		Evidence:  "audit-report.md in " + workspace + " and blockCounts[" + escalatedSubject + "] in .evolve/state.json",
		Impact:    impact,
		NextStep:  nextStep,
	}
}

const (
	redesignCause      = "the subject has 4 blocks, past the limit of 3, and the findings of round 1 are still open at the blocking bar"
	toOperatorCause    = "the subject has 4 blocks after 1 redesign, past the limit of 3 again, and the findings of round 1 are still open at the blocking bar"
	redesignNextStep   = "Console: write a design card for the subject and run the architecture review before any new code (ADR-0126 decision 15)"
	toOperatorNextStep = "Operator: decide the subject; no second automatic redesign runs (ADR-0126 decision 15)"
	shadowRepairImpact = "informational: stage shadow, the repair flow does not change"
	enforceStopImpact  = "blocked: stage enforce, the audit repair stops and the subject leaves the repair loop"
)

func TestEscalation_TheTwoCodesAreRegisteredUnderTheConvergenceModuleWithTheirFields(t *testing.T) {
	t.Parallel()

	docs := map[signalcenter.Code]string{}
	for _, cd := range signalcenter.RegisteredCodes()[signalcenter.ModuleConvergence] {
		docs[cd.Code] = cd.Doc
	}
	for _, code := range []signalcenter.Code{CodeConvergenceRedesign, CodeConvergenceToOperator} {
		if owner, ok := signalcenter.IsRegistered(code); !ok || owner != signalcenter.ModuleConvergence {
			t.Errorf("%s: owner %q registered %v, want the convergence module", code, owner, ok)
		}
		for _, field := range []string{"entry", "stage", "subject", "blocks"} {
			if !strings.Contains(docs[code], field) {
				t.Errorf("%s doc %q does not name field %q", code, docs[code], field)
			}
		}
	}
	if CodeConvergenceRedesign != "CONVERGENCE_REDESIGN" || CodeConvergenceToOperator != "CONVERGENCE_TO_OPERATOR" {
		t.Errorf("code names = %q and %q, want CONVERGENCE_REDESIGN and CONVERGENCE_TO_OPERATOR", CodeConvergenceRedesign, CodeConvergenceToOperator)
	}
}

func TestEscalation_AuditRepairWiring_APastThreeSubjectReachesTheRedesignSignalThroughTheRepairDecision(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "shadow", escalatedSubject, recordFor(escalatedSubject, 4, 0))

	events := r.escalations()
	if len(events) != 1 || events[0].Code != CodeConvergenceRedesign {
		t.Fatalf("escalation signals = %+v, want exactly one %s", events, CodeConvergenceRedesign)
	}
	e := events[0]
	wantFields := map[string]string{"entry": "audit-repair", "stage": "shadow", "subject": escalatedSubject, "blocks": "4"}
	for k, v := range wantFields {
		if e.Fields[k] != v {
			t.Errorf("field %s = %q, want %q (fields %+v)", k, e.Fields[k], v, e.Fields)
		}
	}
	if e.Cycle != 2142 || e.Phase != string(PhaseAudit) || e.Module != signalcenter.ModuleConvergence || e.Severity != signalcenter.SeverityWarn {
		t.Errorf("event identity = cycle %d phase %q module %q severity %s, want cycle 2142, audit, convergence, WARN", e.Cycle, e.Phase, e.Module, e.Severity)
	}
	requireOneRung(t, r.convergenceRun, map[string]string{"stage": "shadow", "action": "Redesign", "rung": "3"})
}

func TestEscalation_AtShadowTheRepairFlowDoesNotChangeAndTheSignalFires(t *testing.T) {
	t.Parallel()

	escalated := runAuditRepairAt(t, "shadow", escalatedSubject, recordFor(escalatedSubject, 4, 0))
	baseline := runAuditRepairAt(t, "shadow", escalatedSubject, nil)

	if len(escalated.escalations()) != 1 {
		t.Fatalf("the signal did not fire at shadow: %+v", escalated.signals)
	}
	if escalated.next != PhaseTDD || !strings.HasPrefix(escalated.reason, auditRepairReasonPrefix) {
		t.Fatalf("shadow must keep the envelope's grant: next %s reason %q", escalated.next, escalated.reason)
	}
	if escalated.next != baseline.next || escalated.reason != baseline.reason {
		t.Errorf("shadow flow depends on the block count: escalated (%s, %q) vs baseline (%s, %q)", escalated.next, escalated.reason, baseline.next, baseline.reason)
	}
	if !reflect.DeepEqual(escalated.flowCodes(), baseline.flowCodes()) {
		t.Errorf("shadow flow signals changed: %v vs %v", escalated.flowCodes(), baseline.flowCodes())
	}
	if !reflect.DeepEqual(escalated.flowCodes(), []signalcenter.Code{CodeAuditRepairGranted}) {
		t.Errorf("flow signals = %v, want only the unchanged repair grant", escalated.flowCodes())
	}
}

func TestEscalation_AtEnforceThePastThreeSubjectStopsTheRepairAndNamesTheDecision(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "enforce", escalatedSubject, recordFor(escalatedSubject, 4, 0))

	if r.next != PhaseRetro || !strings.HasPrefix(r.reason, auditDeclineReasonPrefix) {
		t.Fatalf("enforce Redesign must end the repair: next %s reason %q", r.next, r.reason)
	}
	if !strings.Contains(strings.ToLower(r.reason), "convergence") || !strings.Contains(r.reason, "Redesign") {
		t.Errorf("the decline reason must name the convergence decision Redesign: %q", r.reason)
	}
	if !reflect.DeepEqual(r.flowCodes(), []signalcenter.Code{CodeAuditRepairDeclined}) {
		t.Errorf("flow signals = %v, want the decline", r.flowCodes())
	}
	if len(r.escalations()) != 1 || r.escalations()[0].Fields["stage"] != "enforce" {
		t.Errorf("escalation signals = %+v, want one at stage enforce", r.escalations())
	}
}

func TestEscalation_ASecondCountPastThreeFiresToOperatorAndNoSecondRedesign(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "enforce", escalatedSubject, recordFor(escalatedSubject, 4, 1))

	events := r.escalations()
	if len(events) != 1 || events[0].Code != CodeConvergenceToOperator {
		t.Fatalf("escalation signals = %+v, want exactly one %s and no %s", events, CodeConvergenceToOperator, CodeConvergenceRedesign)
	}
	if r.next != PhaseRetro || !strings.Contains(r.reason, "ToOperator") {
		t.Errorf("enforce ToOperator must end the repair and name the decision: next %s reason %q", r.next, r.reason)
	}
}

func TestEscalation_NoSignalWhenTheCountIsNotPastThreeOrNoSubjectIsKnown(t *testing.T) {
	t.Parallel()

	cases := map[string]blockedSubjectRun{
		"three blocks":                    runAuditRepairAt(t, "shadow", escalatedSubject, recordFor(escalatedSubject, 3, 0)),
		"no record":                       runAuditRepairAt(t, "shadow", escalatedSubject, nil),
		"record of another subject":       runAuditRepairAt(t, "shadow", otherSubject, recordFor(escalatedSubject, 9, 0)),
		"no lane scope names the subject": runAuditRepairAt(t, "shadow", "", recordFor(escalatedSubject, 9, 0)),
		"no stage":                        runAuditRepairAt(t, "", escalatedSubject, recordFor(escalatedSubject, 9, 0)),
	}
	for name, r := range cases {
		if events := r.escalations(); len(events) != 0 {
			t.Errorf("%s: escalation signals = %+v, want none", name, events)
		}
	}
}

func TestEscalation_TheRedesignSignalReadsWithTheWholeSixPartTextAtShadow(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "shadow", escalatedSubject, recordFor(escalatedSubject, 4, 0))

	events := r.escalations()
	if len(events) != 1 {
		t.Fatalf("escalation signals = %+v, want one", events)
	}
	want := wantAuditRepairParts(r.workspace, shadowRepairImpact, redesignCause, redesignNextStep)
	if err := signalcenter.CompareSixParts(events[0].Reason, want); err != nil {
		t.Errorf("signal text = %q: %v", events[0].Reason, err)
	}
}

func TestEscalation_TheRedesignSignalReadsWithTheWholeSixPartTextAtEnforce(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "enforce", escalatedSubject, recordFor(escalatedSubject, 4, 0))

	events := r.escalations()
	if len(events) != 1 {
		t.Fatalf("escalation signals = %+v, want one", events)
	}
	want := wantAuditRepairParts(r.workspace, enforceStopImpact, redesignCause, redesignNextStep)
	if err := signalcenter.CompareSixParts(events[0].Reason, want); err != nil {
		t.Errorf("signal text = %q: %v", events[0].Reason, err)
	}
}

func TestEscalation_TheToOperatorSignalReadsWithTheWholeSixPartText(t *testing.T) {
	t.Parallel()

	r := runAuditRepairAt(t, "enforce", escalatedSubject, recordFor(escalatedSubject, 4, 1))

	events := r.escalations()
	if len(events) != 1 {
		t.Fatalf("escalation signals = %+v, want one", events)
	}
	want := wantAuditRepairParts(r.workspace, enforceStopImpact, toOperatorCause, toOperatorNextStep)
	if err := signalcenter.CompareSixParts(events[0].Reason, want); err != nil {
		t.Errorf("signal text = %q: %v", events[0].Reason, err)
	}
}
