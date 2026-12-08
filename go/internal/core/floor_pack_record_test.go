package core

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
)

func selectionDigestOf(changed []string) string { return "digest:" + strings.Join(changed, ",") }

func (g guardFixture) recorded(p *countingPack, key keyFn) recordedPack {
	return recordedPack{run: p.run, digest: selectionDigestOf, key: key}
}

func TestRecordedPack_ARedKeepsTheFloorLineAndRecordsRedWithTheSelectionDigest(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	pack := &countingPack{reds: []string{ratchetRedName}, diag: ratchetRedPack().diagnostic, err: errors.New("exit status 1")}
	lines := g.recorded(pack, steadyKey("a")).check(context.Background(), g.in)
	if len(lines) != 1 || !strings.Contains(lines[0], "repo-contract scanner pack RED") || !strings.Contains(lines[0], "TestRatchet_NoNewRawGitFixtures") {
		t.Fatalf("the floor line is the judge's own: %q", lines)
	}
	r := g.receipt(t, FloorPackReceiptFile)
	if r.Outcome != guardRed || r.Tier != tierPack || r.Tree != "a" || r.Selection != selectionDigestOf(repocontract.UnknownChange()) || r.Tries != 1 {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestRecordedPack_ACleanRunIsGreenAndAPackExitIsUnjudgedWithCauseErrorWhileTheFloorStaysOpen(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	if lines := g.recorded(&countingPack{}, steadyKey("a")).check(context.Background(), g.in); lines != nil {
		t.Fatalf("lines = %q", lines)
	}
	if r := g.receipt(t, FloorPackReceiptFile); r.Outcome != guardGreen || r.Cause != "" || r.Selection == "" {
		t.Fatalf("receipt = %+v", r)
	}
	exit := newGuardFixture(t, "")
	if lines := exit.recorded(&countingPack{err: errors.New("exit status 2")}, steadyKey("a")).check(context.Background(), exit.in); lines != nil {
		t.Fatalf("the heavy tier keeps FailOpen for the floor line: %q", lines)
	}
	if r := exit.receipt(t, FloorPackReceiptFile); r.Outcome != guardUnjudged || r.Cause != causeError {
		t.Fatalf("receipt = %+v", r)
	}
	if !strings.Contains(exit.stderr.String(), "WARN repo-contract") {
		t.Fatalf("the judge still prints its WARN: %s", exit.stderr.String())
	}
}

func TestRecordedPack_APackThatDidNotStartIsNotRunAndNeverGreen(t *testing.T) {
	t.Parallel()
	empty := newGuardFixture(t, "")
	empty.in.Worktree = ""
	pack := &countingPack{}
	empty.recorded(pack, steadyKey("a")).check(context.Background(), empty.in)
	if r := empty.receipt(t, FloorPackReceiptFile); r.Outcome != guardUnjudged || r.Cause != causeNotRun || r.Tries != 0 || r.Selection != "" || pack.calls.Load() != 0 {
		t.Fatalf("an empty worktree: receipt = %+v calls=%d", r, pack.calls.Load())
	}
	off := newGuardFixture(t, `{"gates": {"repo_contract_gate": "off"}}`)
	off.recorded(pack, steadyKey("a")).check(context.Background(), off.in)
	if r := off.receipt(t, FloorPackReceiptFile); r.Cause != causeNotRun || pack.calls.Load() != 0 {
		t.Fatalf("a gate that is off: receipt = %+v calls=%d", r, pack.calls.Load())
	}
}

func TestRecordedPack_AKeylessTreeIsNoKeyAndTheFloorLinesStayAsBefore(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	red := &countingPack{reds: []string{ratchetRedName}, err: errors.New("exit status 1")}
	if lines := g.recorded(red, missingKey).check(context.Background(), g.in); len(lines) != 1 {
		t.Fatalf("a red keeps its line without a key: %q", lines)
	}
	if r := g.receipt(t, FloorPackReceiptFile); r.Outcome != guardRed || r.Tree != "" {
		t.Fatalf("a red is recorded as red: %+v", r)
	}
	clean := newGuardFixture(t, "")
	if lines := clean.recorded(&countingPack{}, missingKey).check(context.Background(), clean.in); lines != nil {
		t.Fatalf("lines = %q", lines)
	}
	if r := clean.receipt(t, FloorPackReceiptFile); r.Outcome != guardUnjudged || r.Cause != causeNoKey {
		t.Fatalf("a clean run on a keyless tree is unjudged: %+v", r)
	}
}

func TestRecordedPack_ADeadParentStartsNoJudgeAndRecordsParentEnded(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	pack := &countingPack{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if lines := g.recorded(pack, steadyKey("a")).check(ctx, g.in); lines != nil || pack.calls.Load() != 0 {
		t.Fatalf("lines=%q calls=%d", lines, pack.calls.Load())
	}
	if r := g.receipt(t, FloorPackReceiptFile); r.Cause != causeParentEnd {
		t.Fatalf("receipt = %+v", r)
	}
	if strings.Contains(g.stderr.String(), "deadline") {
		t.Fatalf("no pack deadline is claimed for a dead parent: %s", g.stderr.String())
	}
}

func TestRecordedPack_ATreeThatMovedDuringTheRealRunIsUnjudgedAndTheJudgeResultIsUnchanged(t *testing.T) {
	t.Parallel()
	r := newReceiptRepo(t)
	g := newGuardFixture(t, "")
	g.in.Worktree, g.in.Workspace, g.workspace = r.repo.Dir, r.workspace, r.workspace
	pack := &countingPack{during: func() { writeFileAt(t, filepath.Join(r.repo.Dir, "edit.txt"), "moved\n") }}
	lines := RecordedRepoContractFloorChecks(pack.run, selectionDigestOf)(context.Background(), g.in)
	if lines != nil {
		t.Fatalf("the floor line is as before: %q", lines)
	}
	if rc := g.receipt(t, FloorPackReceiptFile); rc.Outcome != guardUnjudged || rc.Cause != causeTreeMoved {
		t.Fatalf("receipt = %+v", rc)
	}
}

func TestPackObserver_EachVerdictBranchHasItsOutcomeAndCause(t *testing.T) {
	t.Parallel()
	live := context.Background()
	dead, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	key := func(id string) TreeKey { k, _ := NewTreeKey(id); return k }
	var moving int
	drift := func(context.Context, ReviewInput) (TreeKey, error) {
		moving++
		return NewTreeKey(string(rune('a' + moving)))
	}
	cases := []struct {
		name   string
		obs    packObserver
		parent context.Context
		want   guardVerdict
	}{
		{"skip wins", packObserver{skip: causeWindow, ran: true, key0: key("a"), key: steadyKey("a")}, live, unjudged(causeWindow)},
		{"never ran", packObserver{key: steadyKey("a")}, live, unjudged(causeNotRun)},
		{"red beats a dead parent", packObserver{ran: true, reds: []string{"x"}, runCtx: expired, key: steadyKey("a")}, dead, guardVerdict{outcome: guardRed}},
		{"parent ended", packObserver{ran: true, runCtx: live, key: steadyKey("a")}, dead, unjudged(causeParentEnd)},
		{"own deadline", packObserver{ran: true, runCtx: expired, err: context.DeadlineExceeded, key: steadyKey("a")}, live, unjudged(causeDeadline)},
		{"pack error", packObserver{ran: true, runCtx: live, err: errors.New("x"), key: steadyKey("a")}, live, unjudged(causeError)},
		{"no key before", packObserver{ran: true, runCtx: live, key: steadyKey("a")}, live, unjudged(causeNoKey)},
		{"no key after", packObserver{ran: true, runCtx: live, key0: key("a"), key: missingKey}, live, unjudged(causeNoKey)},
		{"tree moved", packObserver{ran: true, runCtx: live, key0: key("a"), key: steadyKey("b")}, live, unjudged(causeTreeMoved)},
		{"green", packObserver{ran: true, runCtx: live, key0: key("a"), key: steadyKey("a")}, live, guardVerdict{outcome: guardGreen}},
		{"drifting key", packObserver{ran: true, runCtx: live, key0: key("a"), key: drift}, live, unjudged(causeTreeMoved)},
	}
	for _, c := range cases {
		if got := c.obs.verdict(c.parent); got != c.want {
			t.Errorf("%s: verdict = %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestPackObserver_ADeadlineOfTheRunContextIsRecordedByTheWrapper(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	obs := &packObserver{in: g.in, key: steadyKey("a")}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	run := obs.wrap((&countingPack{block: true}).run)
	if _, _, err := run(expired, "p", "r", []string{"a.go"}); err == nil {
		t.Fatal("the blocked pack returns the context error")
	}
	if v := obs.record(context.Background(), tierPack, FloorPackReceiptFile); v != unjudged(causeDeadline) {
		t.Fatalf("verdict = %+v", v)
	}
}

func TestGuardVerdict_OnlyARedOrAnUnjudgedGateRunOfAKnownCauseRefuses(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		v           guardVerdict
		gate, other bool
	}{
		{guardVerdict{outcome: guardGreen}, false, false},
		{guardVerdict{outcome: guardRed}, true, true},
		{unjudged(causeDeadline), true, false},
		{unjudged(causeError), true, false},
		{unjudged(causeNoKey), true, false},
		{unjudged(causeTreeMoved), true, false},
		{unjudged(causeNotRun), false, false},
		{unjudged(causeParentEnd), false, false},
		{unjudged(causeWindow), false, false},
	} {
		if c.v.refusesAt(signalcenter.LockCallerGate) != c.gate || c.v.refusesAt(signalcenter.LockCallerBeforeClose) != c.other {
			t.Errorf("%+v: gate=%v other=%v", c.v, c.v.refusesAt(signalcenter.LockCallerGate), c.v.refusesAt(signalcenter.LockCallerBeforeClose))
		}
	}
}

func TestRecordedPack_AReceiptThatCannotBeWrittenIsAWarnNotAFailure(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	g.in.Workspace = filepath.Join(g.workspace, "no", "such", "dir", string(rune(0)))
	g.recorded(&countingPack{}, steadyKey("a")).check(context.Background(), g.in)
	if !strings.Contains(g.stderr.String(), "receipt was not written") {
		t.Fatalf("stderr = %s", g.stderr.String())
	}
}
