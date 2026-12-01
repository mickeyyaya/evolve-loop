package integration

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	fileAlpha = "go/internal/alpha/a.go"
	fileBeta  = "go/internal/beta/b.go"
	fileGamma = "go/internal/gamma/c.go"
	fileDelta = "go/internal/delta/d.go"
)

func TestTrainAtLocalSourceFetchesNothingFromOrigin(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.branchUnit(t, 2, fileBeta)
	r.seedGreen(t, r.f.base)
	before := r.mainHead(t)

	out, err := r.land(t, 1, BranchRef("pr-2"))

	if err != nil {
		t.Fatalf("Land: %v", err)
	}
	if want := []int{1, BranchRef("pr-2")}; !slices.Equal(slices.Sorted(slices.Values(out.Landed)), slices.Sorted(slices.Values(want))) {
		t.Fatalf("Landed = %v, want %v", out.Landed, want)
	}
	if hits := r.git.talkedToOrigin(); len(hits) != 0 {
		t.Errorf("the local landing made %d call(s) that reach origin: %v", len(hits), hits)
	}
	if got := r.mainHead(t); got == before {
		t.Error("local main did not move")
	}
	if !r.f.holdsFile("refs/heads/main", fileAlpha) || !r.f.holdsFile("refs/heads/main", fileBeta) {
		t.Error("local main lacks the files of the two units")
	}
}

func TestLocalLandingRunsPackOncePerBatch(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.unit(t, 2, fileBeta)
	r.unit(t, 3, fileGamma)
	r.seedGreen(t, r.f.base)

	out, err := r.land(t, 1, 2, 3)

	if err != nil || !slices.Equal(out.Landed, []int{1, 2, 3}) {
		t.Fatalf("Land = %+v, %v; want 1 2 3 landed", out, err)
	}
	if got := r.floorRuns(); got != 1 {
		t.Errorf("the floor tier ran %d times for a batch of three, want 1: %v", got, r.packRuns)
	}
	if got := r.floorRuns(); got != 1 || len(r.packRuns) != 2 {
		t.Errorf("pack runs = %v, want the two tiers once on the tip", r.packRuns)
	}
}

func TestLocalCIRedBatchSplitsAndLandsCleanHalf(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.unit(t, 2, fileBeta)
	r.unit(t, 3, fileGamma)
	r.unit(t, 4, fileDelta)
	r.seedGreen(t, r.f.base)
	r.packRed = func(tip string) bool { return r.f.holdsFile(tip, fileGamma) }

	out, err := r.land(t, 1, 2, 3, 4)

	if err != nil {
		t.Fatalf("Land: %v", err)
	}
	if !slices.Equal(slices.Sorted(slices.Values(out.Landed)), []int{1, 2, 4}) || !slices.Equal(out.Ejected, []int{3}) {
		t.Fatalf("Outcome = landed %v ejected %v, want 1 2 4 landed and 3 ejected", out.Landed, out.Ejected)
	}
	if r.f.holdsFile("refs/heads/main", fileGamma) || !r.f.holdsFile("refs/heads/main", fileDelta) {
		t.Error("local main must hold the clean units and not the red one")
	}
	brief, readErr := os.ReadFile(strings.TrimSuffix(PRRecordPath(WaveDir(r.root, ConsoleWave), 3), ".json") + briefSuffix)
	if readErr != nil || !strings.Contains(string(brief), "ejected PR #3") {
		t.Errorf("the brief of the ejected record = %q, %v", brief, readErr)
	}
	if hits := r.git.talkedToOrigin(); len(hits) != 0 {
		t.Errorf("calls that reach origin: %v", hits)
	}
	for _, ref := range []int{1, 2, 4} {
		if !r.record(t, ref).LandedLocal() {
			t.Errorf("record %d is not marked landed_local", ref)
		}
	}
	if r.record(t, 3).LandedLocal() {
		t.Error("the ejected record must not be marked landed_local")
	}
	named := regexp.MustCompile(`the CI of the batch is red: batch (\d+), tip ([0-9a-f]{40})`).FindStringSubmatch(string(brief))
	if named == nil {
		t.Fatalf("the brief of record 3 names no batch and no tip: %s", brief)
	}
	if !r.f.holdsFile(named[2], fileGamma) || r.f.holdsFile(named[2], fileDelta) {
		t.Errorf("the tip %s of the brief is not the tip of the batch of record 3 alone", named[2])
	}
}

