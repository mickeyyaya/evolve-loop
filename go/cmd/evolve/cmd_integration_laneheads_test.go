package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

func TestEnforceMerger_ChecksTheLaneRefOfEachMemberBeforeMainMoves(t *testing.T) {
	t.Parallel()
	s := newStopJourney(t, "enforce")
	base := s.work.Git("rev-parse", "HEAD")
	s.work.Git("checkout", "-q", "-b", "lane/9", "main")
	s.work.Write("lane.txt", "lane nine\n")
	s.work.Git("add", ".")
	s.work.Git("commit", "-q", "-m", "lane nine")
	sha := s.work.Git("rev-parse", "HEAD")
	s.work.Git("checkout", "-q", "main")
	rec := integration.DeliverableRecord{
		Wave: "1", Cycle: 9, Trailer: integration.CycleTrailer(9), LaneRef: "lane/9",
		Commits: []integration.CommitIdentity{{SHA: sha, BaseSHA: base, PatchID: strings.Repeat("0", 40)}},
	}
	var warn bytes.Buffer

	merger := s.env.enforceMerger(s.root, &warn)

	if merger.Heads == nil {
		t.Fatal("the enforce merger has no Heads, so a rewritten lane is never ejected")
	}
	ejected, err := merger.Heads(context.Background(), []integration.DeliverableRecord{rec})
	var changed *integration.LanePatchesChangedError
	if err != nil || len(ejected) != 1 || ejected[0].Cause != integration.CauseHead || !errors.As(ejected[0].Err, &changed) {
		t.Fatalf("Heads = %v, %v; want one head-move ejection with a LanePatchesChangedError", ejected, err)
	}
	if changed.Ref != "lane/9" || changed.Cycle != 9 {
		t.Fatalf("fault = %+v, want cycle 9 and ref lane/9", changed)
	}
}
