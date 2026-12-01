package core

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclespend"
	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
	"github.com/mickeyyaya/evolve-loop/go/internal/gatecontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/llmcalls"
	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/stageevidence"
)

func spendRun(t *testing.T, stage config.Stage, current Phase, opts ...Option) (*cycleRun, *[]signalcenter.Event) {
	t.Helper()
	ws := t.TempDir()
	ledger, err := os.ReadFile(filepath.Join("..", "cyclespend", "testdata", "cycle-2035", llmcalls.Filename))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{llmcalls.Filename: string(ledger), "triage-decision.json": `{"top_n":[{"id":"retro-minting-files-through-inbox-add-lane"}]}`}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(ws, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	wf := policy.Policy{}.WorkflowConfig()
	wf.CycleSpend.Stage = stage
	center, events := captureSignals()
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil), append([]Option{WithWorkflowConfig(wf), WithSignalCenter(center)}, opts...)...)
	cr := &cycleRun{o: o, req: CycleRequest{ProjectRoot: t.TempDir()}, cycle: 2035, current: current, cs: CycleState{CycleID: 2035, WorkspacePath: ws, AuditDispatches: 4},
		phaseTimings: []phaseTimingEntry{{Phase: string(current), Verdict: VerdictPASS}}}
	return cr, events
}

func TestCheckCycleSpend_Cycle2035AtEnforceStopsAndHandsOff(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageEnforce, PhaseBuild)
	cr.cs.ActiveWorktree = "/dev/cl-c2035-lane"
	cr.checkCycleSpend()
	if cr.scheduledNext != "" {
		t.Fatal("build has no legal edge to retro, so the stop waits for the audit boundary")
	}
	cr.current, cr.lastVerdict = PhaseAudit, VerdictPASS
	cr.checkCycleSpend()
	if cr.scheduledNext != "" {
		t.Fatal("a passing audit ships: the spend is already spent")
	}
	cr.lastVerdict = VerdictFAIL

	cr.checkCycleSpend()

	got := eventsWithCode(*events, CodeCycleSpendLimit)
	if cr.scheduledNext != PhaseRetro || cr.result.TerminationReason != CycleTerminationHandedOff {
		t.Fatalf("next %q termination %q, want a stop to retro and handed-off", cr.scheduledNext, cr.result.TerminationReason)
	}
	if len(got) != 2 || got[0].Fields["decision"] != cyclespend.ActionOver || got[0].Fields["phase"] != "build" || got[1].Fields["decision"] != cyclespend.ActionStop || got[1].Fields["phase"] != "audit" ||
		got[1].Fields["limit"] != cyclespend.LimitLLMMinutes || got[1].Fields["value"] != "160.1" || got[1].Fields["max"] != "90" || got[1].Fields["partial"] != "false" {
		t.Errorf("signals = %+v, want over at build, then stop at the failed audit on max_llm_minutes at 160.1 of 90", got)
	}
	d := cr.phaseTimings[0].Diagnostics
	if len(d) != 1 || d[0].Code != cyclestate.DiagCodeHandoffRoute || !strings.Contains(d[0].Message, "spend_limit: max_llm_minutes 160.1 of 90; salvage /dev/cl-c2035-lane") {
		t.Errorf("diagnostics = %+v, want the hand-off route with the spend limit and the salvage pointer", d)
	}
	cr.checkCycleSpend()
	if len(eventsWithCode(*events, CodeCycleSpendLimit)) != 2 {
		t.Error("a stopped cycle is not checked again")
	}
}

func TestCheckCycleSpend_AFixabilityHandoffOnTheSameAuditKeepsOneRoute(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageEnforce, PhaseAudit)
	cr.lastVerdict = VerdictFAIL
	cr.result.TerminationReason = CycleTerminationHandedOff
	cr.phaseTimings[0].Diagnostics = []Diagnostic{{Code: cyclestate.DiagCodeHandoffRoute, Message: "handed off: handoff_blocker"}}

	cr.checkCycleSpend()

	if len(cr.phaseTimings[0].Diagnostics) != 1 || cr.scheduledNext != PhaseRetro || len(eventsWithCode(*events, CodeCycleSpendLimit)) != 1 {
		t.Errorf("diagnostics %+v next %q; want the one fixability route, retro and the stop signal", cr.phaseTimings[0].Diagnostics, cr.scheduledNext)
	}
}

func TestCheckCycleSpend_ShadowRecordsWouldStopOnceAndChangesNoFlow(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageShadow, PhaseAudit)

	cr.lastVerdict = VerdictFAIL
	cr.checkCycleSpend()
	cr.checkCycleSpend()

	got := eventsWithCode(*events, CodeCycleSpendLimit)
	if cr.scheduledNext != "" || cr.result.TerminationReason != "" || len(got) != 1 || got[0].Fields["decision"] != cyclespend.ActionWouldStop {
		t.Errorf("shadow: next %q, signals %+v; want one would_stop and no flow change", cr.scheduledNext, got)
	}
}

