package core

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	toolchainMissingTail = "# example.com/x/internal/core\n" +
		"fork/exec /opt/homebrew/Cellar/go/1.27.2/libexec/pkg/tool/darwin_arm64/compile: no such file or directory\n" +
		"FAIL\texample.com/x/internal/core [build failed]\n" +
		"make: *** [test] Error 1\n"
	coverToolMissingTail = "# example.com/x/internal/ship\n" +
		"fork/exec /opt/homebrew/Cellar/go/1.27.2/libexec/pkg/tool/darwin_arm64/cover: no such file or directory\n" +
		"FAIL\texample.com/x/internal/ship [build failed]\n"
	realCompileErrorTail = "# example.com/x/internal/core\n" +
		"internal/core/foo.go:12:3: undefined: missingSymbol\n" +
		"FAIL\texample.com/x/internal/core [build failed]\n" +
		"make: *** [test] Error 1\n"
	toolchainMissingBesideRealErrorTail = "# example.com/x/internal/core\n" +
		"fork/exec /opt/homebrew/Cellar/go/1.27.2/libexec/pkg/tool/darwin_arm64/compile: no such file or directory\n" +
		"internal/core/foo.go:12:3: undefined: missingSymbol\n" +
		"FAIL\texample.com/x/internal/core [build failed]\n"
	fixtureBinaryNotExecutableTail = "fork/exec ./testdata/prog: permission denied\n" +
		"FAIL\texample.com/x/internal/core [build failed]\n"
	failingTestTail = "--- FAIL: TestSomething (0.00s)\n    something_test.go:9: got 1, want 2\nFAIL\nFAIL\texample.com/x/internal/core\t0.01s\n"
)

func failedGate(cause, tail string) ciparity.GateOutcome {
	return ciparity.GateOutcome{Status: "fail", Cause: cause, Tail: tail}
}

func gatesWith(overrides map[string]ciparity.GateOutcome) map[string]ciparity.GateOutcome {
	out := allComposedGatesPass()
	for gate, outcome := range overrides {
		out[gate] = outcome
	}
	return out
}

func toolchainMissingGates() map[string]ciparity.GateOutcome {
	return gatesWith(map[string]ciparity.GateOutcome{
		"compile": failedGate(ciparity.CauseExit, toolchainMissingTail),
		"test":    failedGate(ciparity.CauseExit, coverToolMissingTail),
	})
}

func realCompileErrorGates() map[string]ciparity.GateOutcome {
	return gatesWith(map[string]ciparity.GateOutcome{"compile": failedGate(ciparity.CauseExit, realCompileErrorTail)})
}

type gateRunSequence struct {
	runs  []map[string]ciparity.GateOutcome
	calls int
}

func (s *gateRunSequence) next() map[string]ciparity.GateOutcome {
	i := min(s.calls, len(s.runs)-1)
	s.calls++
	return s.runs[i]
}

type eventLog struct{ events []signalcenter.Event }

func (l *eventLog) attach(c *signalcenter.Center) *signalcenter.Center {
	c.Subscribe(func(e signalcenter.Event) { l.events = append(l.events, e) })
	return c
}

func (l *eventLog) withCode(code signalcenter.Code) []signalcenter.Event {
	return eventsWithCode(l.events, code)
}

func (h *carryHarness) routeParked(t *testing.T, rows ...LedgerEntry) (Phase, bool, *composedPark) {
	t.Helper()
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: rows}, buildRunners(nil),
		WithSignalCenter(h.signals),
		WithStderr(h.stderr),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			h.duringGates()
			return h.gates
		}),
		WithCompositionVerdictWriter(func(path string, in CompositionVerdictInput) error {
			h.written = append(h.written, in)
			return nil
		}),
	)
	ctx, park := withComposedPark(context.Background())
	cs := h.fx.cycleState()
	next, recovering := o.routeRebasedExplanation(ctx, h.fx.root, unwindCycle, &cs)
	return next, recovering, park
}

func (h *carryHarness) feed(seq *gateRunSequence) {
	h.duringGates = func() { h.gates = seq.next() }
}

