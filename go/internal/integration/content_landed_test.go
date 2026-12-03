package integration

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	contentAlpha = "package alpha\n"
	contentBeta  = "package beta\n"
)

func (r *localRig) place(t *testing.T, rec DeliverableRecord) DeliverableRecord {
	t.Helper()
	r.f.g.Git("update-ref", "refs/evolve/pr/"+strconv.Itoa(rec.PR), "pr-"+strconv.Itoa(rec.PR))
	if _, err := WriteRecord(WaveDir(r.root, ConsoleWave), rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func (r *localRig) landUnitSevenBesideARecordOf(t *testing.T, message string, files map[string]string) DeliverableRecord {
	t.Helper()
	r.place(t, r.f.console(t, 7, "feat: unit 7", map[string]string{fileAlpha: contentAlpha}))
	later := r.place(t, r.f.console(t, 8, message, files))
	r.landPlaced(t, 7)
	return later
}

func (r *localRig) landPlaced(t *testing.T, pr int) {
	t.Helper()
	r.seedGreen(t, r.f.base)
	if _, err := r.land(t, pr); err != nil {
		t.Fatalf("Land: %v", err)
	}
	r.seedGreen(t, r.mainHead(t))
}

func (r *localRig) plan(t *testing.T, refs ...int) Plan {
	t.Helper()
	plan, err := r.train.Plan(context.Background(), refs)
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	return plan
}

func TestPlanAtLocalSettlesARecordWhoseContentIsOnMainAsLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	before := r.mainHead(t)

	plan := r.plan(t, 8)

	if !slices.Equal(refsOf(plan.Landed), []int{8}) {
		t.Fatalf("Landed = %v, want [8]", refsOf(plan.Landed))
	}
	if len(plan.Kept) != 0 || len(plan.Ejected) != 0 {
		t.Errorf("Kept = %d, Ejected = %d, want neither for a record that main holds", len(plan.Kept), len(plan.Ejected))
	}
	out, err := r.train.Land(context.Background(), plan)
	if err != nil || r.mainHead(t) != before {
		t.Fatalf("Land = %+v, %v: a record that main holds must not move main", out, err)
	}
	if len(out.Landed) != 0 || !r.record(t, 8).LandedLocal() {
		t.Errorf("Landed = %v, landed_local = %v, want the record settled as on main and no new landing", out.Landed, r.record(t, 8).LandedLocal())
	}
}

func TestSettleAtLocalMarksARecordWhoseContentIsOnMainAsLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})

	settled, err := r.train.Settle(context.Background())

	if err != nil || len(settled) != 1 || !strings.Contains(settled[0].Line(), "is on main") {
		t.Fatalf("Settle = %v, %v; want the record settled as on main", settled, err)
	}
	if !r.record(t, 8).LandedLocal() {
		t.Error("the record is not marked landed_local")
	}
}

