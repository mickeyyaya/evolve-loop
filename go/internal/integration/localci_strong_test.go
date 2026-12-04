package integration

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func ci0() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }

func unmarshalRecord(raw []byte, into *VerdictRecord) error { return json.Unmarshal(raw, into) }

func writeProfiled(t *testing.T, ci LocalCI, commit, profile string, verdict Verdict) {
	t.Helper()
	rec := VerdictRecord{Schema: LocalCISchema, Commit: commit, Profile: profile, Verdict: verdict, Tiers: []TierResult{{Name: "build", Green: true}}}
	if verdict == Red {
		rec.Tiers[0].Green = false
		rec.Red = []string{"build"}
	}
	if err := ci.write(rec); err != nil {
		t.Fatal(err)
	}
}

func TestLocalCIReadsOnlyStrongRecordsAsAVerdict(t *testing.T) {
	t.Parallel()
	build := &scriptedTier{name: "build", reply: func(int) (TestOutcome, error) { return TestOutcome{Output: "build red"}, nil }}
	ci := newScriptedCI(t, build)
	writeProfiled(t, ci, sha('1'), LaneProfile, Green)

	if _, coverage, err := ci.Read(sha('1')); err != nil || coverage != Absent {
		t.Fatalf("Read of a lane record = %v, %v; want absent and no error", coverage, err)
	}
	peeked, peekErr := LocalPeek{CI: ci}.Watch(context.Background(), PR{Tip: sha('1')})
	if !errors.Is(peekErr, ErrRunPending) || peeked != "" {
		t.Fatalf("LocalPeek.Watch of a lane record = %q, %v; want no verdict and ErrRunPending", peeked, peekErr)
	}
	verdict, err := ci.Watch(context.Background(), PR{Tip: sha('1')})
	if err != nil || verdict != Red || build.calls != 1 {
		t.Fatalf("Watch over a green lane record = %q, %v with %d runs; want the batch run to judge it red", verdict, err, build.calls)
	}
	rec, coverage, _ := ci.Read(sha('1'))
	if coverage != Covers || rec.Profile != LocalCIProfile {
		t.Fatalf("after the run, record = %+v, %v; want the batch record in place of the lane record", rec, coverage)
	}
}

func TestLocalCIReadsEachStrongProfileAsAVerdict(t *testing.T) {
	t.Parallel()
	for _, profile := range []string{LocalCIProfile, BoundaryProfile, ReleaseProfile} {
		build := &scriptedTier{name: "build", reply: greenTier("build")}
		ci := newScriptedCI(t, build)
		writeProfiled(t, ci, sha('2'), profile, Green)

		verdict, err := LocalPeek{CI: ci}.Watch(context.Background(), PR{Tip: sha('2')})

		if err != nil || verdict != Green || build.calls != 0 {
			t.Errorf("profile %s: Watch = %q, %v with %d runs; want the stored green verdict", profile, verdict, err, build.calls)
		}
	}
}

func TestLocalCIReadsNoRecordOfAnUnknownProfileAsAVerdict(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	for i, profile := range []string{"", "Batch", "fleet"} {
		commit := sha(byte('3' + i))
		writeProfiled(t, ci, commit, profile, Green)

		if _, coverage, err := ci.Read(commit); err != nil || coverage != Absent {
			t.Errorf("profile %q: Read = %v, %v; want absent", profile, coverage, err)
		}
	}
}

func TestWriteLaneRecordWritesAGreenLaneRecordOfTheCommit(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	ci.Dir = filepath.Join(filepath.Dir(ci.Dir), LocalCIDir)
	tiers := []TierResult{{Name: LaneFloorTier, Green: true, Seconds: 3}}

	written, err := WriteLaneRecord(ci.Dir, sha('7'), tiers, ci.now())

	if err != nil || !written {
		t.Fatalf("WriteLaneRecord = %v, %v; want written", written, err)
	}
	raw, readErr := os.ReadFile(VerdictPath(ci.Dir, sha('7')))
	if readErr != nil {
		t.Fatal(readErr)
	}
	var rec VerdictRecord
	if err := unmarshalRecord(raw, &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Profile != LaneProfile || rec.Verdict != Green || rec.Commit != sha('7') || rec.Schema != LocalCISchema || len(rec.Tiers) != 1 || rec.Tiers[0].Name != LaneFloorTier || rec.FinishedAt.IsZero() {
		t.Fatalf("record = %+v; want a green lane record of the commit with its tier", rec)
	}
}

func TestWriteLaneRecordNeverReplacesARecord(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	writeProfiled(t, ci, sha('8'), LocalCIProfile, Red)

	written, err := WriteLaneRecord(ci.Dir, sha('8'), []TierResult{{Name: "ship-floor", Green: true}}, ci.now())

	if err != nil || written {
		t.Fatalf("WriteLaneRecord over a record = %v, %v; want kept and no error", written, err)
	}
	rec, coverage, readErr := ci.Read(sha('8'))
	if readErr != nil || coverage == Absent || rec.Profile != LocalCIProfile || rec.Verdict != Red {
		t.Fatalf("record = %+v, %v, %v; want the red batch record untouched", rec, coverage, readErr)
	}
	leftovers, _ := os.ReadDir(ci.Dir)
	if len(leftovers) != 1 {
		t.Errorf("directory holds %d files, want only the record", len(leftovers))
	}
}

func TestWriteLaneRecordRefusesWhatIsNotAGreenRecordOfACommit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, err := WriteLaneRecord(dir, "not-a-commit", []TierResult{{Name: "f", Green: true}}, ci0()); err == nil {
		t.Error("a lane record of a name that is no object id was written")
	}
	if _, err := WriteLaneRecord(dir, sha('9'), nil, ci0()); err == nil {
		t.Error("a lane record with no tier was written")
	}
	if _, err := WriteLaneRecord(dir, sha('9'), []TierResult{{Name: "f", Green: false}}, ci0()); err == nil {
		t.Error("a lane record with a red tier was written")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused record left %d files", len(entries))
	}
}

