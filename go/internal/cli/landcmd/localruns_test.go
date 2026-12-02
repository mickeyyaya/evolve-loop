package landcmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mickeyyaya/evolve-loop/go/internal/ciwatch"
	"github.com/mickeyyaya/evolve-loop/go/internal/core"
	"github.com/mickeyyaya/evolve-loop/go/internal/gittest"
	"github.com/mickeyyaya/evolve-loop/go/internal/integration"
)

const (
	tierVet  = "vet"
	tierTest = "test"
	redPkg   = "example.com/m/pkg"
	redName  = "TestRed"
)

type floorTier struct {
	calls  int
	output func(call int) (string, bool)
}

func (f *floorTier) step(name string) integration.PackStep {
	return integration.PackStep{Name: name, Run: func(context.Context, string, string) (integration.TestOutcome, error) {
		f.calls++
		out, green := f.output(f.calls)
		return integration.TestOutcome{Green: green, Output: out}, nil
	}}
}

func alwaysGreen(int) (string, bool) { return "", true }

func redThenGreen(call int) (string, bool) {
	if call == 1 {
		return "--- FAIL: " + redName + " (0.00s)\nFAIL\t" + redPkg + "\t0.1s\n", false
	}
	return "", true
}

func alwaysRed(int) (string, bool) {
	return "--- FAIL: " + redName + " (0.00s)\nFAIL\t" + redPkg + "\t0.1s\n", false
}

type localHub struct {
	repo    *gittest.Repo
	ci      integration.LocalCI
	commits []string
	test    *floorTier
	gitErr  map[string]error
}

func newLocalHub(t *testing.T, test *floorTier) *localHub {
	t.Helper()
	h := &localHub{repo: gittest.Fixture(t), test: test, gitErr: map[string]error{}}
	clock := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	sys := integration.SysGit()
	git := func(ctx context.Context, dir, stdin string, args ...string) (string, error) {
		if err := h.gitErr[args[0]]; err != nil {
			return "", err
		}
		return sys(ctx, dir, stdin, args...)
	}
	h.ci = integration.LocalCI{
		Repo: integration.Repo{Dir: h.repo.Dir, Git: git},
		Dir:  filepath.Join(t.TempDir(), "local-ci"),
		Pack: []integration.PackStep{(&floorTier{output: alwaysGreen}).step(tierVet), test.step(tierTest)},
		Now: func() time.Time {
			clock = clock.Add(time.Minute)
			return clock
		},
	}
	return h
}

func (h *localHub) commit(t *testing.T, file string) string {
	t.Helper()
	h.repo.Write(file, file+"\n")
	h.repo.Git("add", ".")
	h.repo.Git("commit", "-q", "-m", file)
	sha := strings.TrimSpace(h.repo.Git("rev-parse", "HEAD"))
	h.commits = append(h.commits, sha)
	return sha
}

