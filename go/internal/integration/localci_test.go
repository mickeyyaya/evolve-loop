package integration

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type scriptedTier struct {
	name  string
	calls int
	reply func(call int) (TestOutcome, error)
}

func (s *scriptedTier) step() PackStep {
	return PackStep{Name: s.name, Run: func(context.Context, string, string) (TestOutcome, error) {
		s.calls++
		return s.reply(s.calls)
	}}
}

func greenTier(string) func(int) (TestOutcome, error) {
	return func(int) (TestOutcome, error) { return TestOutcome{Green: true}, nil }
}

func newScriptedCI(t *testing.T, tiers ...*scriptedTier) LocalCI {
	t.Helper()
	steps := make([]PackStep, len(tiers))
	for i, tier := range tiers {
		steps[i] = tier.step()
	}
	clock := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return LocalCI{Dir: filepath.Join(t.TempDir(), "local-ci"), Pack: steps, Now: func() time.Time {
		clock = clock.Add(2 * time.Second)
		return clock
	}}
}

func TestLocalCIWatchRunsEachTierAndWritesTheVerdictRecordOfTheTip(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, vet)

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('a')})

	if err != nil || verdict != Green {
		t.Fatalf("Watch = %q, %v; want green", verdict, err)
	}
	rec, coverage, readErr := ci.Read(sha('a'))
	if readErr != nil || coverage != Covers || rec.Verdict != Green || len(rec.Tiers) != 2 || rec.Profile != LocalCIProfile || rec.Tiers[0].Seconds != 2 {
		t.Fatalf("record = %+v, %v, %v; want a green batch record of two timed tiers", rec, coverage, readErr)
	}
	if _, err := os.Stat(VerdictPath(ci.Dir, sha('a'))); err != nil {
		t.Errorf("the record is not at .evolve/local-ci/<sha>.json: %v", err)
	}
}

func TestLocalCIWatchAnswersFromTheRecordAndRunsNothingTwice(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	ci := newScriptedCI(t, build)
	for range 3 {
		if _, err := ci.Watch(context.Background(), PR{Tip: sha('b')}); err != nil {
			t.Fatal(err)
		}
	}

	if build.calls != 1 {
		t.Errorf("the tier ran %d times for one tip, want 1", build.calls)
	}
}

func TestLocalCIWatchStopsAtTheFirstRedTierAndNamesIt(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: "boom"}, nil }}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, vet)

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('c')})

	rec, _, _ := ci.Read(sha('c'))
	if err != nil || verdict != Red || vet.calls != 0 || len(rec.Red) != 1 || rec.Red[0] != "build" || rec.Tiers[0].Output != "boom" {
		t.Fatalf("Watch = %q, %v; vet calls %d; record %+v; want red at build and vet not run", verdict, err, vet.calls, rec)
	}
}

func TestLocalCIRerunRunsTheRedTierAgainAndTheTiersBehindIt(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	flaky := &scriptedTier{name: "flaky", reply: func(call int) (TestOutcome, error) { return TestOutcome{Green: call > 1}, nil }}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, flaky, vet)
	pr := PR{Tip: sha('d')}
	if verdict, _ := ci.Watch(context.Background(), pr); verdict != Red {
		t.Fatalf("first Watch = %q, want red", verdict)
	}

	if err := ci.Rerun(context.Background(), pr); err != nil {
		t.Fatalf("Rerun: %v", err)
	}

	verdict, err := ci.Watch(context.Background(), pr)
	if err != nil || verdict != Green || build.calls != 1 || flaky.calls != 2 || vet.calls != 1 {
		t.Fatalf("after Rerun: verdict %q, %v; calls build %d flaky %d vet %d; want green with build once, flaky twice, vet once", verdict, err, build.calls, flaky.calls, vet.calls)
	}
}

func TestLocalCIRerunRecordReturnsTheRecordThatItWrote(t *testing.T) {
	t.Parallel()
	flaky := &scriptedTier{name: "flaky", reply: func(call int) (TestOutcome, error) { return TestOutcome{Green: call > 1}, nil }}
	ci := newScriptedCI(t, flaky)
	pr := PR{Tip: sha('e')}
	if _, err := ci.Watch(context.Background(), pr); err != nil {
		t.Fatal(err)
	}

	rec, err := ci.RerunRecord(context.Background(), pr)

	stored, _, _ := ci.Read(pr.Tip)
	if err != nil || rec.Verdict != Green || rec.Commit != pr.Tip || len(rec.Tiers) != 1 || rec.FinishedAt != stored.FinishedAt {
		t.Fatalf("RerunRecord = %+v, %v; want the green record that is on disk: %+v", rec, err, stored)
	}
	if _, err := newScriptedCI(t, flaky).RerunRecord(context.Background(), pr); err == nil {
		t.Error("RerunRecord with no record must fail")
	}
}