func TestComposedGateEnv_ClassOfAFailedGateSetIsDecidedByItsOutputTail(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		missing  []string
		outcomes map[string]ciparity.GateOutcome
		want     string
	}{
		{"a missing compile tool alone is an env fault", []string{"compile"},
			map[string]ciparity.GateOutcome{"compile": failedGate(ciparity.CauseExit, toolchainMissingTail)}, "env"},
		{"a missing compile tool and a missing cover tool are both env", []string{"compile", "test"},
			toolchainMissingGates(), "env"},
		{"a real compile error is a red of the tree", []string{"compile"},
			map[string]ciparity.GateOutcome{"compile": failedGate(ciparity.CauseExit, realCompileErrorTail)}, composedOutcomeRed},
		{"a failing test is a red of the tree", []string{"test"},
			map[string]ciparity.GateOutcome{"test": failedGate(ciparity.CauseExit, failingTestTail)}, composedOutcomeRed},
		{"one env gate beside one real red is a red of the tree", []string{"compile", "test"},
			map[string]ciparity.GateOutcome{
				"compile": failedGate(ciparity.CauseExit, toolchainMissingTail),
				"test":    failedGate(ciparity.CauseExit, failingTestTail),
			}, composedOutcomeRed},
		{"a missing tool beside a real compile error in one tail is a red of the tree", []string{"compile"},
			map[string]ciparity.GateOutcome{"compile": failedGate(ciparity.CauseExit, toolchainMissingBesideRealErrorTail)}, composedOutcomeRed},
		{"a fork/exec fault of a fixture binary is no toolchain fault", []string{"test"},
			map[string]ciparity.GateOutcome{"test": failedGate(ciparity.CauseExit, fixtureBinaryNotExecutableTail)}, composedOutcomeRed},
		{"a timeout stays infra", []string{"test"},
			map[string]ciparity.GateOutcome{"test": failedGate(ciparity.CauseTimeout, "")}, composedOutcomeInfra},
		{"an empty tail on an exit is a red of the tree", []string{"test"},
			map[string]ciparity.GateOutcome{"test": failedGate(ciparity.CauseExit, "")}, composedOutcomeRed},
	}
	for _, tc := range cases {
		if got := composedRedClass(tc.missing, tc.outcomes); got != tc.want {
			t.Errorf("%s: composedRedClass = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestComposedGateEnv_IdentityCarryRetriesOnceAndShipsWhenTheSecondRunIsGreen(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{toolchainMissingGates(), allComposedGatesPass()}}
	h.feed(seq)
	log := &eventLog{}
	h.signals = log.attach(signalcenter.New())

	next, recovering, park := h.routeParked(t, h.auditRow())

	if seq.calls != 2 {
		t.Fatalf("gate runs = %d, want 2: one env red earns exactly one re-run", seq.calls)
	}
	if !recovering || next != PhaseShip || park.Parked() || len(h.written) != 1 {
		t.Fatalf("route=(%s,%v) parked=%v records=%d, want Ship on the carry record of the green re-run", next, recovering, park.Parked(), len(h.written))
	}
	if got := log.withCode(CodeComposedGateDeclined); len(got) != 0 {
		t.Errorf("declined events = %+v, want none: the re-run was green", got)
	}
}

func TestComposedGateEnv_IdentityCarrySecondEnvStopsWithTheClassNamedAndNoReaudit(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{toolchainMissingGates()}}
	h.feed(seq)
	log := &eventLog{}
	h.signals = log.attach(signalcenter.New())

	next, recovering, park := h.routeParked(t, h.auditRow())

	if seq.calls != 2 {
		t.Fatalf("gate runs = %d, want exactly 2: one re-run, never a third", seq.calls)
	}
	if next == PhaseAudit || recovering || !park.Parked() || len(h.written) != 0 {
		t.Fatalf("route=(%q,%v) parked=%v records=%d, want no route to Audit, no carry record and the lane parked", next, recovering, park.Parked(), len(h.written))
	}
	declined := log.withCode(CodeComposedGateDeclined)
	if len(declined) != 1 || declined[0].Fields["gate_class"] != "env" {
		t.Fatalf("declined events = %+v, want one that names gate_class=env", declined)
	}
	verify := log.withCode(signalcenter.CodeHostComposedVerify)
	if len(verify) != 1 || verify[0].Fields["outcome"] != "env" {
		t.Errorf("composed verify events = %+v, want one with outcome=env", verify)
	}
}

func TestComposedGateEnv_IdentityCarryRealCompileErrorStillReturnsToAuditWithoutARerun(t *testing.T) {
	t.Parallel()
	h := pendedIdenticalLane(t)
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{realCompileErrorGates()}}
	h.feed(seq)
	log := &eventLog{}
	h.signals = log.attach(signalcenter.New())

	next, recovering, park := h.routeParked(t, h.auditRow())

	if seq.calls != 1 {
		t.Fatalf("gate runs = %d, want 1: a real compile error is never re-run", seq.calls)
	}
	if !recovering || next != PhaseAudit || park.Parked() || len(h.written) != 0 {
		t.Fatalf("route=(%s,%v) parked=%v records=%d, want Audit as before the fix", next, recovering, park.Parked(), len(h.written))
	}
	declined := log.withCode(CodeComposedGateDeclined)
	if len(declined) != 1 || declined[0].Fields["gate_class"] != "real" {
		t.Fatalf("declined events = %+v, want one that names gate_class=real", declined)
	}
	verify := log.withCode(signalcenter.CodeHostComposedVerify)
	if len(verify) != 1 || verify[0].Fields["outcome"] != composedOutcomeRed {
		t.Errorf("composed verify events = %+v, want one with outcome=red", verify)
	}
}

