package integration

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/policy"
)

func rowSixActor(t *testing.T, w flushWorld, plane PlaneSync, shaA, base, liveHead string) (EnforceActor, DeliverableRecord) {
	t.Helper()
	patchA, err := w.repo.PatchID(context.Background(), shaA)
	if err != nil {
		t.Fatal(err)
	}
	rec := DeliverableRecord{
		Wave: "1", Cycle: 11, Trailer: CycleTrailer(11),
		Commits:     []CommitIdentity{{SHA: shaA, BaseSHA: base, PatchID: patchA}},
		Audit:       AuditBinding{TreeSHA: strings.Repeat("1", 40), ArtifactSHA: strings.Repeat("a", 64)},
		Scope:       []string{"lane.txt"},
		Risk:        "low",
		DeliveredAt: time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC),
	}
	comp := Composer{Repo: w.repo, Stage: policy.FleetIntegrationShadow}
	ports := &stubEnforcePorts{briefPath: filepath.Join(t.TempDir(), "brief.txt")}
	return EnforceActor{
		Repo: w.repo,
		Merger: Merger{
			CI:   journeyCI{verdict: Green},
			Main: GitMain{Repo: w.repo},
			Compose: func(ctx context.Context, recs []DeliverableRecord) (Composition, error) {
				b, err := w.repo.StartBatch(ctx, Batch{Wave: "1", Pool: 1, Index: 1, Base: liveHead})
				if err != nil {
					return Composition{}, err
				}
				st, cerr := comp.Compose(ctx, b, recs[0])
				if cerr != nil {
					return Composition{}, cerr
				}
				return Composition{Batch: st.Batch, Kept: recs}, nil
			},
		},
		Plane: plane, Requeue: ports, Briefs: ports, Promote: ports,
	}, rec
}

func rowSixFixture(t *testing.T) (flushWorld, string, string, string) {
	t.Helper()
	w := newFlushWorld(t)
	base := w.plane.Git("rev-parse", "HEAD")
	lane := w.other
	lane.Write("lane.txt", "from lane\n")
	lane.Git("add", "-A")
	lane.Git("commit", "-q", "-m", "lane work")
	shaA := lane.Git("rev-parse", "HEAD")
	w.plane.Git("fetch", "-q", lane.Dir, shaA)
	w.closeout(7)
	return w, shaA, base, base
}

func TestEnforceJourney_RowSix_ALocalBookkeepingCommitIsFlushedAndTheShipCountIsOne(t *testing.T) {
	t.Parallel()
	w, shaA, base, liveHead := rowSixFixture(t)
	locks := &lockLog{}
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo}, locks)
	actor, rec := rowSixActor(t, w, plane, shaA, base, liveHead)

	res, err := actor.Flush(context.Background(), PendingBatch{Pool: 1, Index: 1, Base: liveHead, Members: []DeliverableRecord{rec}})
	if err != nil || len(res.Failures) != 0 {
		t.Fatalf("Flush: %v, failures %v", err, res.Failures)
	}
	if got, want := w.plane.Git("rev-parse", "main"), w.origin.Git("rev-parse", "main"); got != want {
		t.Fatalf("plane main %s != origin main %s", got, want)
	}
	merged := 0
	for _, m := range res.Members {
		if m.Status == MemberMerged && m.Landed {
			merged++
		}
	}
	if merged != 1 {
		t.Fatalf("merged and landed members = %d, want 1", merged)
	}
	if _, err := os.Stat(filepath.Join(w.plane.Dir, ".evolve", "ship-journal.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the flush wrote a ship journal: %v", err)
	}
	if !strings.Contains(w.origin.Git("log", "--format=%s", "main"), "dossier: cycle-7 closeout") {
		t.Fatal("the closeout did not reach origin")
	}
}

func TestEnforceJourney_AFlushFailureKeepsTheMemberMergedAndRecordsOneFailure(t *testing.T) {
	t.Parallel()
	w, shaA, base, liveHead := rowSixFixture(t)
	plane := w.plan(&subjectProver{repo: w.repo}, &gitPusher{repo: w.repo, fail: errors.New("declined")}, &lockLog{})
	actor, rec := rowSixActor(t, w, plane, shaA, base, liveHead)

	res, err := actor.Flush(context.Background(), PendingBatch{Pool: 1, Index: 1, Base: liveHead, Members: []DeliverableRecord{rec}})
	if err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if m := res.Members[11]; m.Status != MemberMerged || !m.Landed {
		t.Fatalf("member = %+v, want merged and landed", m)
	}
	if len(res.Failures) != 1 || res.Failures[0].Step != stepPlaneSync {
		t.Fatalf("failures = %+v, want one plane sync failure", res.Failures)
	}
}
