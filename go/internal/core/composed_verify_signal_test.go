package core

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/shipwindowtest"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

const (
	gateTestDuration        = 37 * time.Minute
	attributionTestDuration = 4 * time.Minute
)

func composedVerifyEvents(events []signalcenter.Event) []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range events {
		if e.Code == signalcenter.CodeHostComposedVerify {
			out = append(out, e)
		}
	}
	return out
}

func assertComposedVerifyEvent(t *testing.T, events []signalcenter.Event, site, outcome, carried string, ms, attrMS time.Duration) signalcenter.Event {
	t.Helper()
	got := composedVerifyEvents(events)
	if len(got) != 1 {
		t.Fatalf("HOST_COMPOSED_VERIFY events = %+v, want 1", got)
	}
	e := got[0]
	if e.Module != signalcenter.ModuleHost || e.Kind != signalcenter.KindLoopWarning || e.Severity != signalcenter.SeverityInfo {
		t.Errorf("unexpected header: %+v", e)
	}
	if e.Fields["site"] != site || e.Fields["outcome"] != outcome || e.Fields["carried"] != carried {
		t.Errorf("site/outcome/carried = (%q,%q,%q), want (%q,%q,%q)", e.Fields["site"], e.Fields["outcome"], e.Fields["carried"], site, outcome, carried)
	}
	if e.Fields["ms"] != msString(ms) || e.Fields["attribution_ms"] != msString(attrMS) {
		t.Errorf("ms/attribution_ms = (%q,%q), want (%q,%q)", e.Fields["ms"], e.Fields["attribution_ms"], msString(ms), msString(attrMS))
	}
	return e
}

func msString(d time.Duration) string {
	return signalcenterDurationMS(d)
}

func signalcenterDurationMS(d time.Duration) string {
	return stringInt64(d.Milliseconds())
}

func stringInt64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func runIdentityVerify(t *testing.T, gates map[string]ciparity.GateOutcome, baseRun func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error), writeErr error, breakFence bool) []signalcenter.Event {
	t.Helper()
	h := pendedIdenticalLane(t)
	mirrorMain(t, h.fx)
	clock := shipwindowtest.NewClock()
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{h.auditRow()}}, buildRunners(nil),
		WithSignalCenter(center),
		WithStderr(io.Discard),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			clock.Advance(gateTestDuration)
			if breakFence {
				h.fx.write("fence-dirty.txt", "dirty\n")
				h.fx.git("add", "fence-dirty.txt")
			}
			return gates
		}),
		WithCompositionVerdictWriter(func(string, CompositionVerdictInput) error { return writeErr }),
	)
	o.now = clock.Now
	if baseRun != nil {
		o.composedBaseRun = baseRun
	}
	ctx, _ := withComposedPark(context.Background())
	cs := h.fx.cycleState()
	o.identityCarryForward(ctx, unwindCycle, cs, h.fx.base, h.fx.root)
	return events
}

func TestT0ComposedVerify_IdentityGreenCarried(t *testing.T) {
	t.Parallel()
	events := runIdentityVerify(t, allComposedGatesPass(), nil, nil, false)
	e := assertComposedVerifyEvent(t, events, "identity", "green", "true", gateTestDuration, 0)
	if e.Fields["gates"] != "" || e.Fields["causes"] != "" {
		t.Errorf("green gates/causes = (%q,%q), want empty", e.Fields["gates"], e.Fields["causes"])
	}
}

func TestT0ComposedVerify_IdentityGreenNotCarried(t *testing.T) {
	t.Parallel()
	events := runIdentityVerify(t, allComposedGatesPass(), nil, errors.New("ledger sealed"), false)
	assertComposedVerifyEvent(t, events, "identity", "green", "false", gateTestDuration, 0)
}

func TestT0ComposedVerify_IdentityRedWithAttribution(t *testing.T) {
	t.Parallel()
	clock := shipwindowtest.NewClock()
	h := pendedIdenticalLane(t)
	mirrorMain(t, h.fx)
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
	gates := redTestGate()
	gates["test"] = ciparity.GateOutcome{Status: "fail", Cause: ciparity.CauseExit, Tail: "FAIL", Reds: gates["test"].Reds}
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{h.auditRow()}}, buildRunners(nil),
		WithSignalCenter(center),
		WithStderr(io.Discard),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			clock.Advance(gateTestDuration)
			return gates
		}),
		WithCompositionVerdictWriter(func(string, CompositionVerdictInput) error { return nil }),
	)
	o.now = clock.Now
	o.composedBaseRun = func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) {
		clock.Advance(attributionTestDuration)
		return nil, nil
	}
	ctx, _ := withComposedPark(context.Background())
	cs := h.fx.cycleState()
	o.identityCarryForward(ctx, unwindCycle, cs, h.fx.base, h.fx.root)
	e := assertComposedVerifyEvent(t, events, "identity", "red", "false", gateTestDuration, attributionTestDuration)
	if e.Fields["gates"] != "test" || e.Fields["causes"] != "test:exit" {
		t.Errorf("red gates/causes = (%q,%q)", e.Fields["gates"], e.Fields["causes"])
	}
}