func scopedCarryWith(t *testing.T, seq *gateRunSequence, log *eventLog) (carried bool, park *composedPark, written int) {
	t.Helper()
	worktree, diff, patchID := divergedCompositionFixture(t)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil),
		WithSignalCenter(log.attach(signalcenter.New())),
		WithCompositionSnapshot(snapshotFromFixture(diff, patchID)),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome { return seq.next() }),
		WithCompositionVerdictWriter(func(string, CompositionVerdictInput) error {
			written++
			return nil
		}),
		WithScopedMergeReviewer(func([]MergeHunk, string, string) ScopedMergeReviewOutcome {
			return ScopedMergeReviewOutcome{Disposition: ScopedMergeCompatible}
		}),
	)
	ctx, park := withComposedPark(context.Background())
	carried = o.scopedMergeCarryForward(ctx, 43, CycleState{ActiveWorktree: worktree, RunID: "run-env"}, "")
	return carried, park, written
}

func TestComposedGateEnv_ScopedCarryRetriesOnceAndCarriesWhenTheSecondRunIsGreen(t *testing.T) {
	t.Parallel()
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{toolchainMissingGates(), allComposedGatesPass()}}
	log := &eventLog{}

	carried, park, written := scopedCarryWith(t, seq, log)

	if !carried || park.Parked() || written != 1 || seq.calls != 2 {
		t.Fatalf("carried=%v parked=%v records=%d gate runs=%d, want a carry on the green re-run", carried, park.Parked(), written, seq.calls)
	}
}

func TestComposedGateEnv_ScopedCarrySecondEnvParksTheLaneWithTheClassNamed(t *testing.T) {
	t.Parallel()
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{toolchainMissingGates()}}
	log := &eventLog{}

	carried, park, written := scopedCarryWith(t, seq, log)

	if carried || !park.Parked() || written != 0 || seq.calls != 2 {
		t.Fatalf("carried=%v parked=%v records=%d gate runs=%d, want no carry, the lane parked and exactly 2 gate runs", carried, park.Parked(), written, seq.calls)
	}
	declined := log.withCode(CodeComposedGateDeclined)
	if len(declined) != 1 || declined[0].Fields["gate_class"] != "env" {
		t.Fatalf("declined events = %+v, want one that names gate_class=env", declined)
	}
}

func TestComposedGateEnv_ScopedCarryRealCompileErrorIsNotRerunAndIsNotParked(t *testing.T) {
	t.Parallel()
	seq := &gateRunSequence{runs: []map[string]ciparity.GateOutcome{realCompileErrorGates()}}
	log := &eventLog{}

	carried, park, written := scopedCarryWith(t, seq, log)

	if carried || park.Parked() || written != 0 || seq.calls != 1 {
		t.Fatalf("carried=%v parked=%v records=%d gate runs=%d, want a plain decline after one run", carried, park.Parked(), written, seq.calls)
	}
	declined := log.withCode(CodeComposedGateDeclined)
	if len(declined) != 1 || declined[0].Fields["gate_class"] != "real" {
		t.Fatalf("declined events = %+v, want one that names gate_class=real", declined)
	}
}

func shadowRecordOf(t *testing.T, gates map[string]ciparity.GateOutcome) (shadowRun, map[string]string) {
	t.Helper()
	h := pendedIdenticalLane(t)
	h.gates = gates
	run := h.routeAtStage(t, config.StageShadow, h.auditRow())
	if len(run.records) != 1 {
		t.Fatalf("stage records = %+v, want exactly one shadow record", run.records)
	}
	return run, run.records[0].fields
}

func TestComposedGateEnv_ShadowRecordCarriesTheGateClass(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		gates     map[string]ciparity.GateOutcome
		wantClass string
		wantCalls int
	}{
		{"env", toolchainMissingGates(), "env", 2},
		{"real", realCompileErrorGates(), "real", 1},
		{"timeout", gatesWith(map[string]ciparity.GateOutcome{"test": failedGate(ciparity.CauseTimeout, "")}), "timeout", 1},
	}
	for _, tc := range cases {
		run, f := shadowRecordOf(t, tc.gates)
		if f["gate_class"] != tc.wantClass || f["outcome"] != "red" {
			t.Errorf("%s: gate_class=%q outcome=%q, want gate_class=%q outcome=red", tc.name, f["gate_class"], f["outcome"], tc.wantClass)
		}
		if run.gateCalls != tc.wantCalls {
			t.Errorf("%s: gate runs = %d, want %d", tc.name, run.gateCalls, tc.wantCalls)
		}
	}
}

func TestComposedGateEnv_AGreenShadowRecordNamesNoRedClass(t *testing.T) {
	t.Parallel()
	_, f := shadowRecordOf(t, allComposedGatesPass())

	if f["outcome"] != "green" || strings.TrimSpace(f["gate_class"]) != "" {
		t.Errorf("outcome=%q gate_class=%q, want a green record with no red class", f["outcome"], f["gate_class"])
	}
}