func TestContentOnRefIsTrueOnlyForARecordWhoseWholeChangeIsOnMain(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{name: "the same change", files: map[string]string{fileAlpha: contentAlpha}, want: true},
		{name: "one change beyond main", files: map[string]string{fileAlpha: contentAlpha, fileBeta: contentBeta}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newLocalRig(t)
			rec := r.landUnitSevenBesideARecordOf(t, "feat: "+tc.name, tc.files)
			if held := r.f.g.Git("show", r.mainHead(t)+":"+fileAlpha); held != strings.TrimSpace(contentAlpha) {
				t.Fatalf("setup: main holds %q at %s, want the content of unit 7 landed", held, fileAlpha)
			}

			got, err := r.f.repo.contentOnRef(context.Background(), rec, refMain)

			if err != nil || got != tc.want {
				t.Fatalf("contentOnRef = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}

type embeddingSync struct{ LocalSync }

type forwardingSync struct{ inner LocalSync }

func (s forwardingSync) Sync(ctx context.Context, prs []int) error { return s.inner.Sync(ctx, prs) }

func (s forwardingSync) Unheld(rec DeliverableRecord, err error) error {
	return s.inner.Unheld(rec, err)
}

func (s forwardingSync) Base() string { return s.inner.Base() }

var _ contentLander = LocalSync{}

type contentAnswerSync struct {
	LocalSync
	landed bool
	err    error
	calls  *int
}

func (s contentAnswerSync) contentOnRef(context.Context, DeliverableRecord, string) (bool, error) {
	*s.calls++
	return s.landed, s.err
}

func TestLandedOnDispatchesThroughTheSyncContentLander(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	rec := r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	calls := 0
	r.train.Sync = contentAnswerSync{LocalSync: LocalSync{Repo: r.f.repo}, landed: false, calls: &calls}

	landed, err := r.train.landedOn(context.Background(), rec, refMain)

	if landed || err != nil || calls != 1 {
		t.Fatalf("landedOn = %v, %v after %d calls of the sync; want false, nil from the sync's own content check (the repo alone would say landed)", landed, err, calls)
	}
}

func TestLandedOnChecksPatchIdBeforeTheContentLander(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	seven := r.place(t, r.f.console(t, 7, "feat: unit 7", map[string]string{fileAlpha: contentAlpha}))
	r.landPlaced(t, 7)
	calls := 0
	r.train.Sync = contentAnswerSync{LocalSync: LocalSync{Repo: r.f.repo}, err: errors.New("the content check must not run"), calls: &calls}

	landed, err := r.train.landedOn(context.Background(), seven, refMain)

	if !landed || err != nil || calls != 0 {
		t.Fatalf("landedOn = %v, %v after %d content checks; want true, nil from the patch-id check alone", landed, err, calls)
	}
}

func TestContentOnRefReadsARecordWithNoCommitsAsNotLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)

	landed, err := r.f.repo.contentOnRef(context.Background(), DeliverableRecord{PR: 9}, refMain)

	if landed || err != nil {
		t.Fatalf("contentOnRef = %v, %v; want false, nil for a record with no commits, as CheckLanded reads it", landed, err)
	}
}

func TestContentOnRefComparesAgainstTheGivenRef(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	rec := r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	if held := r.f.g.Git("show", r.mainHead(t)+":"+fileAlpha); held != strings.TrimSpace(contentAlpha) {
		t.Fatalf("setup: main holds %q at %s, want the content of unit 7 landed", held, fileAlpha)
	}

	onBase, err := r.f.repo.contentOnRef(context.Background(), rec, r.f.base)

	if onBase || err != nil {
		t.Fatalf("contentOnRef(base) = %v, %v; want false: the base predates unit 7, though main holds it", onBase, err)
	}
}

func TestPlanKeepsTheContentCheckForASyncThatEmbedsLocalSync(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	r.train.Sync = embeddingSync{LocalSync{Repo: r.f.repo}}

	plan := r.plan(t, 8)

	if !slices.Equal(refsOf(plan.Landed), []int{8}) {
		t.Fatalf("Landed = %v, want [8]: a wrapper that embeds LocalSync keeps the content check", refsOf(plan.Landed))
	}
}

func TestPlanReadsPatchIdOnlyForASyncThatDoesNotImplementTheContentCheck(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	r.train.Sync = forwardingSync{inner: LocalSync{Repo: r.f.repo}}

	plan := r.plan(t, 8)

	if len(plan.Landed) != 0 {
		t.Fatalf("Landed = %v, want none: a sync without the content check reads patch-id only", refsOf(plan.Landed))
	}
}

func TestPlanAtLocalKeepsARecordWithOneChangeBeyondMainOpen(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: the unit and one more file", map[string]string{fileAlpha: contentAlpha, fileBeta: contentBeta})

	plan := r.plan(t, 8)

	if len(plan.Landed) != 0 {
		t.Fatalf("Landed = %v, want none: one change of the record is not on main", refsOf(plan.Landed))
	}
	if !slices.Equal(refsOf(plan.Kept), []int{8}) {
		t.Errorf("Kept = %v, want [8]", refsOf(plan.Kept))
	}
}

func TestPlanAtLocalKeepsARecordThatChangesWhatMainChangedDifferentlyOpen(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.landUnitSevenBesideARecordOf(t, "feat: another take on the file", map[string]string{fileAlpha: contentBeta})

	plan := r.plan(t, 8)

	if len(plan.Landed) != 0 {
		t.Fatalf("Landed = %v, want none: the record and main disagree on the file", refsOf(plan.Landed))
	}
}

func TestPlanAtLocalSettlesTheLowerUnitOfAStackAfterItsTipLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.place(t, r.f.consoleSteps(t, 5, map[string]string{fileAlpha: contentAlpha}, map[string]string{fileBeta: contentBeta}))
	r.place(t, r.f.consoleSteps(t, 6, map[string]string{fileAlpha: contentAlpha}))
	r.landPlaced(t, 5)

	plan := r.plan(t, 6)

	if !slices.Equal(refsOf(plan.Landed), []int{6}) || len(plan.Ejected) != 0 {
		t.Fatalf("Landed = %v, Ejected = %d, want the lower unit [6] landed and nothing ejected", refsOf(plan.Landed), len(plan.Ejected))
	}
}

func TestPlanAtLocalKeepsAMultiCommitRecordOpenWhenOnlyItsFirstCommitIsOnMain(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.place(t, r.f.console(t, 7, "feat: unit 7", map[string]string{fileAlpha: contentAlpha}))
	r.place(t, r.f.consoleSteps(t, 8, map[string]string{fileAlpha: contentAlpha}, map[string]string{fileBeta: contentBeta}))
	r.landPlaced(t, 7)

	plan := r.plan(t, 8)

	if len(plan.Landed) != 0 || !slices.Equal(refsOf(plan.Kept), []int{8}) {
		t.Fatalf("Landed = %v, Kept = %v; want [8] kept: its second commit is not on main", refsOf(plan.Landed), refsOf(plan.Kept))
	}
}

func TestPlanAtLocalReadsAGitFailureOfTheContentCheckAsAnError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
	}{
		{name: "not a git error", err: errors.New("merge-tree failed")},
		{name: "exit 128", err: &GitError{Code: 128, Stderr: "fatal: bad object"}},
		{name: "exit 1 with a cause", err: &GitError{Code: 1, Err: errors.New("the process did not start")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newLocalRig(t)
			r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
			real := r.git.inner
			r.git.inner = func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
				if slices.Contains(args, "merge-tree") && !slices.Contains(args, "--name-only") {
					return "", tc.err
				}
				return real(ctx, dir, stdin, args...)
			}

			if _, err := r.train.Plan(context.Background(), []int{8}); !errors.Is(err, tc.err) {
				t.Fatalf("Plan = %v, want the merge-tree failure: only a clean conflict (exit 1, no cause) reads as not landed", err)
			}
		})
	}
}