func (h *localHub) record(t *testing.T, sha string) integration.VerdictRecord {
	t.Helper()
	rec, err := h.ci.Record(context.Background(), integration.PR{Tip: sha})
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestLocalRuns_LatestRunOnMapsAGreenRecordToACompletedSuccess(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	sha := h.commit(t, "a.txt")
	rec := h.record(t, sha)

	run, err := NewLocalRuns(h.ci).LatestRunOn(context.Background(), sha)

	if err != nil {
		t.Fatal(err)
	}
	want := ciwatch.RunStatus{
		Status: ciwatch.StatusCompleted, Conclusion: ciwatch.ConclusionSuccess, RunID: rec.FinishedAt.Unix(),
		RunURL: integration.VerdictPath(h.ci.Dir, sha), HeadSHA: sha, Attempt: 1, CreatedAt: rec.FinishedAt,
	}
	if run.RunID == 0 || run.Status != want.Status || run.Conclusion != want.Conclusion || run.RunID != want.RunID || run.RunURL != want.RunURL ||
		run.HeadSHA != want.HeadSHA || run.Attempt != want.Attempt || !run.CreatedAt.Equal(want.CreatedAt) || len(run.FailingTests) != 0 {
		t.Errorf("run = %+v, want %+v", run, want)
	}
}

func TestLocalRuns_LatestRunOnMapsARedRecordToAFloorRowAndAPackageRow(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysRed})
	sha := h.commit(t, "a.txt")
	h.record(t, sha)

	run, err := NewLocalRuns(h.ci).LatestRunOn(context.Background(), sha)

	if err != nil || run.Conclusion != "failure" || run.Status != ciwatch.StatusCompleted {
		t.Fatalf("run = %+v, err %v, want a completed failure", run, err)
	}
	want := []ciwatch.FailingTest{
		{Package: core.FloorPackage, Test: tierTest, Step: tierTest, Jobs: []string{tierTest}},
		{Package: redPkg, Test: redName, Jobs: []string{tierTest}},
	}
	if len(run.FailingTests) != 2 {
		t.Fatalf("rows = %+v, want %+v", run.FailingTests, want)
	}
	for i, row := range run.FailingTests {
		if row.Package != want[i].Package || row.Test != want[i].Test || row.Step != want[i].Step || !slices.Equal(row.Jobs, want[i].Jobs) {
			t.Errorf("row %d = %+v, want %+v", i, row, want[i])
		}
	}
}

func TestLocalRuns_LatestRunOnReadsNoRunForAnAbsentOrPartialRecordAndFailsOnABrokenOne(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	absent := h.commit(t, "a.txt")
	broken := h.commit(t, "c.txt")
	if err := os.MkdirAll(h.ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(h.ci.Dir, broken), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := NewLocalRuns(h.ci)

	if run, err := src.LatestRunOn(context.Background(), absent); err != nil || run.RunID != 0 || run.Status != "" {
		t.Errorf("run = %+v, err %v, want no run", run, err)
	}
	if _, err := src.LatestRunOn(context.Background(), broken); err == nil {
		t.Error("a record that is not sound must be an error")
	}
	if _, err := src.LatestRunOn(context.Background(), "abc"); err == nil {
		t.Error("a short sha must be an error")
	}
}

func TestLocalRuns_LatestRunOnReadsNoRunForARecordOfAShorterPack(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	sha := h.commit(t, "a.txt")
	short := h.ci
	short.Pack = short.Pack[:1]
	if _, err := short.Record(context.Background(), integration.PR{Tip: sha}); err != nil {
		t.Fatal(err)
	}

	run, err := NewLocalRuns(h.ci).LatestRunOn(context.Background(), sha)

	if err != nil || run.RunID != 0 {
		t.Errorf("run = %+v, err %v, want no run: a green record of an older pack must not count", run, err)
	}
}

func TestLocalRuns_ResolveGivesTheHeadTheParentTheFilesAndTheRun(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	first := h.commit(t, "a.txt")
	second := h.commit(t, "b.txt")
	h.record(t, second)

	ch, err := NewLocalRuns(h.ci).Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: second[:10]})

	if err != nil {
		t.Fatal(err)
	}
	if ch.HeadSHA != second || ch.BaseSHA != first || !slices.Equal(ch.Files, []string{"b.txt"}) || ch.Run.RunID == 0 || ch.Truncated {
		t.Errorf("change = %+v, want head %s, base %s, files [b.txt] and a run", ch, second, first)
	}
}

func TestLocalRuns_ResolveOfARootCommitHasNoBase(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	root := h.commit(t, "a.txt")

	ch, err := NewLocalRuns(h.ci).Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: root})

	if err != nil || ch.BaseSHA != "" || len(ch.Files) != 0 || ch.Run.RunID != 0 {
		t.Errorf("change = %+v, err %v, want no base, no files and no run", ch, err)
	}
}

func TestLocalRuns_ResolveRefusesEachTargetThatIsNotASha(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	for _, target := range []ciwatch.Target{{Kind: ciwatch.TargetPR, Value: "5"}, {Kind: ciwatch.TargetRun, Value: "7"}} {
		_, err := NewLocalRuns(h.ci).Resolve(context.Background(), target)
		if !errors.Is(err, errLocalRunsTarget) {
			t.Errorf("Resolve(%s) err = %v, want errLocalRunsTarget", target, err)
		}
	}
}

