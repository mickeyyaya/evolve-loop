package integration

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/overlap"
)

type headsWorld struct {
	t      *testing.T
	origin *gittest.Repo
	plane  *gittest.Repo
	repo   Repo
	base   string
}

func newHeadsWorld(t *testing.T) *headsWorld {
	t.Helper()
	seed := gittest.Fixture(t)
	for _, f := range []string{"a.txt", "b.txt", "c.txt"} {
		seed.Write(f, "base\n")
	}
	seed.Git("add", "-A")
	seed.Git("commit", "-q", "-m", "seed")
	origin := gittest.Bare(t)
	seed.Git("push", "-q", origin.Dir, "main")
	plane := gittest.Clone(t, origin.Dir)
	return &headsWorld{t: t, origin: origin, plane: plane, repo: Repo{Dir: plane.Dir, Git: SysGit()}, base: seed.Git("rev-parse", "HEAD")}
}

type laneEdit struct {
	file, body, message string
}

func (w *headsWorld) commits(t *testing.T, edits ...laneEdit) []string {
	t.Helper()
	clone := gittest.Clone(t, w.origin.Dir)
	var shas []string
	for _, e := range edits {
		clone.Write(e.file, e.body)
		clone.Git("add", "-A")
		clone.Git("commit", "-q", "-m", e.message)
		shas = append(shas, clone.Git("rev-parse", "HEAD"))
	}
	w.plane.Git("fetch", "-q", clone.Dir, shas[len(shas)-1])
	return shas
}

func (w *headsWorld) deliver(t *testing.T, cycle int, ref string, edits ...laneEdit) DeliverableRecord {
	t.Helper()
	shas := w.commits(t, edits...)
	rec := DeliverableRecord{
		Wave: "1", Cycle: cycle, Trailer: CycleTrailer(cycle), LaneRef: ref,
		Audit:       AuditBinding{TreeSHA: strings.Repeat("1", 40), ArtifactSHA: strings.Repeat("a", 64)},
		Scope:       []string{edits[0].file},
		Risk:        "low",
		DeliveredAt: time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC),
	}
	for _, sha := range shas {
		patch, err := w.repo.PatchID(context.Background(), sha)
		if err != nil {
			t.Fatal(err)
		}
		rec.Commits = append(rec.Commits, CommitIdentity{SHA: sha, BaseSHA: w.base, PatchID: patch})
	}
	if ref != "" {
		w.plane.Git("branch", "-f", ref, shas[len(shas)-1])
	}
	return rec
}

func (w *headsWorld) moveLane(t *testing.T, ref string, edits ...laneEdit) {
	t.Helper()
	shas := w.commits(t, edits...)
	w.plane.Git("branch", "-f", ref, shas[len(shas)-1])
}

func (w *headsWorld) dropLane(ref string) { w.plane.Git("branch", "-D", ref) }

func (w *headsWorld) heads() LaneHeads { return LaneHeads{Repo: w.repo} }

func TestLaneHeads_APatchIdMismatchEjectsWithTheHeadCause(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "rewritten after delivery\n", "lane 11"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 1 {
		t.Fatalf("Heads = %v, %v; want one ejection", ejected, err)
	}
	var changed *LanePatchesChangedError
	if ejected[0].Cause != CauseHead || ejected[0].Cycle != 11 || !errors.As(ejected[0].Err, &changed) {
		t.Fatalf("ejection = %+v, want cause %q for cycle 11 with a LanePatchesChangedError", ejected[0], CauseHead)
	}
	if changed.Cycle != 11 || changed.Ref != "lane/11" || len(changed.Want) != 1 || len(changed.Got) != 1 || changed.Want[0] == changed.Got[0] {
		t.Fatalf("fault = %+v, want cycle 11, ref lane/11 and two different patch ids", changed)
	}
	if changed.Want[0] != rec.Commits[0].PatchID {
		t.Fatalf("fault Want = %v, want the record patch id %s", changed.Want, rec.Commits[0].PatchID)
	}
}

func TestLaneHeads_ARetryWithANewShaAndTheSamePatchIdsIsNotEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11 retried with a new message"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want nothing: the patch ids match", ejected, err)
	}
}

func TestLaneHeads_ATwoCommitLaneWhoseSecondCommitChangedIsEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "first\n", "one"}, laneEdit{"b.txt", "second\n", "two"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "first\n", "one"}, laneEdit{"b.txt", "other second\n", "two"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 1 || ejected[0].Cycle != 11 {
		t.Fatalf("Heads = %v, %v; want one ejection of cycle 11", ejected, err)
	}
}

func TestLaneHeads_AnUnchangedTwoCommitLaneIsNotEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "first\n", "one"}, laneEdit{"b.txt", "second\n", "two"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want an unchanged two-commit lane kept", ejected, err)
	}
}

func TestLaneHeads_ARecordWithALaneRefAndNoCommitsIsSkipped(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "first\n", "one"})
	rec.Commits = nil

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want a record without commits skipped", ejected, err)
	}
}