func TestPlanAtLocalReadsAMainThatHasNoTreeAsAnError(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	rec := r.landUnitSevenBesideARecordOf(t, "feat: the same unit recorded again", map[string]string{fileAlpha: contentAlpha})
	real := r.git.inner
	r.git.inner = func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if slices.Contains(args, refMain+"^{tree}") {
			return "", errors.New("rev-parse failed")
		}
		return real(ctx, dir, stdin, args...)
	}

	if landed, err := r.train.landedOn(context.Background(), rec, refMain); err == nil || landed {
		t.Fatalf("landedOn = %v, %v, want an error", landed, err)
	}
}

func TestPlanAtGitHubKeepsARecordWhoseContentIsOnMainButWhoseCommitsAreNot(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	r.pr(t, 1, "feat: a", map[string]string{"a.txt": "a\n"})
	ctx := context.Background()
	first, err := r.train.Plan(ctx, []int{1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.train.Land(ctx, first); err != nil {
		t.Fatal(err)
	}
	r.pr(t, 2, "feat: a again", map[string]string{"a.txt": "a\n"})

	plan, err := r.train.Plan(ctx, []int{2})

	if err != nil || len(plan.Landed) != 0 {
		t.Fatalf("Plan = %+v, %v, want the github path to read PR 2 as not landed", plan, err)
	}
}
