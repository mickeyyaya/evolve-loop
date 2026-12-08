package core

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/treeidentity"
)

type shadowRun struct {
	next      Phase
	records   []stageRecord
	events    []signalcenter.Event
	gateCalls int
}

func (h *carryHarness) routeAtStage(t *testing.T, stage config.Stage, rows ...LedgerEntry) shadowRun {
	t.Helper()
	rec, _, stageOpt := stageRig()
	center := signalcenter.New()
	var run shadowRun
	center.Subscribe(func(e signalcenter.Event) {
		if e.Code == CodeIdenticalRebaseShadow {
			run.events = append(run.events, e)
		}
	})
	cfg := config.RoutingConfig{}
	cfg.IdenticalRebase = stage
	var sink injectedStderr
	if h.receipt != nil {
		if err := writeFloorReceipt(h.fx.workspace, FloorPackReceiptFile, *h.receipt); err != nil {
			t.Fatal(err)
		}
	}
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: rows}, buildRunners(nil),
		WithRouting(cfg, nil), stageOpt, WithSignalCenter(center), WithStderr(&sink),
		WithPackSelectionDigest(h.digest),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			run.gateCalls++
			return h.gates
		}),
		WithCompositionVerdictWriter(func(path string, in CompositionVerdictInput) error {
			h.written = append(h.written, in)
			return nil
		}),
	)
	o.beginStageSession(unwindCycle)
	cs := h.fx.cycleState()
	run.next, _ = o.routeRebasedExplanation(context.Background(), h.fx.root, unwindCycle, &cs)
	run.records = rec.records
	return run
}

func timedGates(ms map[string]int) map[string]ciparity.GateOutcome {
	out := allComposedGatesPass()
	for gate, v := range ms {
		o := out[gate]
		o.Elapsed = time.Duration(v) * time.Millisecond
		o.CPU = 2 * o.Elapsed
		out[gate] = o
	}
	return out
}

func TestIdentityCarry_ShadowRunsTheGatesAndRecordsTheDecision(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	h.gates = timedGates(map[string]int{"compile": 1000, "test": 2000, "acs": 300, "apicover": 40})
	tree1 := h.fx.git("write-tree")
	h.greenGuards(t)

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if run.next != PhaseShip || run.gateCalls != 1 || len(h.written) != 1 {
		t.Fatalf("route=%s gates=%d records=%d, want Ship after one run of the gates and the carry record: shadow changes no route", run.next, run.gateCalls, len(h.written))
	}
	if len(run.records) != 1 || run.records[0].key != treeidentity.StageKey {
		t.Fatalf("stage records = %+v, want one decision under %s", run.records, treeidentity.StageKey)
	}
	f := run.records[0].fields
	want := map[string]string{
		"stage": "shadow", "would_skip": "true", "guards": "green", "tree_proof": "identical", "scan_scope": "covered", "gap_path": "",
		"audited_base": h.fx.base, "audited_tree": h.fx.auditedTree, "git_head": h.fx.newBase, "composed_tree": tree1, "expected_tree": tree1,
		"change_paths": "2", "main_paths": "1", "outcome": "green", "resolution": "none", "red_keys": "",
		"gates":      "compile=pass,test=pass,acs=pass,apicover=pass",
		"ms_compile": "1000", "ms_test": "2000", "ms_acs": "300", "ms_apicover": "40", "recheck_ms": "3340",
		"cpu_compile": "2000", "cpu_test": "4000", "cpu_acs": "600", "cpu_apicover": "80", "recheck_cpu_ms": "6680",
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("field %s = %q, want %q", k, f[k], v)
		}
	}
	if len(run.events) != 1 {
		t.Fatalf("signals = %+v, want one %s", run.events, CodeIdenticalRebaseShadow)
	}
	sig := run.events[0].Fields
	if _, cut := sig["truncated"]; cut || len(sig) != signalcenter.MaxFields || sig["recheck_cpu_ms"] != "6680" {
		t.Errorf("signal fields = %v: the center keeps %d fields, so the signal names the triage subset and the chain record the rest", sig, signalcenter.MaxFields)
	}
	for k, v := range sig {
		if f[k] != v {
			t.Errorf("signal field %s = %q, the chain record has %q", k, v, f[k])
		}
	}
}