func spendDecisions(events []signalcenter.Event) []string {
	var out []string
	for _, e := range eventsWithCode(events, CodeCycleSpendLimit) {
		out = append(out, e.Fields[cyclespend.FieldDecision]+"@"+e.Fields["phase"])
	}
	return out
}

func TestCheckCycleSpend_ShadowMarksTheStopPointAndNotTheOver(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageShadow, PhaseBuild)
	cr.lastVerdict = VerdictPASS
	cr.checkCycleSpend()
	cr.current, cr.lastVerdict = PhaseAudit, VerdictPASS
	cr.checkCycleSpend()
	cr.lastVerdict = VerdictFAIL
	cr.checkCycleSpend()
	cr.checkCycleSpend()
	cr.current, cr.lastVerdict = PhaseBuild, VerdictPASS
	cr.checkCycleSpend()
	cr.current, cr.lastVerdict = PhaseAudit, VerdictFAIL
	cr.checkCycleSpend()

	got := spendDecisions(*events)
	if len(got) != 2 || got[0] != "over@build" || got[1] != "would_stop@audit" {
		t.Errorf("decisions = %v, want over at the build boundary and one would_stop at the first failed audit", got)
	}
}

func TestCheckCycleSpend_ShadowOverWithNoFailedAuditEmitsOverOnlyAndNoChainRecord(t *testing.T) {
	t.Parallel()
	rec, _, opt := stageRig()
	cr, events := spendRun(t, config.StageShadow, PhaseAudit, opt)
	cr.o.beginStageSession(cr.cycle)
	cr.lastVerdict = VerdictPASS

	cr.checkCycleSpend()

	got := eventsWithCode(*events, CodeCycleSpendLimit)
	if len(got) != 1 || got[0].Fields["decision"] != cyclespend.ActionOver || got[0].Fields["would_stop"] != "" || len(rec.records) != 0 {
		t.Errorf("signals %+v records %+v, want one over with no would_stop and no chain record", got, rec.records)
	}
}

func TestCheckCycleSpend_TheStopPointCarriesTheSpendAndWritesOneChainRecordAtBothStages(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		stage    config.Stage
		decision string
	}{{config.StageShadow, cyclespend.ActionWouldStop}, {config.StageEnforce, cyclespend.ActionStop}} {
		rec, _, opt := stageRig()
		cr, events := spendRun(t, tc.stage, PhaseAudit, opt)
		cr.o.beginStageSession(cr.cycle)
		cr.lastVerdict = VerdictFAIL

		cr.checkCycleSpend()
		cr.checkCycleSpend()

		got := eventsWithCode(*events, CodeCycleSpendLimit)
		if len(got) != 1 || len(rec.records) != 1 || rec.records[0].key != StageKeyCycleSpend {
			t.Fatalf("%s: signals %+v records %+v, want one signal and one record under %s", tc.stage, got, rec.records, StageKeyCycleSpend)
		}
		f := rec.records[0].fields
		spend, err := cyclespend.Read(cr.cs.WorkspacePath)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"stage": tc.stage.String(), "decision": tc.decision, "would_stop": "true", "llm_minutes": strconv.FormatFloat(spend.LLMMinutes(), 'f', 1, 64), "audit_rounds": "4",
			"fresh_tokens":      strconv.FormatInt(spend.FreshTokens, 10),
			"cache_read_tokens": strconv.FormatInt(spend.CacheReadTokens, 10),
			"unmeasured_calls":  strconv.Itoa(spend.UnmeasuredCalls),
		}
		for k, v := range want {
			signalWant := v
			if k == "unmeasured_calls" {
				signalWant = ""
			}
			if f[k] != v || got[0].Fields[k] != signalWant {
				t.Errorf("%s: field %s record %q signal %q, want %q and %q", tc.stage, k, f[k], got[0].Fields[k], v, signalWant)
			}
		}
		if got[0].Fields["truncated"] != "" {
			t.Errorf("%s: signal fields %v were truncated", tc.stage, got[0].Fields)
		}
		if f["fresh_tokens"] == "0" || f["cache_read_tokens"] == "0" {
			t.Errorf("%s: record %v holds no token spend", tc.stage, f)
		}
	}
}

func TestCheckCycleSpend_OnlyAFailedAuditIsAStopPointAtEnforce(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageEnforce, PhaseAudit)
	cr.lastVerdict = VerdictWARN

	cr.checkCycleSpend()

	got := spendDecisions(*events)
	if len(got) != 1 || got[0] != "over@audit" || cr.scheduledNext != "" || cr.result.TerminationReason == CycleTerminationHandedOff {
		t.Errorf("decisions %v next %q reason %q, want one over and no retro for a WARN audit", got, cr.scheduledNext, cr.result.TerminationReason)
	}
}