func TestTrainAtLocalSourceRefusesABaseThatIsRedOnATierItsRecordLacks(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.unit(t, 2, fileBeta)
	r.seedTiers(t, r.f.base, "floor")
	r.lintRed = func(string) bool { return true }

	_, err := r.train.Plan(context.Background(), []int{1, 2})

	var refusal *MainRefusal
	if !errors.As(err, &refusal) || refusal.SHA != r.f.base {
		t.Fatalf("Plan = %v, want a MainRefusal of the base %s", err, r.f.base)
	}
	if got := r.mainHead(t); got != r.f.base {
		t.Errorf("a refused batch moved local main to %s", got)
	}
	if r.record(t, 1).LandedLocal() || r.record(t, 2).LandedLocal() {
		t.Error("a refused batch must land no record")
	}
}

func TestTrainAtLocalSourceRefusesARecordWhoseHeadTheHubDoesNotHold(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.f.g.Git("update-ref", "-d", "refs/evolve/pr/1")
	r.seedGreen(t, r.f.base)

	_, err := r.train.Plan(context.Background(), []int{1})

	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.PR != 1 || !strings.Contains(refusal.Reason, "fetches nothing") {
		t.Fatalf("Plan = %v, want a Refusal of record 1 that names the missing head", err)
	}
}

func TestTrainAtLocalSourceRefusesARedBaseAndHoldsNothing(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 1, fileAlpha)
	r.packRed = func(string) bool { return true }

	_, err := r.train.Plan(context.Background(), []int{1})

	var refusal *MainRefusal
	if !errors.As(err, &refusal) || refusal.SHA != r.f.base {
		t.Fatalf("Plan = %v, want a MainRefusal of the base %s", err, r.f.base)
	}
	if got := r.mainHead(t); got != r.f.base {
		t.Errorf("a refused batch moved local main to %s", got)
	}
}

func TestTrainReadyPRsAtLocalSourceListsTheRecordsThatHaveNotLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 7, fileAlpha)
	r.branchUnit(t, 8, fileBeta)
	r.seedGreen(t, r.f.base)
	if _, err := r.land(t, 7); err != nil {
		t.Fatalf("Land: %v", err)
	}

	ready, err := r.train.ReadyPRs(context.Background())

	if want := []int{BranchRef("pr-8")}; err != nil || !slices.Equal(ready, want) {
		t.Fatalf("ReadyPRs = %v, %v; want %v", ready, err, want)
	}
}

func TestTrainSettleAtLocalSourceSkipsTheRecordsThatAlreadyLanded(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	r.unit(t, 7, fileAlpha)
	r.seedGreen(t, r.f.base)
	if _, err := r.land(t, 7); err != nil {
		t.Fatalf("Land: %v", err)
	}

	settled, err := r.train.Settle(context.Background())

	if err != nil || len(settled) != 0 {
		t.Fatalf("Settle = %v, %v; want nothing to settle for a landed record", settled, err)
	}
	if !r.record(t, 7).LandedLocal() {
		t.Error("the settle must keep the landed record for the release")
	}
}

func TestTrainSettleAtLocalSourceMarksARecordWhoseCommitsAreAlreadyOnMain(t *testing.T) {
	t.Parallel()
	r := newLocalRig(t)
	rec := r.unit(t, 7, fileAlpha)
	r.seedGreen(t, r.f.base)
	if _, err := r.land(t, 7); err != nil {
		t.Fatalf("Land: %v", err)
	}
	if _, err := WriteRecord(WaveDir(r.root, ConsoleWave), rec); err != nil {
		t.Fatal(err)
	}

	settled, err := r.train.Settle(context.Background())

	if err != nil || len(settled) != 1 || !strings.Contains(settled[0].Line(), "is on main") {
		t.Fatalf("Settle = %v, %v; want the record settled as on main", settled, err)
	}
	if !r.record(t, 7).LandedLocal() {
		t.Error("the record is not marked landed_local")
	}
}

func TestTrainSyncAtGitHubSourceFetchesNoHeadForABranchRecord(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)

	if err := r.train.Sync.Sync(context.Background(), []int{BranchRef("unit")}); err != nil {
		t.Fatalf("sync of a branch record must fetch no pull ref, and origin has none: %v", err)
	}
}

func TestTrainSpendAtGitHubSourceRemovesTheFileOfABranchRecord(t *testing.T) {
	t.Parallel()
	r := newTrainRig(t)
	rec := r.f.console(t, 5, "feat: x", map[string]string{"x.txt": "x\n"})
	rec.Source, rec.PR, rec.Branch = SourceConsoleBranch, 0, "pr-5"
	path, err := WriteRecord(WaveDir(r.root, ConsoleWave), rec)
	if err != nil {
		t.Fatal(err)
	}

	_, before := os.Stat(path)
	if err := r.train.Host.Spend(r.root, rec); err != nil {
		t.Fatalf("spend = %v", err)
	}
	if _, after := os.Stat(path); before != nil || after == nil {
		t.Fatalf("stat before %v and after %v; want the file there before and removed after", before, after)
	}
	if err := r.train.Host.Spend(r.root, rec); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a second spend = %v, want the failure that the record file is gone", err)
	}
}
