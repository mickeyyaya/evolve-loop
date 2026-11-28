package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciparity"
	"github.com/mickeyyaya/evolve-loop/go/internal/ipcenv"
)

type mainMove func(fx *shippedLane) string

type shipAttempt struct {
	code        ShipErrorCode
	move        mainMove
	commitFirst bool
}

type movingMainShip struct {
	fx       *shippedLane
	attempts []shipAttempt
	order    *[]string
	calls    int
}

func (s *movingMainShip) Name() string { return string(PhaseShip) }

func (s *movingMainShip) Run(_ context.Context, req PhaseRequest) (PhaseResponse, error) {
	*s.order = append(*s.order, "ship")
	s.calls++
	if s.calls > len(s.attempts) {
		return PhaseResponse{Phase: string(PhaseShip), Verdict: VerdictPASS, ArtifactsDir: req.Workspace}, nil
	}
	attempt := s.attempts[s.calls-1]
	if attempt.commitFirst {
		s.fx.shipTheLane()
	}
	tip := attempt.move(s.fx)
	if attempt.code == CodeGitFleetRebaseNeeded {
		return PhaseResponse{}, NewShipError(CodeGitFleetRebaseNeeded, ShipClassTransient, StageAtomicShip, "peer moved main", "current", tip)
	}
	return PhaseResponse{}, NewShipError(CodeAuditBindingHeadMoved, ShipClassPrecondition, StageVerifyClass,
		"git HEAD has moved since audit", "audited", req.WorktreeBaseSHA, "current", tip)
}

func (fx *shippedLane) shipTheLane() {
	fx.write(".evolve/inbox/consumed/item.json", "{\"id\":\"item\",\"consumed_by\":\"cycle-42\"}\n")
	if err := os.Remove(filepath.Join(fx.worktree, inboxItem)); err != nil {
		fx.t.Fatal(err)
	}
	fx.commitAll("ship cycle 42")
}

func (fx *shippedLane) landNextOnMain(rel, body string) string {
	peer := filepath.Join(fx.root, "peer")
	if _, err := os.Stat(peer); err != nil {
		return fx.landOnMain(rel, body)
	}
	fx.t.Helper()
	if err := os.WriteFile(filepath.Join(peer, rel), []byte(body), 0o644); err != nil {
		fx.t.Fatal(err)
	}
	run := func(args ...string) string {
		out, err := execGit(peer, args...)
		if err != nil {
			fx.t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return out
	}
	run("add", "-A")
	run("commit", "-q", "-m", "later peer")
	return run("rev-parse", "HEAD")
}

func execGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func mainAlreadyMoved(fx *shippedLane) string { return fx.newBase }

func landsOnMain(rel, body string) mainMove {
	return func(fx *shippedLane) string { return fx.landNextOnMain(rel, body) }
}

func runMovedMainChain(t *testing.T, fx *shippedLane, fleetWidth string, attempts ...shipAttempt) headMovedOutcome {
	t.Helper()
	out := headMovedOutcome{storage: &fakeStorage{
		state: State{LastCycleNumber: unwindCycle},
		cycleState: CycleState{
			CycleID: unwindCycle, RunID: unwindRunID, WorkspacePath: fx.workspace,
			ActiveWorktree: fx.worktree, WorktreeBaseSHA: fx.base,
			ExplanationDocumentationVersion: fx.cycleState().ExplanationDocumentationVersion,
			CompletedPhases:                 []string{"scout", "triage", "build", "audit"},
			AuditDispatches:                 1,
		},
	}}
	runners := buildRunners(nil)
	runners[PhaseShip] = &movingMainShip{fx: fx, attempts: attempts, order: &out.order}
	for _, phase := range []Phase{PhaseAudit, PhaseBuild} {
		runners[phase] = orderedRunner{PhaseRunner: &fakeRunner{name: string(phase)}, name: string(phase), order: &out.order}
	}
	center, events := recordingCenter()
	out.signals = events
	o := NewOrchestrator(out.storage, &fakeLedger{entries: []LedgerEntry{headMovedAuditRow(fx)}}, runners,
		WithWorktreeProvisioner(&fakeWorktree{path: fx.worktree}),
		WithSignalCenter(center),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			return allComposedGatesPass()
		}),
		WithCompositionVerdictWriter(func(_ string, in CompositionVerdictInput) error {
			out.carries = append(out.carries, in)
			return nil
		}),
	)
	out.result, out.err = o.RunCycleFromPhase(context.Background(),
		CycleRequest{ProjectRoot: fx.root, GoalHash: "second-move", Env: map[string]string{ipcenv.FleetWidthKey: fleetWidth}},
		&ResumePoint{Phase: string(PhaseShip), CycleID: unwindCycle})
	return out
}