func TestWriteLaneRecordReportsAnUnwritableDirectory(t *testing.T) {
	t.Parallel()
	blocker := t.TempDir() + "/file"
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	written, err := WriteLaneRecord(blocker+"/sub", sha('a'), []TierResult{{Name: "f", Green: true}}, ci0())

	if err == nil || written {
		t.Fatalf("WriteLaneRecord under a file = %v, %v; want an error", written, err)
	}
}

func TestCarryBoundaryCopiesOnlyAGreenStrongParentCoveringThePack(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
	writeTiers(t, ci, sha('1'), Green, "build", "vet")

	carried, err := ci.CarryBoundary(sha('1'), sha('2'))
	if err != nil || !carried {
		t.Fatalf("CarryBoundary = %v, %v; want carried", carried, err)
	}
	rec, coverage, readErr := ci.Read(sha('2'))
	if readErr != nil || coverage != Covers || rec.Profile != BoundaryProfile || rec.Verdict != Green || rec.Commit != sha('2') || len(rec.Tiers) != 2 {
		t.Fatalf("carried record = %+v, %v, %v; want green boundary record covering the pack", rec, coverage, readErr)
	}
	if _, parentCov, err := ci.Read(sha('1')); err != nil || parentCov != Covers {
		t.Fatalf("parent record coverage = %v, %v; want preserved", parentCov, err)
	}
}

func TestCarryBoundaryRefusesNonCoveringNonGreenOrExistingTargets(t *testing.T) {
	t.Parallel()
	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")}, &scriptedTier{name: "vet", reply: greenTier("vet")})
	writeTiers(t, ci, sha('1'), Red, "build", "vet")
	writeTiers(t, ci, sha('2'), Green, "build")
	if _, err := WriteLaneRecord(ci.Dir, sha('3'), []TierResult{{Name: LaneFloorTier, Green: true}}, ci0()); err != nil {
		t.Fatal(err)
	}
	writeTiers(t, ci, sha('4'), Green, "build", "vet")
	writeTiers(t, ci, sha('5'), Red, "build", "vet")

	for name, tc := range map[string]struct{ parent, head string }{
		"red parent":      {sha('1'), sha('a')},
		"partial parent":  {sha('2'), sha('b')},
		"lane parent":     {sha('3'), sha('c')},
		"absent parent":   {sha('9'), sha('d')},
		"same commit":     {sha('4'), sha('4')},
		"existing target": {sha('4'), sha('5')},
	} {
		carried, err := ci.CarryBoundary(tc.parent, tc.head)
		if err != nil || carried {
			t.Errorf("%s: CarryBoundary = %v, %v; want false, nil", name, carried, err)
		}
	}
	if rec, cov, err := ci.Read(sha('5')); err != nil || cov != Covers || rec.Verdict != Red {
		t.Errorf("existing target overwritten: %+v, %v, %v", rec, cov, err)
	}
	for _, head := range []string{sha('a'), sha('b'), sha('c'), sha('d')} {
		if _, cov, err := ci.Read(head); err != nil || cov != Absent {
			t.Errorf("head %s gained coverage %v (%v)", head, cov, err)
		}
	}
}

func TestCarryBoundaryReportsInvalidInputsAndUnwritableDir(t *testing.T) {
	t.Parallel()
	noPack := LocalCI{Dir: t.TempDir()}
	if _, err := noPack.CarryBoundary(sha('1'), sha('2')); !errors.Is(err, ErrNoPack) {
		t.Errorf("noPack CarryBoundary = %v; want ErrNoPack", err)
	}

	ci := newScriptedCI(t, &scriptedTier{name: "build", reply: greenTier("build")})
	if _, err := ci.CarryBoundary(sha('1'), "not-a-commit"); err == nil {
		t.Error("invalid head accepted")
	}

	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	writeTiers(t, ci, sha('1'), Green, "build")
	ci.Dir = filepath.Join(blocker, "local-ci")
	if _, err := ci.CarryBoundary(sha('1'), sha('2')); err == nil {
		t.Error("unwritable dir succeeded")
	}
}
