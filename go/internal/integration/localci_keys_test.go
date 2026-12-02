package integration

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mickeyyaya/evolve-loop/go/internal/baseattr"
)

func failLines(from, to int) string {
	var out strings.Builder
	for n := from; n < to; n++ {
		fmt.Fprintf(&out, "--- FAIL: TestNNN%d (0.00s)\n", n)
	}
	return out.String()
}

func TestLocalCIRecordKeepsKeysThatTheStoredOutputCuts(t *testing.T) {
	t.Parallel()
	output := failLines(100, 300) + "FAIL\tp\n"
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: output}, nil }})
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('1')}); err != nil {
		t.Fatal(err)
	}

	rec, _, err := ci.Read(sha('1'))

	if err != nil || len(rec.Keys) != 200 {
		t.Fatalf("keys = %d, %v; want the 200 package keys of the captured output", len(rec.Keys), err)
	}
	if !slices.Contains(rec.Keys, baseattr.Key{Package: "p", Test: "TestNNN100"}) {
		t.Errorf("the first red test is missing from the keys: %v", rec.Keys[:2])
	}
	if got := strings.Count(rec.Tiers[0].Output, "--- FAIL"); got >= 200 {
		t.Errorf("the stored output keeps %d of 200 failure lines, so the test does not prove that the keys come from the uncut output", got)
	}
}

func TestLocalCIRerunClearsTheKeysOfTheOldRed(t *testing.T) {
	t.Parallel()
	flaky := &scriptedTier{name: "flaky", reply: func(call int) (TestOutcome, error) {
		if call == 1 {
			return TestOutcome{Output: "--- FAIL: TestX (0.00s)\nFAIL\tp\n"}, nil
		}
		return TestOutcome{Green: true}, nil
	}}
	ci := newScriptedCI(t, flaky)
	pr := PR{Tip: sha('2')}
	if verdict, _ := ci.Watch(context.Background(), pr); verdict != Red {
		t.Fatal("the seed run must be red")
	}

	reran, err := ci.RerunRecord(context.Background(), pr)

	if err != nil || reran.Verdict != Green || len(reran.Keys) != 0 {
		t.Fatalf("rerun = %+v, %v; want a green record with no keys", reran, err)
	}
	disk, _, _ := ci.Read(pr.Tip)
	if len(disk.Keys) != 0 {
		t.Errorf("the record on disk keeps the keys %v of the old red", disk.Keys)
	}
}

func TestLocalCIRecordOfARedTierWithNoTestLineHasNoKeys(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "vet", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: "vet: x.go:1: bad\n"}, nil }})
	if _, err := ci.Watch(context.Background(), PR{Tip: sha('3')}); err != nil {
		t.Fatal(err)
	}

	rec, _, _ := ci.Read(sha('3'))

	if rec.Verdict != Red || len(rec.Keys) != 0 || rec.Red[0] != "vet" {
		t.Fatalf("record = %+v; want a red vet record with no package key", rec)
	}
}

func TestLocalCIReadRefusesARedRecordThatNamesNoRedTier(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	hollow := VerdictRecord{Schema: LocalCISchema, Commit: sha('5'), Verdict: Red, Tiers: []TierResult{{Name: "build", Green: false}}}
	if err := ci.write(hollow); err != nil {
		t.Fatal(err)
	}

	_, coverage, err := ci.Read(sha('5'))

	if err == nil || coverage != Absent {
		t.Errorf("Read = %v, %v; want a refusal of a red record with an empty red list, so no caller indexes red[0] of it", coverage, err)
	}
}

func TestLocalCIWatchRunsThePackWhenTheRecordNamesOtherTiers(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: greenTier("build")}
	vet := &scriptedTier{name: "vet", reply: greenTier("vet")}
	ci := newScriptedCI(t, build, vet)
	older := VerdictRecord{Schema: LocalCISchema, Commit: sha('4'), Verdict: Green, Tiers: []TierResult{{Name: "build", Green: true}, {Name: "old-tier", Green: true}}}
	if err := ci.write(older); err != nil {
		t.Fatal(err)
	}

	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('4')})

	rec, _, _ := ci.Read(sha('4'))
	names := []string{}
	for _, tier := range rec.Tiers {
		names = append(names, tier.Name)
	}
	if err != nil || verdict != Green || vet.calls != 1 || !slices.Equal(names, []string{"build", "vet"}) {
		t.Fatalf("Watch = %q, %v; vet %d; tiers %v; want the missing tier run and the foreign tier dropped, not the older green record reused", verdict, err, vet.calls, names)
	}
}