func TestLocalCIRerunOfAGreenRecordRunsNothing(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	ci := newScriptedCI(t, build)
	pr := PR{Tip: sha('e')}
	if _, err := ci.Watch(context.Background(), pr); err != nil {
		t.Fatal(err)
	}

	if err := ci.Rerun(context.Background(), pr); err != nil || build.calls != 1 {
		t.Fatalf("Rerun = %v with %d runs, want no run for a green record", err, build.calls)
	}
}

func TestLocalCIRerunNeedsARecord(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})

	if err := ci.Rerun(context.Background(), PR{Tip: sha('f')}); !errors.Is(err, errNoVerdictRecord) {
		t.Fatalf("Rerun = %v, want errNoVerdictRecord", err)
	}
	if err := ci.Rerun(context.Background(), PR{Tip: "not-a-sha"}); err == nil || errors.Is(err, errNoVerdictRecord) {
		t.Fatalf("Rerun of a tip that is no object id = %v, want the refusal of the tip", err)
	}
}

func TestLocalCIWithNoPackRefusesWatchAndRerunEvenWhenARecordExists(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	pr := PR{Tip: sha('7')}
	if _, err := ci.Watch(context.Background(), pr); err != nil {
		t.Fatal(err)
	}
	empty := LocalCI{Dir: ci.Dir}

	if verdict, err := empty.Watch(context.Background(), pr); !errors.Is(err, ErrNoPack) || verdict != "" {
		t.Fatalf("Watch with no pack = %q, %v; want ErrNoPack and no verdict", verdict, err)
	}
	if err := empty.Rerun(context.Background(), pr); !errors.Is(err, ErrNoPack) {
		t.Fatalf("Rerun with no pack = %v, want ErrNoPack", err)
	}
	if _, err := empty.Watch(context.Background(), PR{Tip: sha('8')}); !errors.Is(err, ErrNoPack) {
		t.Fatalf("Watch of a tip with no record = %v, want ErrNoPack", err)
	}
	if _, coverage, _ := empty.Read(sha('8')); coverage != Absent {
		t.Error("a LocalCI with no pack wrote a verdict record")
	}
}