func TestCheckCycleSpend_AShadowStopPointThenAShipIsOneFalseStop(t *testing.T) {
	t.Parallel()
	rec, sealer, opt := stageRig()
	cr, _ := spendRun(t, config.StageShadow, PhaseAudit, opt)
	session := cr.o.beginStageSession(cr.cycle)
	cr.lastVerdict = VerdictFAIL
	cr.checkCycleSpend()

	session.finish(context.Background(), nil, true, VerdictPASS)

	const version = "v1"
	var records []stageevidence.Record
	for i, r := range rec.records {
		records = append(records, stageevidence.Record{ID: cr.cycle, Key: r.key, Version: version, Kind: stageevidence.KindDecision, Seq: i + 1, Fields: r.fields})
	}
	outcome := stageevidence.Outcome{Scope: stageevidence.ScopeCycle, ID: cr.cycle, Shipped: sealer.requests[0].in.Shipped}
	scored := stageevidence.Score(stageevidence.Chain{Records: records, Outcomes: []stageevidence.Outcome{outcome}}, version, gatecontract.Promotion{}, stageevidence.DefaultScorer())
	if scored.Decisions != 1 || scored.FalseStops != 1 {
		t.Errorf("decisions %d false stops %d, want one decision and one false stop", scored.Decisions, scored.FalseStops)
	}
}

func TestCheckCycleSpend_ShadowSchedulesTheSamePhasesAsOff(t *testing.T) {
	t.Parallel()
	steps := []struct {
		current Phase
		verdict string
	}{{PhaseBuild, VerdictPASS}, {PhaseAudit, VerdictPASS}, {PhaseAudit, VerdictFAIL}, {PhaseAudit, VerdictFAIL}}
	off, _ := spendRun(t, config.StageOff, PhaseBuild)
	shadow, _ := spendRun(t, config.StageShadow, PhaseBuild)
	for _, s := range steps {
		for _, cr := range []*cycleRun{off, shadow} {
			cr.current, cr.lastVerdict = s.current, s.verdict
			cr.checkCycleSpend()
		}
		if off.scheduledNext != shadow.scheduledNext || off.result.FinalVerdict != shadow.result.FinalVerdict || off.result.TerminationReason != shadow.result.TerminationReason {
			t.Fatalf("after %s %s: off next %q, shadow next %q, want the same flow", s.current, s.verdict, off.scheduledNext, shadow.scheduledNext)
		}
	}
}

func TestCheckCycleSpend_NoCheckOffOrUnderTheLimitOrAtTheEnd(t *testing.T) {
	t.Parallel()
	off, offEvents := spendRun(t, config.StageOff, PhaseBuild)
	under, underEvents := spendRun(t, config.StageEnforce, PhaseBuild)
	under.o.workflowConfig.CycleSpend.Limits = cyclespend.Limits{MaxLLMMinutes: 600, MaxFreshTokens: 20_000_000, MaxCacheReadTokens: 500_000_000, MaxAuditRounds: 4}
	retro, retroEvents := spendRun(t, config.StageEnforce, PhaseRetro)
	ship, shipEvents := spendRun(t, config.StageEnforce, PhaseShip)

	for _, cr := range []*cycleRun{off, under, retro, ship} {
		cr.lastVerdict = VerdictFAIL
		cr.checkCycleSpend()
		if cr.scheduledNext != "" {
			t.Errorf("phase %s: scheduled %q, want no stop when off, under the limits, or at retro or ship", cr.current, cr.scheduledNext)
		}
	}
	if len(*offEvents)+len(*underEvents)+len(*retroEvents)+len(*shipEvents) != 0 {
		t.Errorf("signals = %d %d %d %d, want none", len(*offEvents), len(*underEvents), len(*retroEvents), len(*shipEvents))
	}
}

func TestRecordAndBranch_ChecksTheCycleSpendAtEachBoundary(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageShadow, PhaseScout)

	if _, err := cr.recordAndBranch(PhaseTriage, dispatchResult{resp: PhaseResponse{Verdict: VerdictPASS}, attemptCount: 1}); err != nil {
		t.Fatal(err)
	}

	if got := eventsWithCode(*events, CodeCycleSpendLimit); len(got) != 1 {
		t.Errorf("signals = %+v, want the spend check of the boundary", got)
	}
}

func TestCheckCycleSpend_AnUnreadableLedgerWarnsAndChecksTheRest(t *testing.T) {
	t.Parallel()
	cr, events := spendRun(t, config.StageShadow, PhaseBuild)
	var stderr strings.Builder
	cr.o.stderr = &stderr
	path := filepath.Join(cr.cs.WorkspacePath, llmcalls.Filename)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	cr.checkCycleSpend()

	got := eventsWithCode(*events, CodeCycleSpendLimit)
	if !strings.Contains(stderr.String(), "WARN cycle spend") || len(got) != 1 || got[0].Fields["partial"] != "true" || got[0].Fields["limit"] != cyclespend.LimitAuditRounds {
		t.Errorf("stderr = %q, signals %+v; want a WARN and a partial judgement on the audit rounds", stderr.String(), got)
	}
}
