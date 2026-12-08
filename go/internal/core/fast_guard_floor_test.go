package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/config"
	"github.com/mickeyyaya/evolve-loop/go/internal/repocontract"
	"github.com/mickeyyaya/evolve-loop/go/internal/signalcenter"
	"github.com/mickeyyaya/evolve-loop/go/internal/verifylock"
)

type guardFixture struct {
	in        ReviewInput
	signals   *signalcenter.Center
	stderr    *injectedStderr
	workspace string
}

func newGuardFixture(t *testing.T, policyJSON string) guardFixture {
	t.Helper()
	wt := worktreeWithModule(t)
	root := t.TempDir()
	if policyJSON != "" {
		if err := os.MkdirAll(filepath.Join(root, ".evolve"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFileAt(t, filepath.Join(root, ".evolve", "policy.json"), policyJSON)
	}
	workspace := t.TempDir()
	stderr, signals := &injectedStderr{}, signalcenter.New()
	return guardFixture{
		in:        ReviewInput{Phase: string(PhaseBuild), Worktree: wt, ProjectRoot: root, Workspace: workspace, Stderr: stderr, Signals: signals},
		signals:   signals,
		stderr:    stderr,
		workspace: workspace,
	}
}

const (
	enforcePolicy = `{"gates": {"floor_guard_tier": {"stage": "enforce"}}}`
	shadowPolicy  = `{"gates": {"floor_guard_tier": {"stage": "shadow"}}}`
	offPolicy     = `{"gates": {"floor_guard_tier": {"stage": "off"}}}`
)

func steadyKey(id string) keyFn {
	return func(context.Context, ReviewInput) (TreeKey, error) { return NewTreeKey(id) }
}

func missingKey(context.Context, ReviewInput) (TreeKey, error) { return TreeKey{}, errNoTreeKey }

type countingPack struct {
	calls  atomic.Int32
	reds   []string
	diag   string
	err    error
	block  bool
	during func()
}

func (p *countingPack) run(ctx context.Context, _, _ string, _ []string) ([]string, string, error) {
	p.calls.Add(1)
	if p.during != nil {
		p.during()
	}
	if p.block {
		<-ctx.Done()
		return nil, "", ctx.Err()
	}
	return p.reds, p.diag, p.err
}

func (g guardFixture) tier(p *countingPack, budget time.Duration, key keyFn) fastGuardTier {
	return fastGuardTier{run: p.run, budget: budget, key: key}
}

func (g guardFixture) receipt(t *testing.T, file string) floorReceipt {
	t.Helper()
	r, ok := readFloorReceipt(g.workspace, file)
	if !ok {
		t.Fatalf("no receipt %s in the workspace", file)
	}
	return r
}

func (g guardFixture) shadowSignals() []signalcenter.Event {
	var out []signalcenter.Event
	for _, e := range g.signals.Recent() {
		if e.Code == CodeFloorGuardTierShadow {
			out = append(out, e)
		}
	}
	return out
}

func TestFastGuardTier_ATimedOutPackIsNeverAPassAtEnforceAndIsNotRetried(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	pack := &countingPack{block: true}
	lines := g.tier(pack, 30*time.Millisecond, steadyKey("a")).check(context.Background(), g.in)
	if len(lines) != 1 || !strings.Contains(lines[0], "guards unjudged") || !strings.Contains(lines[0], "rerun when the host is quiet") {
		t.Fatalf("a timeout at enforce gives one unjudged line: %q", lines)
	}
	if pack.calls.Load() != 1 {
		t.Fatalf("the pack ran %d times, want 1", pack.calls.Load())
	}
	r := g.receipt(t, FloorFastReceiptFile)
	if r.Outcome != guardUnjudged || r.Cause != causeDeadline || r.Tries != 1 || r.Tier != tierFast || r.Tree != "a" {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_ThePackIsNotCalledASecondTimeEvenWhenItWouldAnswerGreen(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	var second atomic.Bool
	pack := &countingPack{block: true}
	tier := fastGuardTier{budget: 30 * time.Millisecond, key: steadyKey("a"), run: func(ctx context.Context, p, r string, c []string) ([]string, string, error) {
		if pack.calls.Load() >= 1 {
			second.Store(true)
			return nil, "", nil
		}
		return pack.run(ctx, p, r, c)
	}}
	lines := tier.check(context.Background(), g.in)
	if second.Load() || pack.calls.Load() != 1 || len(lines) != 1 {
		t.Fatalf("one try only: second=%v calls=%d lines=%q", second.Load(), pack.calls.Load(), lines)
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Cause != causeDeadline || r.Tries != 1 {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_ADeadParentContextIsItsOwnCauseAndStartsNoPack(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	pack := &countingPack{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if lines := g.tier(pack, time.Second, steadyKey("a")).check(ctx, g.in); lines != nil {
		t.Fatalf("a dead parent gives no tier line (the floor-level rule refuses it): %q", lines)
	}
	if pack.calls.Load() != 0 {
		t.Fatal("the pack must not start on a dead parent")
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Outcome != guardUnjudged || r.Cause != causeParentEnd || r.Tries != 0 {
		t.Fatalf("receipt = %+v", r)
	}
	if strings.Contains(g.stderr.String(), "deadline") {
		t.Fatalf("the tier names no pack deadline for a dead parent: %s", g.stderr.String())
	}
}

func TestFastGuardTier_ADeadlineOfTheParentDuringTheRunIsTheParentsCauseNotThePacks(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	pack := &countingPack{block: true}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	lines := g.tier(pack, time.Minute, steadyKey("a")).check(ctx, g.in)
	if lines != nil {
		t.Fatalf("a parent that ended is refused by the floor-level rule, not by the tier: %q", lines)
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Cause != causeParentEnd || r.Tries != 1 {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_AtShadowATimeoutChangesNothingAndLeavesOneSignalAndAReceipt(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, shadowPolicy)
	pack := &countingPack{block: true}
	if lines := g.tier(pack, 30*time.Millisecond, steadyKey("a")).check(context.Background(), g.in); lines != nil {
		t.Fatalf("shadow gives no line: %q", lines)
	}
	sigs := g.shadowSignals()
	if len(sigs) != 1 || sigs[0].Fields["would_refuse"] != "true" || sigs[0].Fields["stage"] != "shadow" || sigs[0].Fields["cause"] != causeDeadline || sigs[0].Fields["caller"] != "gate" {
		t.Fatalf("signals = %+v", sigs)
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Outcome != guardUnjudged {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_TheStageDefaultsToShadowAndOffRunsNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		policy string
		calls  int32
		signal int
	}{
		"no policy file":  {"", 1, 1},
		"explicit shadow": {shadowPolicy, 1, 1},
		"off":             {offPolicy, 0, 0},
	} {
		g := newGuardFixture(t, c.policy)
		pack := &countingPack{}
		if lines := g.tier(pack, time.Second, steadyKey("a")).check(context.Background(), g.in); lines != nil {
			t.Errorf("%s: lines = %q", name, lines)
		}
		if pack.calls.Load() != c.calls || len(g.shadowSignals()) != c.signal {
			t.Errorf("%s: calls=%d signals=%d, want %d and %d", name, pack.calls.Load(), len(g.shadowSignals()), c.calls, c.signal)
		}
		if _, ok := readFloorReceipt(g.workspace, FloorFastReceiptFile); ok != (c.calls == 1) {
			t.Errorf("%s: receipt present = %v", name, ok)
		}
	}
}

func TestFastGuardTier_ARedRefusesAtEnforceOnEveryCallerAndAGreenRunsClean(t *testing.T) {
	t.Parallel()
	for _, caller := range []signalcenter.LockCaller{"", signalcenter.LockCallerGate, signalcenter.LockCallerBeforeClose} {
		g := newGuardFixture(t, enforcePolicy)
		red := &countingPack{reds: []string{ratchetRedName}, diag: ratchetRedPack().diagnostic, err: errors.New("exit status 1")}
		ctx := verifylock.WithCaller(context.Background(), caller, "t")
		lines := g.tier(red, time.Second, steadyKey("a")).check(ctx, g.in)
		if len(lines) != 1 || !strings.Contains(lines[0], "TestRatchet_NoNewRawGitFixtures") {
			t.Errorf("caller %q: a red names its test: %q", caller, lines)
		}
		if r := g.receipt(t, FloorFastReceiptFile); r.Outcome != guardRed || r.Cause != "" {
			t.Errorf("caller %q: receipt = %+v", caller, r)
		}
	}
	g := newGuardFixture(t, enforcePolicy)
	if lines := g.tier(&countingPack{}, time.Second, steadyKey("a")).check(context.Background(), g.in); lines != nil {
		t.Fatalf("a green run gives no line: %q", lines)
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Outcome != guardGreen || r.Cause != "" || r.Tries != 1 {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_AtShadowARedWouldRefuse(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, shadowPolicy)
	red := &countingPack{reds: []string{ratchetRedName}, err: errors.New("exit status 1")}
	if lines := g.tier(red, time.Second, steadyKey("a")).check(context.Background(), g.in); lines != nil {
		t.Fatalf("shadow gives no line: %q", lines)
	}
	if sigs := g.shadowSignals(); len(sigs) != 1 || sigs[0].Fields["would_refuse"] != "true" || sigs[0].Fields["outcome"] != guardRed {
		t.Fatalf("signals = %+v", sigs)
	}
}

func TestFastGuardTier_AtShadowAnUnjudgedRunWouldRefuseOnlyForTheGateCaller(t *testing.T) {
	t.Parallel()
	for caller, want := range map[signalcenter.LockCaller]string{signalcenter.LockCallerGate: "true", signalcenter.LockCallerBeforeClose: "false"} {
		g := newGuardFixture(t, shadowPolicy)
		pack := &countingPack{err: errors.New("boom")}
		g.tier(pack, time.Second, steadyKey("a")).check(verifylock.WithCaller(context.Background(), caller, "t"), g.in)
		if sigs := g.shadowSignals(); len(sigs) != 1 || sigs[0].Fields["would_refuse"] != want || sigs[0].Fields["caller"] != string(caller) {
			t.Fatalf("%s: signals = %+v, want would_refuse=%s", caller, sigs, want)
		}
	}
}

func TestFastGuardTier_TheBeforeCloseCallerRunsOnlyWithAFullBudgetLeftAndNeverGetsAnUnjudgedLine(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	pack := &countingPack{}
	short, cancel := context.WithTimeout(verifylock.WithCaller(context.Background(), signalcenter.LockCallerBeforeClose, "t"), 100*time.Millisecond)
	defer cancel()
	if lines := g.tier(pack, time.Second, steadyKey("a")).check(short, g.in); lines != nil || pack.calls.Load() != 0 {
		t.Fatalf("a short window skips the pack: lines=%q calls=%d", lines, pack.calls.Load())
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Outcome != guardUnjudged || r.Cause != causeWindow || r.Tries != 0 {
		t.Fatalf("receipt = %+v", r)
	}

	long, cancelLong := context.WithTimeout(verifylock.WithCaller(context.Background(), signalcenter.LockCallerBeforeClose, "t"), time.Hour)
	defer cancelLong()
	failing := &countingPack{err: errors.New("exit status 2")}
	if lines := g.tier(failing, time.Second, steadyKey("a")).check(long, g.in); lines != nil || failing.calls.Load() != 1 {
		t.Fatalf("a long window runs the pack and an unjudged result gives the builder no line: lines=%q calls=%d", lines, failing.calls.Load())
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Cause != causeError {
		t.Fatalf("receipt = %+v", r)
	}

	gate := newGuardFixture(t, enforcePolicy)
	gateLines := gate.tier(&countingPack{err: errors.New("exit status 2")}, time.Second, steadyKey("a")).check(context.Background(), gate.in)
	if len(gateLines) != 1 || !strings.Contains(gateLines[0], "guards unjudged (error)") {
		t.Fatalf("the gate caller gets the line for the same result: %q", gateLines)
	}
}

func TestFastGuardTier_ABeforeCloseCallerWithNoDeadlineStillRuns(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	pack := &countingPack{}
	ctx := verifylock.WithCaller(context.Background(), signalcenter.LockCallerBeforeClose, "t")
	g.tier(pack, time.Second, steadyKey("a")).check(ctx, g.in)
	if pack.calls.Load() != 1 {
		t.Fatalf("calls = %d", pack.calls.Load())
	}
}

func TestFastGuardTier_ATreeThatNoKeyCanNameIsUnjudged(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	lines := g.tier(&countingPack{}, time.Second, missingKey).check(context.Background(), g.in)
	if len(lines) != 1 || !strings.Contains(lines[0], "guards unjudged (no_key)") {
		t.Fatalf("lines = %q", lines)
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Cause != causeNoKey || r.Tree != "" {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_ATreeThatMovedDuringTheRunIsUnjudgedWithARealWorktreeEdit(t *testing.T) {
	t.Parallel()
	r := newReceiptRepo(t)
	g := newGuardFixture(t, enforcePolicy)
	g.in.Worktree, g.in.Workspace = r.repo.Dir, r.workspace
	g.workspace = r.workspace
	pack := &countingPack{during: func() { writeFileAt(t, filepath.Join(r.repo.Dir, "edit.txt"), "edited while the pack ran\n") }}
	gate := fastGuardTier{run: pack.run, budget: time.Minute, key: ReceiptTreeKey}
	lines := gate.check(context.Background(), g.in)
	if len(lines) != 1 || !strings.Contains(lines[0], "guards unjudged (tree_moved)") {
		t.Fatalf("lines = %q", lines)
	}
	if rc := g.receipt(t, FloorFastReceiptFile); rc.Outcome != guardUnjudged || rc.Cause != causeTreeMoved {
		t.Fatalf("receipt = %+v", rc)
	}
}

func TestFastGuardTier_WhenThePackGateIsOffNothingRunsAndTheReceiptSaysNotRun(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, `{"gates": {"floor_guard_tier": {"stage": "enforce"}, "repo_contract_gate": "off"}}`)
	pack := &countingPack{}
	if lines := g.tier(pack, time.Second, steadyKey("a")).check(context.Background(), g.in); lines != nil || pack.calls.Load() != 0 {
		t.Fatalf("lines=%q calls=%d", lines, pack.calls.Load())
	}
	if r := g.receipt(t, FloorFastReceiptFile); r.Cause != causeNotRun {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestFastGuardTier_AnEmptyWorktreeRunsNothingAndWritesNothing(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, enforcePolicy)
	g.in.Worktree = ""
	pack := &countingPack{}
	if lines := g.tier(pack, time.Second, steadyKey("a")).check(context.Background(), g.in); lines != nil || pack.calls.Load() != 0 {
		t.Fatalf("lines=%q calls=%d", lines, pack.calls.Load())
	}
	if _, ok := readFloorReceipt(g.workspace, FloorFastReceiptFile); ok {
		t.Fatal("no receipt for a floor with no worktree")
	}
}

func TestFloorGuardTierStage_ReadsThePolicyOfTheWorktreeWhenThereIsNoProjectRoot(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, "")
	writeFileAt(t, filepath.Join(g.in.Worktree, ".evolve", "policy.json"), enforcePolicy)
	g.in.ProjectRoot = ""
	if got := floorGuardTierStage(g.in); got != config.StageEnforce {
		t.Fatalf("stage = %v", got)
	}
}

func TestFastGuardFloorChecks_BuildsTheTierWithTheSixtySecondBudget(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, offPolicy)
	if lines := FastGuardFloorChecks((&countingPack{}).run)(context.Background(), g.in); lines != nil {
		t.Fatalf("lines = %q", lines)
	}
	if fastGuardBudget != 60*time.Second {
		t.Fatalf("the budget is 60 s: %s", fastGuardBudget)
	}
}

func TestFastGuardTier_ThePackIsHandedTheChangedPathsOrTheWholeBySetWhenTheyCannotBeRead(t *testing.T) {
	t.Parallel()
	g := newGuardFixture(t, shadowPolicy)
	var got []string
	tier := fastGuardTier{budget: time.Second, key: steadyKey("a"), run: func(_ context.Context, _, _ string, changed []string) ([]string, string, error) {
		got = changed
		return nil, "", nil
	}}
	tier.check(context.Background(), g.in)
	if len(got) != 1 || got[0] != repocontract.WholeRepository {
		t.Fatalf("changed = %v", got)
	}
}