func TestT0ComposedVerify_IdentityInfra(t *testing.T) {
	t.Parallel()
	gates := allComposedGatesPass()
	gates["test"] = ciparity.GateOutcome{Status: "fail", Cause: ciparity.CauseTimeout}
	gates["apicover"] = ciparity.GateOutcome{Status: "fail", Cause: ciparity.CauseCancelled}
	events := runIdentityVerify(t, gates, nil, nil, false)
	e := assertComposedVerifyEvent(t, events, "identity", "infra", "false", gateTestDuration, 0)
	if e.Fields["gates"] != "test,apicover" || e.Fields["causes"] != "test:timeout,apicover:cancelled" {
		t.Errorf("infra gates/causes = (%q,%q)", e.Fields["gates"], e.Fields["causes"])
	}
}

func TestT0ComposedVerify_IdentityMainRed(t *testing.T) {
	t.Parallel()
	clock := shipwindowtest.NewClock()
	h := pendedIdenticalLane(t)
	mirrorMain(t, h.fx)
	center := signalcenter.New()
	var events []signalcenter.Event
	center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{h.auditRow()}}, buildRunners(nil),
		WithSignalCenter(center),
		WithStderr(io.Discard),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			clock.Advance(gateTestDuration)
			return redTestGate()
		}),
		WithCompositionVerdictWriter(func(string, CompositionVerdictInput) error { return nil }),
	)
	o.now = clock.Now
	o.composedBaseRun = func(context.Context, string, baseattr.Reds) ([]baseattr.Key, error) {
		clock.Advance(attributionTestDuration)
		return []baseattr.Key{composedRed}, nil
	}
	ctx, _ := withComposedPark(context.Background())
	cs := h.fx.cycleState()
	o.identityCarryForward(ctx, unwindCycle, cs, h.fx.base, h.fx.root)
	assertComposedVerifyEvent(t, events, "identity", "main_red", "false", gateTestDuration, attributionTestDuration)
}

func TestT0ComposedVerify_IdentityFenceBroken(t *testing.T) {
	t.Parallel()
	events := runIdentityVerify(t, allComposedGatesPass(), nil, nil, true)
	assertComposedVerifyEvent(t, events, "identity", "fence_broken", "false", gateTestDuration, 0)
}

func TestT0ComposedVerify_ScopedGreenNotCarriedAndInfra(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		gates       map[string]ciparity.GateOutcome
		writeErr    error
		wantOutcome string
		wantCarried string
	}{
		"green carried":     {allComposedGatesPass(), nil, "green", "true"},
		"green not carried": {allComposedGatesPass(), errors.New("write failed"), "green", "false"},
		"infra start": {map[string]ciparity.GateOutcome{
			"compile":  {Status: "fail", Cause: ciparity.CauseStart},
			"test":     {Status: "pass"},
			"acs":      {Status: "pass"},
			"apicover": {Status: "pass"},
		}, nil, "infra", "false"},
	} {
		t.Run(name, func(t *testing.T) {
			worktree, diff, patchID := divergedCompositionFixture(t)
			clock := shipwindowtest.NewClock()
			center := signalcenter.New()
			var events []signalcenter.Event
			center.Subscribe(func(e signalcenter.Event) { events = append(events, e) })
			o := NewOrchestrator(&fakeStorage{}, &fakeLedger{}, buildRunners(nil),
				WithSignalCenter(center),
				WithStderr(io.Discard),
				WithCompositionSnapshot(snapshotFromFixture(diff, patchID)),
				WithScopedMergeReviewer(func([]MergeHunk, string, string) ScopedMergeReviewOutcome {
					return ScopedMergeReviewOutcome{Disposition: ScopedMergeCompatible}
				}),
				WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
					clock.Advance(gateTestDuration)
					return tc.gates
				}),
				WithCompositionVerdictWriter(func(string, CompositionVerdictInput) error { return tc.writeErr }),
			)
			o.now = clock.Now
			o.scopedMergeCarryForward(context.Background(), 44, CycleState{ActiveWorktree: worktree, RunID: "run-scoped"}, "")
			assertComposedVerifyEvent(t, events, "scoped", tc.wantOutcome, tc.wantCarried, gateTestDuration, 0)
		})
	}
}

func declineEventsOnly(events *[]signalcenter.Event) func(signalcenter.Event) {
	return func(e signalcenter.Event) {
		if e.Code != signalcenter.CodeHostComposedVerify {
			*events = append(*events, e)
		}
	}
}
