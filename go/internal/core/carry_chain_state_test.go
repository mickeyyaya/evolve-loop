package core

import (
	"context"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/cyclestate"
)

func TestRecordCarryHop_CountsEachHopOnTheBaseOfTheFirst(t *testing.T) {
	t.Parallel()

	cr := &cycleRun{cs: CycleState{WorktreeBaseSHA: "first"}}

	cr.recordCarryHop()
	cr.cs.WorktreeBaseSHA = "second"
	cr.recordCarryHop()

	if cr.cs.Carry.Hops != 2 || cr.cs.Carry.AuditedBase != "first" {
		t.Fatalf("carry = %+v, want two hops on the audited base first", cr.cs.Carry)
	}
}

func TestCarriedFromBase_FollowsTheChainOverTheCycleBase(t *testing.T) {
	t.Parallel()

	plain := CycleState{WorktreeBaseSHA: "lane-base"}
	chained := CycleState{WorktreeBaseSHA: "lane-base", Carry: &cyclestate.CarryChain{AuditedBase: "audited"}}

	if got := carriedFromBase(plain, "lane-base"); got != "lane-base" {
		t.Errorf("carriedFromBase without a chain = %q, want the cycle base", got)
	}
	if got := carriedFromBase(chained, "lane-base"); got != "audited" {
		t.Errorf("carriedFromBase with a chain = %q, want the audited base", got)
	}
}

func TestHeldAuditedTree_ATreeOfTheChainWinsOverTheAuditRow(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{headMovedAuditRow(fx)}}, buildRunners(nil))
	cs := fx.cycleState()

	audited, err := o.heldAuditedTree(context.Background(), cs)
	cs.Carry = &cyclestate.CarryChain{Hops: 1, Tree: "carried-tree"}
	carried, carriedErr := o.heldAuditedTree(context.Background(), cs)

	if err != nil || audited != fx.auditedTree {
		t.Errorf("heldAuditedTree without a chain = (%q, %v), want the audited tree %s", audited, err, fx.auditedTree)
	}
	if carriedErr != nil || carried != "carried-tree" {
		t.Errorf("heldAuditedTree with a chain = (%q, %v), want the tree of the chain", carried, carriedErr)
	}
}

func TestRecoveryPathRebind_IsThePathOfAShipThatCarries(t *testing.T) {
	t.Parallel()

	if got := recoveryPathOf(PhaseShip); got != RecoveryPathRebind {
		t.Fatalf("recoveryPathOf(ship) = %q, want %q", got, RecoveryPathRebind)
	}
}

func TestPendingAuditedChange_AFourthHopDeclinesAndNamesTheCap(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{headMovedAuditRow(fx)}}, buildRunners(nil))
	fx.git("-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "lane moved")
	cs := fx.cycleState()
	cs.WorktreeBaseSHA = fx.git("rev-parse", "HEAD")
	cs.Carry = &cyclestate.CarryChain{Hops: maxCarryHops}

	_, pending, declined := o.pendingAuditedChange(context.Background(), fx.root, cs)

	if !pending || !strings.Contains(declined, "carried over 3 moved mains") {
		t.Fatalf("pendingAuditedChange at the cap = (%v, %q), want a decline that names the cap", pending, declined)
	}
}
