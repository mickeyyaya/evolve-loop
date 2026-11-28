package core

import (
	"context"
	"testing"
)

func TestPendingAuditedChange_ASecondMainMoveAfterARebindStillHoldsTheAuditedChange(t *testing.T) {
	t.Parallel()

	fx := pendedAuditedLane(t)
	o := NewOrchestrator(&fakeStorage{}, &fakeLedger{entries: []LedgerEntry{headMovedAuditRow(fx)}}, buildRunners(nil))
	if declined := o.commitPendingAuditedChange(context.Background(), fx.root, unwindCycle, fx.cycleState()); declined != "" {
		t.Fatalf("first move: declined = %q", declined)
	}
	fx.git("-c", "commit.gpgsign=false", "rebase", "-q", fx.newBase)
	fx.git("reset", "-q", "--soft", fx.newBase)
	secondMain := fx.landOnMain("later.txt", "a second peer landing\n")
	cs := fx.cycleState()
	cs.WorktreeBaseSHA = fx.newBase

	change, pending, declined := o.pendingAuditedChange(context.Background(), fx.root, cs)

	if !pending || declined != "" || change.Tree != fx.auditedTree {
		t.Fatalf("pendingAuditedChange on lane HEAD %s over second main %s = (%+v, %v, %q); want the audited change %s held without a re-audit", fx.newBase, secondMain, change, pending, declined, fx.auditedTree)
	}
}