func TestLocalCIReadRefusesAGreenRecordWithNoTier(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	if err := os.MkdirAll(ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"schema":"` + LocalCISchema + `","commit":"` + sha('9') + `","verdict":"green","tiers":[]}`
	if err := os.WriteFile(VerdictPath(ci.Dir, sha('9')), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, coverage, err := ci.Read(sha('9')); coverage != Absent || err == nil {
		t.Fatalf("Read = %v, %v; want a refusal of a green record that ran no tier", coverage, err)
	}
	if verdict, err := ci.Watch(context.Background(), PR{Tip: sha('9')}); err == nil || verdict == Green {
		t.Fatalf("Watch = %q, %v; must not pass a green record that ran no tier", verdict, err)
	}
}

func TestLocalCIWatchWritesNoRecordWhenTheHostFails(t *testing.T) {
	t.Parallel()
	boom := errors.New("no go toolchain")
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{}, boom }})

	_, err := ci.Watch(context.Background(), PR{Tip: sha('1')})

	if !errors.Is(err, boom) {
		t.Fatalf("Watch = %v, want the host failure", err)
	}
	if _, coverage, _ := ci.Read(sha('1')); coverage != Absent {
		t.Error("a host failure left a verdict record")
	}
}

func TestLocalCIReadRefusesAnUnsoundRecordAndATipThatIsNotAnObjectID(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	if err := os.MkdirAll(ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		sha('2'): `{"schema":"other/1","commit":"` + sha('2') + `","verdict":"green"}`,
		sha('3'): `{"schema":"` + LocalCISchema + `","commit":"` + sha('4') + `","verdict":"green"}`,
		sha('5'): `{"schema":"` + LocalCISchema + `","commit":"` + sha('5') + `","verdict":"red","tiers":[]}`,
		sha('6'): `not json`,
	}
	for commit, body := range bad {
		if err := os.WriteFile(VerdictPath(ci.Dir, commit), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, coverage, err := ci.Read(commit); coverage != Absent || err == nil {
			t.Errorf("Read(%s…) = %v, %v; want the unsound refusal", commit[:3], coverage, err)
		}
	}
	if _, _, err := ci.Read("../escape"); err == nil {
		t.Error("a tip that is not an object id must be refused before it names a path")
	}
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('2')}); err == nil {
		t.Error("Watch must fail on an unsound record, not run over it")
	}
}

func TestLocalCIReadFailsWhenTheRecordCannotBeRead(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	if err := os.MkdirAll(VerdictPath(ci.Dir, sha('7')), 0o755); err != nil {
		t.Fatal(err)
	}

	_, _, err := ci.Read(sha('7'))

	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("Read = %v, want the read failure of the record path", err)
	}
}

func TestLocalCIRunKeepsOnlyTheTailOfALongTierOutput(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("x", tierOutputLimit) + "TAIL"
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: long}, nil }})
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('8')}); err != nil {
		t.Fatal(err)
	}

	rec, _, _ := ci.Read(sha('8'))
	if got := rec.Tiers[0].Output; len(got) != tierOutputLimit || !strings.HasSuffix(got, "TAIL") {
		t.Errorf("kept output has %d bytes and ends %q, want the last %d bytes", len(got), got[len(got)-4:], tierOutputLimit)
	}
}

func TestLocalCIWriteFailsWhereTheDirectoryCannotBeMade(t *testing.T) {
	t.Parallel()
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	ci.Dir = filepath.Join(blocker, "local-ci")

	err := ci.write(VerdictRecord{Schema: LocalCISchema, Commit: sha('9'), Verdict: Green})

	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("write = %v, want the failure to create the directory", err)
	}
}

func TestLocalCIWriteFailsWhenTheRecordPathIsADirectory(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	if err := os.MkdirAll(filepath.Join(VerdictPath(ci.Dir, sha('a')), "keep"), 0o755); err != nil {
		t.Fatal(err)
	}

	err := ci.write(VerdictRecord{Schema: LocalCISchema, Commit: sha('a'), Verdict: Green})

	var linkErr *os.LinkError
	if !errors.As(err, &linkErr) {
		t.Fatalf("write = %v, want the failure to publish over a directory", err)
	}
}

func TestLocalCIWriteFailsWhenTheTempFileCannotBeStaged(t *testing.T) {
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	saved := createRecordTemp
	diskFull := errors.New("disk full")
	createRecordTemp = func(string, string) (*os.File, error) { return nil, diskFull }
	t.Cleanup(func() { createRecordTemp = saved })

	err := ci.write(VerdictRecord{Schema: LocalCISchema, Commit: sha('b'), Verdict: Green})

	if !errors.Is(err, diskFull) {
		t.Fatalf("write = %v, want the stage failure", err)
	}
}

func TestLocalCIWriteFailsWhenTheRecordCannotBeEncoded(t *testing.T) {
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	saved := marshalRecord
	noEncoder := errors.New("no encoder")
	marshalRecord = func(any, string, string) ([]byte, error) { return nil, noEncoder }
	t.Cleanup(func() { marshalRecord = saved })

	err := ci.write(VerdictRecord{Schema: LocalCISchema, Commit: sha('c'), Verdict: Green})

	if !errors.Is(err, noEncoder) {
		t.Fatalf("write = %v, want the encode failure", err)
	}
}

func TestLocalCIOpenKeepsTheTipUnderABatchRefAndRefusesAnUnnamedBatch(t *testing.T) {
	t.Parallel()
	f := newComposeFixture(t)
	ci := LocalCI{Repo: f.repo, Dir: t.TempDir()}
	b := f.batch(t)

	pr, err := ci.Open(context.Background(), b)

	if err != nil || pr.Tip != b.Tip || pr.Number != b.Index {
		t.Fatalf("Open = %+v, %v; want the tip of the batch", pr, err)
	}
	if got := strings.TrimSpace(f.g.Git("rev-parse", batchRefPrefix+b.Branch)); got != b.Tip {
		t.Errorf("%s%s = %s, want %s", batchRefPrefix, b.Branch, got, b.Tip)
	}
	if _, err := ci.Open(context.Background(), Batch{Wave: "!", Index: 1}); err == nil {
		t.Error("Open must refuse a batch with no valid name")
	}
}

func TestLocalCIOpenFailsWhenGitRefusesTheRef(t *testing.T) {
	t.Parallel()
	f := newComposeFixture(t)
	ci := LocalCI{Repo: f.repo, Dir: t.TempDir()}
	b := f.batch(t)
	b.Tip = sha('1')

	_, err := ci.Open(context.Background(), b)

	var gitErr *GitError
	if !errors.As(err, &gitErr) {
		t.Fatalf("Open = %v, want the failure of git update-ref", err)
	}
}

func TestLocalPeekReadsTheRecordAndNeverRunsATier(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	ci := newScriptedCI(t, build)
	peek := LocalPeek{CI: ci}
	if _, err := peek.Watch(context.Background(), PR{Tip: sha('d')}); !errors.Is(err, ErrRunPending) {
		t.Fatalf("Watch with no record = %v, want ErrRunPending", err)
	}
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('e')}); err != nil {
		t.Fatal(err)
	}

	verdict, err := peek.Watch(context.Background(), PR{Tip: sha('e')})

	if err != nil || verdict != Green || build.calls != 1 {
		t.Fatalf("Watch = %q, %v with %d runs; want green from the record with no new run", verdict, err, build.calls)
	}
	if _, err := peek.Watch(context.Background(), PR{Tip: "x"}); err == nil {
		t.Error("a tip that is not an object id must be refused")
	}
}