func headMovedAfterTheCarry(move mainMove) shipAttempt {
	return shipAttempt{code: CodeAuditBindingHeadMoved, move: move}
}

func requireCarryOf(t *testing.T, fx *shippedLane, carry CompositionVerdictInput, head string) {
	t.Helper()
	if carry.Method != identicalRebaseMethod || carry.GitHead != head || carry.AuditedBase != fx.base || carry.AuditedTreeSHA != fx.auditedTree || carry.PatchID == "" {
		t.Fatalf("carry = %+v, want an identical-rebase record that binds the audit of %s on %s to main %s", carry, fx.auditedTree, fx.base, head)
	}
}

func requireRecoveryPaths(t *testing.T, out headMovedOutcome, want ...string) {
	t.Helper()
	var got []string
	for _, fields := range recoveryPaths(*out.signals) {
		got = append(got, fields[FieldRecoveryPath])
	}
	if !slices.Equal(got, want) {
		t.Fatalf("recovery paths = %v, want %v", got, want)
	}
}

func TestRunCycleFromPhase_ASecondMovedMainAfterARebindRebindsAgainWithoutAnAuditRound(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	var second string
	out := runMovedMainChain(t, fx, "3",
		headMovedAfterTheCarry(mainAlreadyMoved),
		headMovedAfterTheCarry(func(fx *shippedLane) string {
			second = fx.landNextOnMain("later.txt", "a second peer landing\n")
			return second
		}))

	if out.err != nil {
		t.Fatalf("a second moved main under an unchanged lane must recover, got %v", out.err)
	}
	requireOrder(t, out.order, "ship", "ship", "ship")
	if len(out.carries) != 2 {
		t.Fatalf("carries = %+v, want one identical-rebase record for each moved main", out.carries)
	}
	requireCarryOf(t, fx, out.carries[0], fx.newBase)
	requireCarryOf(t, fx, out.carries[1], second)
	if tree := fx.git("write-tree"); out.carries[1].TreeStateSHA != tree {
		t.Fatalf("second carry names tree %s, want the pended tree %s", out.carries[1].TreeStateSHA, tree)
	}
	if head := fx.git("rev-parse", "HEAD"); head != second {
		t.Fatalf("worktree HEAD = %s, want the lane pending on the second main %s", head, second)
	}
	if got := auditRoundsRead(t, fx, out.storage.cycleState); got != 1 {
		t.Fatalf("the spend reader counts %d audit round(s), want 1: neither re-bind is an audit round", got)
	}
	requireRecoveryPaths(t, out, recoveryPathRebind, recoveryPathRebind)
}

func TestRunCycleFromPhase_AFourthMovedMainAuditsAgainAfterThreeCarries(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	var tips []string
	land := func(rel string) mainMove {
		return func(fx *shippedLane) string {
			tip := fx.landNextOnMain(rel, "a later peer landing\n")
			tips = append(tips, tip)
			return tip
		}
	}
	out := runMovedMainChain(t, fx, "5",
		headMovedAfterTheCarry(mainAlreadyMoved),
		headMovedAfterTheCarry(land("second.txt")),
		headMovedAfterTheCarry(land("third.txt")),
		headMovedAfterTheCarry(land("fourth.txt")))

	if out.err != nil {
		t.Fatalf("the re-audit route must still recover, got %v", out.err)
	}
	requireOrder(t, out.order, "ship", "ship", "ship", "ship", "audit", "ship")
	if len(out.carries) != 3 {
		t.Fatalf("carries = %+v, want exactly three: the chain stops at three hops", out.carries)
	}
	requireCarryOf(t, fx, out.carries[2], tips[1])
	if got := auditRoundsRead(t, fx, out.storage.cycleState); got != 2 {
		t.Fatalf("the spend reader counts %d audit round(s), want 2: the fourth moved main pays its audit round", got)
	}
	requireRecoveryPaths(t, out, recoveryPathRebind, recoveryPathRebind, recoveryPathRebind, RecoveryPathReaudit)
	if reason := recoveryPaths(*out.signals)[3]["reason"]; reason == "" {
		t.Fatal("the fourth hop re-audits without naming why")
	}
}