func TestLaneHeads_ALaneWithAnExtraCommitIsEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "first\n", "one"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "first\n", "one"}, laneEdit{"c.txt", "smuggled\n", "two"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 1 {
		t.Fatalf("Heads = %v, %v; want the extra commit ejected", ejected, err)
	}
}

func TestLaneHeads_AGoneLaneRefIsNotAFault(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.dropLane("lane/11")

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want no ejection for a gone ref", ejected, err)
	}
}

func TestLaneHeads_AnotherBranchUnderTheSamePrefixIsNotTheLaneRef(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.dropLane("lane/11")
	other := w.commits(t, laneEdit{"a.txt", "someone else\n", "other lane"})
	w.plane.Git("branch", "lane/11/other", other[0])

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want the gone lane/11 ignored, not matched to lane/11/other", ejected, err)
	}
}

func TestLaneHeads_ARecordWithNoLaneRefIsSkippedWithoutAGitCall(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "", laneEdit{"a.txt", "lane A\n", "lane 11"})
	var calls atomic.Int32
	h := LaneHeads{Repo: Repo{Dir: w.plane.Dir, Git: func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		calls.Add(1)
		return SysGit()(ctx, dir, stdin, args...)
	}}}

	ejected, err := h.Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 || calls.Load() != 0 {
		t.Fatalf("Heads = %v, %v after %d git calls; want nothing and no call", ejected, err, calls.Load())
	}
}

func TestLaneHeads_AConsoleRecordIsSkipped(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	rec.Source, rec.PR = SourceConsolePR, 77
	rec.Commits[0].PatchID = strings.Repeat("0", 40)

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want a console record skipped", ejected, err)
	}
}

var errHeadsGit = errors.New("git broke")

func failingOn(verb string) GitFunc {
	return func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if len(args) > 0 && args[0] == verb {
			return "", errHeadsGit
		}
		return SysGit()(ctx, dir, stdin, args...)
	}
}

func TestLaneHeads_AGitFailureIsReturnedAndNeverEjects(t *testing.T) {
	for _, verb := range []string{"for-each-ref", "rev-list", "diff-tree"} {
		t.Run(verb, func(t *testing.T) {
			w := newHeadsWorld(t)
			rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
			h := LaneHeads{Repo: Repo{Dir: w.plane.Dir, Git: failingOn(verb)}}

			ejected, err := h.Heads(context.Background(), []DeliverableRecord{rec})

			if !errors.Is(err, errHeadsGit) || len(ejected) != 0 {
				t.Fatalf("Heads = %v, %v; want the git error and no ejection", ejected, err)
			}
		})
	}
}

func TestLaneHeads_EachMemberIsJudgedOnItsOwnLane(t *testing.T) {
	w := newHeadsWorld(t)
	good := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	bad := w.deliver(t, 12, "lane/12", laneEdit{"b.txt", "lane B\n", "lane 12"})
	w.moveLane(t, "lane/12", laneEdit{"b.txt", "rewritten\n", "lane 12"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{good, bad})

	if err != nil || len(ejected) != 1 || ejected[0].Cycle != 12 {
		t.Fatalf("Heads = %v, %v; want only cycle 12 ejected", ejected, err)
	}
}

func TestLanePatchesChangedError_IsAnErrorThatTheBriefCanPrint(t *testing.T) {
	fault := &LanePatchesChangedError{Cycle: 11, Ref: "lane/11", Want: []string{"want-patch-1", "want-patch-2"}, Got: []string{"got-patch-1"}}
	ej := withErr(ejectionOf(DeliverableRecord{Cycle: fault.Cycle}, CauseHead), fault)

	brief := ej.Brief()

	for _, named := range append(append([]string{fault.Ref}, fault.Want...), fault.Got...) {
		if !strings.Contains(brief, named) {
			t.Errorf("the brief does not name %q:\n%s", named, brief)
		}
	}
	var typed *LanePatchesChangedError
	if !errors.As(ej.Err, &typed) || typed != fault {
		t.Fatalf("the ejection carries %v, want the typed fault", ej.Err)
	}
}

func TestDeliverableRecord_LaneRefRoundTripsAndAnOldRecordStillReads(t *testing.T) {
	dir := t.TempDir()
	rec := onceRecord(5, "p1", "sha1")
	rec.LaneRef = "lane/5"
	path, err := WriteRecord(dir, rec)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ReadRecord(path)
	if err != nil || got.LaneRef != "lane/5" {
		t.Fatalf("ReadRecord = %+v, %v; want LaneRef lane/5", got, err)
	}
	old := onceRecord(6, "p2", "sha2")
	oldPath, err := WriteRecord(dir, old)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ReadRecord(oldPath); err != nil || got.LaneRef != "" {
		t.Fatalf("old record = %+v, %v; want empty LaneRef", got, err)
	}
}

func TestWriteOnce_ASamePatchRetryOnAnotherLaneRefIsStillANoOp(t *testing.T) {
	rec := onceRecord(5, "p1", "sha1")
	rec.LaneRef = "lane/first"
	dir, path, before, stamp := deliveredOnce(t, rec)
	again := onceRecord(5, "p1", "sha2")
	again.LaneRef = "lane/second"

	if _, err := WriteRecordWith(dir, again, WriteOnce); err != nil {
		t.Fatalf("same-patch retry = %v, want a no-op", err)
	}

	requireRecordUntouched(t, dir, path, before, stamp)
}

func TestMerger_ALaneHeadsMismatchStopsTheMemberBeforeMainMoves(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "rewritten\n", "lane 11"})
	before := w.origin.Git("rev-parse", "main")
	var ejectedCycles []int
	m := Merger{
		CI: stubCI{verdict: Green}, Main: GitMain{Repo: w.repo},
		Compose: laneHeadsCompose(w),
		Heads:   w.heads().Heads,
		Eject: func(_ context.Context, r DeliverableRecord, _ error) error {
			ejectedCycles = append(ejectedCycles, r.Cycle)
			return nil
		},
	}

	out, err := m.Land(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(out.Landed) != 0 || len(ejectedCycles) != 1 || ejectedCycles[0] != 11 {
		t.Fatalf("Land = %+v, %v, ejected %v; want cycle 11 ejected and nothing landed", out, err, ejectedCycles)
	}
	if after := w.origin.Git("rev-parse", "main"); after != before {
		t.Fatalf("origin main moved from %s to %s", before, after)
	}
}