func TestLocalRuns_ResolveReportsEachGitAndRecordFailure(t *testing.T) {
	t.Parallel()
	boom := errors.New("git broke")
	for _, verb := range []string{"rev-parse", "rev-list", "diff-tree"} {
		h := newLocalHub(t, &floorTier{output: alwaysGreen})
		h.commit(t, "a.txt")
		second := h.commit(t, "b.txt")
		h.gitErr[verb] = boom

		_, err := NewLocalRuns(h.ci).Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: second})

		if !errors.Is(err, boom) {
			t.Errorf("%s fails: err = %v, want the git error", verb, err)
		}
	}
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	sha := h.commit(t, "a.txt")
	if err := os.MkdirAll(h.ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(h.ci.Dir, sha), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocalRuns(h.ci).Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: sha}); err == nil {
		t.Error("a broken record must fail the resolve")
	}
}

func TestLocalRuns_MainRunsBeforeReadsTheFirstParentRecordsThatFinishedBefore(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	first := h.commit(t, "a.txt")
	second := h.commit(t, "b.txt")
	third := h.commit(t, "c.txt")
	firstRec, secondRec, thirdRec := h.record(t, first), h.record(t, second), h.record(t, third)
	src := NewLocalRuns(h.ci)

	before, err := src.MainRunsBefore(context.Background(), thirdRec.FinishedAt, 10)
	if err != nil || len(before) != 2 || before[0].HeadSHA != second || before[1].HeadSHA != first {
		t.Fatalf("runs = %+v, err %v, want %s then %s", before, err, second, first)
	}
	limited, err := src.MainRunsBefore(context.Background(), thirdRec.FinishedAt, 1)
	if err != nil || len(limited) != 1 || limited[0].HeadSHA != second {
		t.Errorf("limited = %+v, err %v, want only %s", limited, err, second)
	}
	none, err := src.MainRunsBefore(context.Background(), firstRec.FinishedAt, 10)
	if err != nil || len(none) != 0 {
		t.Errorf("none = %+v, err %v, want no run before the first record (%v)", none, err, secondRec.FinishedAt)
	}
}

func TestLocalRuns_MainRunsBeforeSkipsACommitWithNoRecord(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	recorded := h.commit(t, "a.txt")
	h.commit(t, "b.txt")
	h.record(t, recorded)

	runs, err := NewLocalRuns(h.ci).MainRunsBefore(context.Background(), time.Now().Add(24*time.Hour), 10)

	if err != nil || len(runs) != 1 || runs[0].HeadSHA != recorded {
		t.Fatalf("runs = %+v, err %v, want only the run of %s: a commit with no record is no run", runs, err, recorded)
	}
}

func TestLocalRuns_MainRunsBeforeReportsEachFailure(t *testing.T) {
	t.Parallel()
	boom := errors.New("git broke")
	for _, verb := range []string{"rev-parse", "rev-list"} {
		h := newLocalHub(t, &floorTier{output: alwaysGreen})
		h.commit(t, "a.txt")
		h.gitErr[verb] = boom
		if _, err := NewLocalRuns(h.ci).MainRunsBefore(context.Background(), time.Now(), 5); !errors.Is(err, boom) {
			t.Errorf("%s fails: err = %v, want the git error", verb, err)
		}
	}
	h := newLocalHub(t, &floorTier{output: alwaysGreen})
	sha := h.commit(t, "a.txt")
	if err := os.MkdirAll(h.ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(h.ci.Dir, sha), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := NewLocalRuns(h.ci).MainRunsBefore(context.Background(), time.Now(), 5); err == nil {
		t.Error("a broken record must fail the walk")
	}
}

func TestLocalRuns_RerunFailedRunsTheRedTierAgainAndRaisesTheAttempt(t *testing.T) {
	t.Parallel()
	test := &floorTier{output: redThenGreen}
	h := newLocalHub(t, test)
	sha := h.commit(t, "a.txt")
	h.record(t, sha)
	src := NewLocalRuns(h.ci)
	ch, err := src.Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: sha})
	if err != nil {
		t.Fatal(err)
	}

	run, err := src.RerunFailed(context.Background(), ch.Run.RunID, ch.Run.Attempt, time.Second, time.Second)

	if err != nil || run.Attempt != ch.Run.Attempt+1 || run.Conclusion != ciwatch.ConclusionSuccess || test.calls != 2 {
		t.Errorf("run = %+v, err %v, tier calls %d, want a green attempt %d after one more tier run", run, err, test.calls, ch.Run.Attempt+1)
	}
}