func TestIdentityCarry_ARedGateStillDeclinesAndTheDecisionIsAnUnresolvedRed(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	h.gates["test"] = ciparity.GateOutcome{Status: "fail", Tail: "FAIL", Elapsed: 5 * time.Second, Reds: baseattr.Reds{Keys: []baseattr.Key{{Package: "internal/a", Test: "TestX"}, {Package: "internal/b", Test: "TestY"}}}}
	h.greenGuards(t)

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if run.next != PhaseAudit || len(h.written) != 0 {
		t.Fatalf("route=%s records=%d, want Audit and no carry record: a red gate at shadow declines as today", run.next, len(h.written))
	}
	if len(run.records) != 1 {
		t.Fatalf("stage records = %+v, want exactly one decision", run.records)
	}
	f := run.records[0].fields
	if f["outcome"] != "red" || f["resolution"] != "unresolved" || f["would_skip"] != "true" || f["gates"] != "compile=pass,test=fail,acs=pass,apicover=pass" {
		t.Errorf("fields = %v, want a red would-skip decision, unresolved until slice 2", f)
	}
	if f["red_keys"] != "internal/a.TestX,internal/b.TestY" || f["recheck_ms"] != "5000" {
		t.Errorf("red_keys=%q recheck_ms=%q", f["red_keys"], f["recheck_ms"])
	}
	if treeidentity.Classify(f) != treeidentity.ClassEscape {
		t.Errorf("the scorer class of an unresolved red is %q, want escape", treeidentity.Classify(f))
	}
}

func TestIdentityCarry_OffKeepsTheFlowAndRecordsNothing(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)

	run := h.routeAtStage(t, config.StageOff, h.auditRow())

	if run.next != PhaseShip || run.gateCalls != 1 || len(run.records) != 0 || len(run.events) != 0 {
		t.Fatalf("route=%s gates=%d records=%d signals=%d, want the flow of today with no evidence at off", run.next, run.gateCalls, len(run.records), len(run.events))
	}
}

func TestIdentityCarry_EnforceStillRunsTheGatesBeforeSlice3(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)

	run := h.routeAtStage(t, config.StageEnforce, h.auditRow())

	if run.next != PhaseShip || run.gateCalls != 1 || len(run.records) != 1 || run.records[0].fields["stage"] != "enforce" {
		t.Fatalf("route=%s gates=%d records=%+v, want the gates to run and the stage named enforce: no actor exists yet", run.next, run.gateCalls, run.records)
	}
}

func TestIdentityCarry_AScopeGapIsRecordedWithItsPath(t *testing.T) {
	t.Parallel()
	fx := newCommittedLane(t, "go/data.json", func(write func(rel, body string)) { write("go/data.json", "{}\n") }, addPeerFile)
	fx.git("rebase", "-q", "main")
	fx.git("reset", "-q", "--soft", fx.newBase)
	h := &carryHarness{fx: fx, gates: allComposedGatesPass()}

	run := h.routeAtStage(t, config.StageShadow, h.auditRow())

	if len(run.records) != 1 {
		t.Fatalf("records = %+v", run.records)
	}
	f := run.records[0].fields
	if f["would_skip"] != "false" || f["scan_scope"] != "gap" || f["gap_path"] != "go/data.json" || f["tree_proof"] != "identical" {
		t.Errorf("fields = %v, want a kept decision naming go/data.json", f)
	}
	if treeidentity.Classify(f) != treeidentity.ClassKept || run.next != PhaseShip {
		t.Errorf("class %q route %s, want kept and Ship", treeidentity.Classify(f), run.next)
	}
}

func TestIdentityCarry_TheDecisionSignalIsRegisteredUnderTheOrchestrator(t *testing.T) {
	t.Parallel()
	mod, ok := signalcenter.IsRegistered(CodeIdenticalRebaseShadow)
	if !ok || mod != signalcenter.ModuleOrchestrator || !strings.HasPrefix(string(CodeIdenticalRebaseShadow), "ORCHESTRATOR_") {
		t.Fatalf("IsRegistered = (%q, %v)", mod, ok)
	}
}