func laneHeadsCompose(w *headsWorld) func(context.Context, []DeliverableRecord) (Composition, error) {
	batcher := LaneBatcher{Repo: w.repo, Wave: "1", Composer: Composer{
		Repo: w.repo,
		Gate: func(context.Context, string, overlap.Tier) error { return nil },
	}}
	return batcher.For(PendingBatch{Pool: 1, Index: 1, Base: w.base})
}

func (w *headsWorld) advanceMain(t *testing.T, file, body string) {
	t.Helper()
	other := gittest.Clone(t, w.origin.Dir)
	other.Write(file, body)
	other.Git("add", "-A")
	other.Git("commit", "-q", "-m", "console commit")
	other.Git("push", "-q", "origin", "main")
	w.plane.Git("fetch", "-q", "origin", "main")
}

func TestLaneHeads_ARebasedSamePatchRetryOnANewerMainIsNotEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.advanceMain(t, "c.txt", "console\n")
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11 rebuilt on the newer main"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want the rebased same-patch retry kept: the commits of main are not the lane", ejected, err)
	}
}

func TestLaneHeads_ARebasedLaneWhosePatchChangedIsStillEjected(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.advanceMain(t, "c.txt", "console\n")
	w.moveLane(t, "lane/11", laneEdit{"a.txt", "rewritten\n", "lane 11 rebuilt on the newer main"})

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	var changed *LanePatchesChangedError
	if err != nil || len(ejected) != 1 || !errors.As(ejected[0].Err, &changed) || len(changed.Got) != 1 {
		t.Fatalf("Heads = %v, %v; want one ejection that lists only the lane commit", ejected, err)
	}
}

func TestLaneHeads_AMissingMainRefIsReturnedAndNeverEjects(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	w.plane.Git("update-ref", "-d", originMainRef)

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err == nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want an error when the main ref of the batch is gone", ejected, err)
	}
}

func TestRepo_LaneCommitsListsTheCommitsOldestFirstWithTheirPatchIdsAndSkipsWhatTheExcludesHold(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "one\n", "one"}, laneEdit{"b.txt", "two\n", "two"})

	all, err := w.repo.LaneCommits(context.Background(), rec.Commits[1].SHA, w.base)
	first, err2 := w.repo.LaneCommits(context.Background(), rec.Commits[1].SHA, rec.Commits[0].SHA)

	if err != nil || err2 != nil || len(all) != 2 || len(first) != 1 {
		t.Fatalf("LaneCommits = %v %v, %v %v", all, err, first, err2)
	}
	if all[0].SHA != rec.Commits[0].SHA || all[1].SHA != rec.Commits[1].SHA || all[0].PatchID != rec.Commits[0].PatchID || all[1].PatchID != rec.Commits[1].PatchID {
		t.Fatalf("commits = %+v, want the record order and patch ids", all)
	}
	if first[0].SHA != rec.Commits[1].SHA {
		t.Fatalf("excluding the first commit left %+v", first)
	}
}

func TestLaneHeads_TheBaseOfTheRecordStillBoundsTheLaneWhenTheMainRefIsBehindIt(t *testing.T) {
	w := newHeadsWorld(t)
	rec := w.deliver(t, 11, "lane/11", laneEdit{"a.txt", "lane A\n", "lane 11"})
	orphan := w.plane.Git("commit-tree", "-m", "unrelated root", "4b825dc642cb6eb9a060e54bf8d69288fbee4904")
	w.plane.Git("update-ref", originMainRef, orphan)

	ejected, err := w.heads().Heads(context.Background(), []DeliverableRecord{rec})

	if err != nil || len(ejected) != 0 {
		t.Fatalf("Heads = %v, %v; want only the lane commits compared, bounded by the record base", ejected, err)
	}
}