func TestLocalRuns_RerunFailedRefusesARunIDOfAnotherRecord(t *testing.T) {
	t.Parallel()
	test := &floorTier{output: redThenGreen}
	h := newLocalHub(t, test)
	sha := h.commit(t, "a.txt")
	h.record(t, sha)
	src := NewLocalRuns(h.ci)
	ch, err := src.Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: sha})
	if err != nil {
		t.Fatal(err)
	}
	calls := test.calls

	_, err = src.RerunFailed(context.Background(), ch.Run.RunID+1, ch.Run.Attempt, time.Second, time.Second)

	if !errors.Is(err, errLocalRunsRunMismatch) || test.calls != calls {
		t.Errorf("err = %v, tier calls %d -> %d, want errLocalRunsRunMismatch and no tier run", err, calls, test.calls)
	}
}

func TestLocalRuns_RerunFailedReportsAnUnreadableRecordOfTheTarget(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysRed})
	sha := h.commit(t, "a.txt")
	h.record(t, sha)
	src := NewLocalRuns(h.ci)
	if _, err := src.Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: sha}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(integration.VerdictPath(h.ci.Dir, sha), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := src.RerunFailed(context.Background(), 1, 1, time.Second, time.Second); err == nil {
		t.Error("an unreadable record of the target must fail the rerun")
	}
}

func TestLocalRuns_RerunFailedNeedsAResolvedTargetAndARecord(t *testing.T) {
	t.Parallel()
	h := newLocalHub(t, &floorTier{output: alwaysRed})
	sha := h.commit(t, "a.txt")
	src := NewLocalRuns(h.ci)
	if _, err := src.RerunFailed(context.Background(), 1, 1, time.Second, time.Second); !errors.Is(err, errLocalRunsNoTarget) {
		t.Errorf("err = %v, want errLocalRunsNoTarget", err)
	}
	if _, err := src.Resolve(context.Background(), ciwatch.Target{Kind: ciwatch.TargetSHA, Value: sha}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.RerunFailed(context.Background(), 0, 1, time.Second, time.Second); err == nil {
		t.Error("a target with no record must fail the rerun")
	}
}

func TestFailingRows_AGreenRecordHasNoRowAndAFloorOnlyRecordHasOne(t *testing.T) {
	t.Parallel()
	if rows := failingRows(integration.VerdictRecord{Verdict: integration.Green, Red: []string{tierVet}}); rows != nil {
		t.Errorf("rows = %+v, want none for a green record", rows)
	}
	rows := failingRows(integration.VerdictRecord{Verdict: integration.Red, Red: []string{tierVet}})
	if len(rows) != 1 || rows[0].Package != core.FloorPackage || rows[0].Step != tierVet || !slices.Equal(rows[0].Jobs, []string{tierVet}) {
		t.Errorf("rows = %+v, want the one floor row of the vet tier", rows)
	}
}

func TestFailingRows_EachFloorRowNamesOnlyItsOwnTier(t *testing.T) {
	t.Parallel()

	rows := failingRows(integration.VerdictRecord{Verdict: integration.Red, Red: []string{tierVet, tierTest}})

	if len(rows) != 2 || !slices.Equal(rows[0].Jobs, []string{tierVet}) || !slices.Equal(rows[1].Jobs, []string{tierTest}) {
		t.Errorf("rows = %+v, want two floor rows, each naming only its own tier (vet, then test)", rows)
	}
}
