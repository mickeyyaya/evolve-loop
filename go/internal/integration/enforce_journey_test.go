package integration

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEnforceJourney_FastForwardsCleanMemberAndRequeuesConflict(t *testing.T) {
	t.Run("row 2-4: one member fast-forwards, the conflicting member is requeued with its brief", func(t *testing.T) {
		w := newJourneyWorld(t, Green)
		recA := w.deliver(t, 11, "a.txt", "lane A\n")
		recB := w.deliver(t, 12, "b.txt", "lane B\n")
		w.consoleCommit(t, "b.txt", "console\n")
		actor := w.actor()

		res, err := actor.Flush(context.Background(), w.batch(recA, recB))
		if err != nil {
			t.Fatalf("Flush: %v", err)
		}
		if res.Members[11].Status != MemberMerged || !res.Members[11].Landed {
			t.Fatalf("member 11 = %+v, want merged and landed", res.Members[11])
		}
		if res.Members[12].Status != MemberEjected || res.Members[12].Landed {
			t.Fatalf("member 12 = %+v, want ejected and not landed", res.Members[12])
		}
		if w.originMain() != res.Batch.Tip || res.Batch.Tip == "" {
			t.Fatalf("origin main %s, batch tip %q: main must equal the batch tip", w.originMain(), res.Batch.Tip)
		}
		brief := w.ports.requeued[12]
		if brief == "" || brief != w.ports.briefs[12] || filepath.Dir(brief) != w.ports.briefDir {
			t.Fatalf("requeue brief = %q, written brief = %q", brief, w.ports.briefs[12])
		}
		if !slices.Equal(w.ports.promoted, []int{11}) {
			t.Fatalf("promoted = %v, want [11]", w.ports.promoted)
		}

		endRec, err := actor.WaveEnd(context.Background(), WaveRecord{Pool: 1, Epoch: 1, ShadowBase: w.base})
		if err != nil || len(endRec.Failures) != 0 {
			t.Fatalf("WaveEnd: err=%v failures=%v", err, endRec.Failures)
		}
		if gotPlane, gotOrigin := w.plane.Git("rev-parse", "main"), w.originMain(); gotPlane != gotOrigin {
			t.Fatalf("plane main %s != origin main %s", gotPlane, gotOrigin)
		}
		if raw, err := os.ReadFile(filepath.Join(w.plane.Dir, "a.txt")); err != nil || string(raw) != "lane A\n" {
			t.Fatalf("plane a.txt = %q, %v", raw, err)
		}
	})
}