type hopChain struct {
	fx      *shippedLane
	o       *Orchestrator
	cs      CycleState
	carries []CompositionVerdictInput
	hops    int
}

func newHopChain(fx *shippedLane) *hopChain {
	c := &hopChain{fx: fx, cs: fx.cycleState()}
	c.o = NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{headMovedAuditRow(fx)}}, buildRunners(nil),
		WithCompositionSnapshot(func(context.Context, string, string) (CompositionAuditSnapshot, error) {
			return CompositionAuditSnapshot{LaneAuditRef: "audit-ref"}, nil
		}),
		WithCompositionGateRunner(func(context.Context, string) map[string]ciparity.GateOutcome {
			return allComposedGatesPass()
		}),
		WithCompositionVerdictWriter(func(_ string, in CompositionVerdictInput) error {
			c.carries = append(c.carries, in)
			return nil
		}),
	)
	return c
}

func (c *hopChain) recoverAfterMainMovesTo(tip string, code ShipErrorCode) (Phase, bool) {
	se := NewShipError(CodeAuditBindingHeadMoved, ShipClassPrecondition, StageVerifyClass, "git HEAD has moved since audit", "audited", c.cs.WorktreeBaseSHA, "current", tip)
	if code == CodeGitFleetRebaseNeeded {
		c.fx.shipTheLane()
		se = NewShipError(CodeGitFleetRebaseNeeded, ShipClassTransient, StageAtomicShip, "peer moved main", "current", tip)
	}
	next, recovering := c.o.RecoverWithCarryForTest(context.Background(), c.fx.root, unwindCycle, &c.cs, se, c.hops, 3)
	c.hops++
	return next, recovering
}

func TestRecoverFromShipError_ASecondMainMoveAtTheAtomicShipStageCarriesTheAuditedChangeAgain(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	chain := newHopChain(fx)
	if next, recovering := chain.recoverAfterMainMovesTo(fx.newBase, CodeAuditBindingHeadMoved); !recovering || next != PhaseShip {
		t.Fatalf("first hop = (%s, %v), want Ship", next, recovering)
	}
	second := fx.landNextOnMain("later.txt", "a second peer landing\n")

	next, recovering := chain.recoverAfterMainMovesTo(second, CodeGitFleetRebaseNeeded)

	if !recovering || next != PhaseShip {
		t.Fatalf("second hop = (%s, %v), want Ship with no Audit and no Build: the lane still holds the audited change", next, recovering)
	}
	if len(chain.carries) != 2 {
		t.Fatalf("carries = %+v, want one identical-rebase record for each moved main", chain.carries)
	}
	requireCarryOf(t, fx, chain.carries[1], second)
	fx.requirePendingLaneChangeOn(second)
	if chain.cs.WorktreeBaseSHA != second {
		t.Fatalf("cycle base = %s, want the second main %s", chain.cs.WorktreeBaseSHA, second)
	}
}

func TestRecoverFromShipError_ASecondHopThatTouchesALaneFileDoesNotCarry(t *testing.T) {
	t.Parallel()

	fx := newCommittedLane(t, "shared.txt", editSharedLine(1, "lane edit"), addPeerFile)
	fx.git("reset", "-q", "--soft", fx.base)
	chain := newHopChain(fx)
	if next, recovering := chain.recoverAfterMainMovesTo(fx.newBase, CodeAuditBindingHeadMoved); !recovering || next != PhaseShip {
		t.Fatalf("first hop = (%s, %v), want Ship", next, recovering)
	}
	second := fx.landNextOnMain("shared.txt", sharedText(12, "peer edit"))

	next, recovering := chain.recoverAfterMainMovesTo(second, CodeAuditBindingHeadMoved)

	if !recovering || (next != PhaseAudit && next != PhaseBuild) {
		t.Fatalf("second hop = (%s, %v), want Audit or Build: a peer changed a lane file, so the change is not the audited one", next, recovering)
	}
	if len(chain.carries) != 1 {
		t.Fatalf("carries = %+v, want only the first hop", chain.carries)
	}
}
