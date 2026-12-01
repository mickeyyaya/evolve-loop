package integration

import (
	"context"
	"errors"
	"os"
	"testing"
)

func writeTiers(t *testing.T, ci LocalCI, commit string, verdict Verdict, names ...string) {
	t.Helper()
	tiers := make([]TierResult, len(names))
	for i, name := range names {
		tiers[i] = TierResult{Name: name, Green: true}
	}
	rec := VerdictRecord{Schema: LocalCISchema, Commit: commit, Profile: LocalCIProfile, Verdict: verdict, Tiers: tiers}
	if verdict == Red {
		tiers[len(tiers)-1].Green = false
		rec.Red = []string{names[len(names)-1]}
	}
	if err := ci.write(rec); err != nil {
		t.Fatal(err)
	}
}

func TestLocalCIWatchRunsTheTiersThatTheRecordLacks(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	acs := &scriptedTier{name: "acs", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: "acs red"}, nil }}
	ci := newScriptedCI(t, build, vet, acs)
	writeTiers(t, ci, sha('1'), Green, "build", "vet")

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('1')})

	rec, _, _ := ci.Read(sha('1'))
	if err != nil || verdict != Red || build.calls != 0 || vet.calls != 0 || acs.calls != 1 {
		t.Fatalf("Watch = %q, %v; calls build %d vet %d acs %d; want only acs run, and red", verdict, err, build.calls, vet.calls, acs.calls)
	}
	if len(rec.Tiers) != 3 || len(rec.Red) != 1 || rec.Red[0] != "acs" || rec.Tiers[0].Name != "build" {
		t.Errorf("record = %+v; want the two old tiers kept and a red acs", rec)
	}
}

func TestLocalCIWatchRunsTheWholePackForARecordInAnotherOrder(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, vet)
	writeTiers(t, ci, sha('2'), Green, "vet", "build")

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('2')})

	if err != nil || verdict != Green || build.calls != 1 || vet.calls != 1 {
		t.Fatalf("Watch = %q, %v; calls build %d vet %d; want each tier run once", verdict, err, build.calls, vet.calls)
	}
}

func TestLocalCIReadKeepsTheRedRecordWhoseTiersStartThePack(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	acs := &scriptedTier{name: "acs", reply: greenTier("acs")}
	ci := newScriptedCI(t, build, vet, acs)
	writeTiers(t, ci, sha('3'), Red, "build", "vet")

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('3')})

	if err != nil || verdict != Red || build.calls+vet.calls+acs.calls != 0 {
		t.Fatalf("Watch = %q, %v; want the stored red verdict and no run", verdict, err)
	}
}

func TestLocalCIWatchRunsThePackForARedRecordWhoseTiersDoNotStartIt(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, vet)
	writeTiers(t, ci, sha('b'), Red, "vet", "build")

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('b')})

	if err != nil || verdict != Green || build.calls != 1 || vet.calls != 1 {
		t.Fatalf("Watch = %q, %v; calls build %d vet %d; want each tier run once, never the stored red verdict", verdict, err, build.calls, vet.calls)
	}
}

func TestLocalCIReadNamesTheCoverageOfEachRecord(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		verdict Verdict
		tiers   []string
		want    Coverage
		kept    int
	}{
		{"no record", "", nil, Absent, 0},
		{"green record of the whole pack", Green, []string{"build", "vet"}, Covers, 2},
		{"green record that lacks a tier", Green, []string{"build"}, Partial, 1},
		{"green record in another order", Green, []string{"vet", "build"}, Partial, 0},
		{"green record longer than the pack", Green, []string{"build", "vet", "acs"}, Partial, 2},
		{"red record whose tiers start the pack", Red, []string{"build"}, Covers, 1},
		{"red record whose tiers do not start the pack", Red, []string{"vet", "build"}, Partial, 0},
	}
	for i, tc := range cases {
		commit := sha(byte('1' + i))
		ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
		if tc.tiers != nil {
			writeTiers(t, ci, commit, tc.verdict, tc.tiers...)
		}

		rec, got, err := ci.Read(commit)

		if err != nil || got != tc.want || len(rec.Tiers) != tc.kept {
			t.Errorf("%s: Read = %d tiers, %v, %v; want %d tiers and %v", tc.name, len(rec.Tiers), got, err, tc.kept, tc.want)
		}
	}
}

func TestLocalCIReadKeepsTheErrorOfAnUnsoundRecordThatAlsoLacksTheTiers(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
	if err := os.MkdirAll(ci.Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"schema":"` + LocalCISchema + `","commit":"` + sha('7') + `","verdict":"green","tiers":[{"name":"build","green":true}]}`
	if err := os.WriteFile(VerdictPath(ci.Dir, sha('8')), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, coverage, err := ci.Read(sha('8')); coverage != Absent || err == nil {
		t.Fatalf("Read of a record of another commit = %v, %v; want an error and not a pending answer", coverage, err)
	}
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('8')}); err == nil {
		t.Fatal("Watch must fail for an unsound record, not rerun the missing tiers over it")
	}
}

func TestLocalPeekReportsPendingForARecordThatLacksATier(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
	writeTiers(t, ci, sha('9'), Green, "vet", "build")

	_, err := LocalPeek{CI: ci}.Watch(context.Background(), PR{Tip: sha('9')})

	if !errors.Is(err, ErrRunPending) {
		t.Fatalf("Watch = %v, want ErrRunPending", err)
	}
}

func TestLocalCIRerunSaysWhenTheRecordDoesNotCoverThePack(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
	writeTiers(t, ci, sha('a'), Green, "build")

	err := ci.Rerun(context.Background(), PR{Tip: sha('a')})

	if !errors.Is(err, errPackNotCovered) || errors.Is(err, errNoVerdictRecord) {
		t.Fatalf("Rerun = %v, want the error that the record does not cover the pack, and not the error of no record", err)
	}
}
