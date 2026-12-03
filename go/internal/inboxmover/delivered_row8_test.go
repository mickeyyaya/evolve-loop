package inboxmover

import (
	"errors"
	"testing"
)

func TestEnforceJourney_Row8_ADeliveredItemOfAnOpenBatchStaysRefusedAndIsNoOrphan(t *testing.T) {
	opts, root := claimsFixture(t)
	opts.Ledger = &recordingAppender{}
	writeHolderRun(t, root, holderRun{cycle: 1828, goal: "g", phase: "ship"})
	claimItem(t, root, 1828, "open-member")
	if _, err := ApplyCycleOutcome(opts, CycleOutcome{Cycle: 1828, Passed: true, Delivered: true, CommittedIDs: []string{"open-member"}}); err != nil {
		t.Fatal(err)
	}
	inOpenBatch := func(id string) bool { return id == "open-member" }
	reported := map[string]bool{}

	for wave := 1; wave <= 2; wave++ {
		orphans, err := ReportOrphanDelivered(opts, inOpenBatch, reported)
		released, sweepErr := ReleaseStaleClaims(opts, "boundary")
		_, claimErr := ClaimDispatchable(opts, "open-member", "1900")

		if err != nil || len(orphans) != 0 || sweepErr != nil || len(released) != 0 || !errors.Is(claimErr, ErrDelivered) {
			t.Fatalf("wave %d: orphans %v (%v), released %v (%v), claim %v; want no orphan, no release and ErrDelivered", wave, orphans, err, released, sweepErr, claimErr)
		}
	}
	mustExist(t, deliveredFile(root, "open-member"), "the open member stays delivered across waves")
}
